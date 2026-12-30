package note_test

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/wording"
)

// A page that asks twice can be built from two readings of the folder, or from
// rules that closed in between.
func TestAPageAsksOnceForTheFolderAndForItsRules(t *testing.T) {
	from := sources(t, writeNotes(t, map[string]string{
		"README.md": "# Vault\n", "a.txt": "text\n", "Notes/A.md": "# A\n", "Notes/B.md": "# B\n",
	}), rules(t))
	folders, authorities := 0, 0
	current, authority := from.Snapshot, from.Authority
	from.Snapshot = func() *snapshot.Generation { folders++; return current() }
	from.Authority = func() schema.Authority { authorities++; return authority() }
	h := handlerOf(from)
	for _, target := range []string{
		"/", "/notes/Notes/A.md", "/notes/a.txt", "/notes/Gone.md", "/notes/gone.txt", "/folders", "/folders/Notes",
		"/folders/Gone", "/indexes", "/journal", "/health", "/marks", "/thought/Notes/A.md", "/compare/Notes/A.md?with=Notes/B.md", "/gone",
	} {
		folders, authorities = 0, 0
		serve(t, h, target)
		if folders != 1 || authorities != 1 {
			t.Errorf("GET %s asked for the folder %d times and for its rules %d times, want once each", target, folders, authorities)
		}
	}
}

func TestTheArticleSaysOnlyTheLanguageItsNoteDeclares(t *testing.T) {
	const undeclared = `"lang", `
	for _, tt := range []struct{ name, lang, without, want string }{
		{name: "a tag, written its usual way", lang: "lang: zh-hant\n", want: ` lang="zh-Hant"`},
		{name: "not a tag", lang: "lang: not_a_tag\n"},
		{name: "none"},
		{name: "a field the rules do not declare", lang: "lang: ja\n", without: undeclared},
	} {
		t.Run(tt.name, func(t *testing.T) {
			contract := rules(t)
			if tt.without != "" {
				contract = rules(t, tt.without, "")
			}
			body := page(t, open(t, writeNotes(t, map[string]string{"N.md": "---\ntype: writing\n" + tt.lang + "---\n本文\n"}), contract), "/notes/N.md")
			holds(t, "the page", body, `<article class="y-article"`+tt.want+`>`, `<html lang="zh-Hant"`)
		})
	}
	english := page(t, open(t, writeNotes(t, map[string]string{"N.md": "words\n"}), nil), "/notes/N.md", wording.En)
	holds(t, "the page of a reader of English", english, `<html lang="en"`, wording.SearchNotes.In(wording.En), wording.RawFile.In(wording.En), wording.VaultNavigation.In(wording.En))
}

func TestTheHeadSaysWhatANoteIsBesidesANote(t *testing.T) {
	const draftOf = "---\ndraft: true\ntype: "
	h := open(t, writeNotes(t, map[string]string{
		"Notes/note.md":                draftOf + "note\n---\n",
		"Maps/map.md":                  draftOf + "topic-map\n---\n",
		"Maps/path.md":                 draftOf + "study-path\n---\n",
		"System/reports/audit.md":      "words\n",
		"System/reports/old/audit.md":  "words\n",
		"System/templates/template.md": draftOf + "topic-map\n---\n",
	}), rules(t))
	draft, index := wording.Draft.In(wording.ZhHant), wording.SearchKindIndex.In(wording.ZhHant)
	standing := regexp.MustCompile(`(?s)<span class="y-notewhere__(?:kind|draft)"[^>]*>.*?</span>([^<]*)</span>`)
	for rel, want := range map[string][]string{
		"Notes/note.md":                {draft},
		"Maps/map.md":                  {index, draft},
		"Maps/path.md":                 {wording.SearchKindCourse.In(wording.ZhHant), draft},
		"System/reports/audit.md":      {wording.Report.In(wording.ZhHant)},
		"System/reports/old/audit.md":  nil,
		"System/templates/template.md": {wording.Template.In(wording.ZhHant)},
	} {
		var got []string
		for _, m := range standing.FindAllStringSubmatch(page(t, h, "/notes/"+rel), -1) {
			got = append(got, strings.TrimSpace(m[1]))
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("%s says it is (-want +got):\n%s", rel, diff)
		}
	}
}

// What a reader copies to find the note again outside the page: its path, the
// lines its sections open on, its own bytes, and Obsidian where that is used.
func TestTheNotePageNamesItsFileAndItsLines(t *testing.T) {
	const source = "---\ntype: note\n---\n# A\n\n## Two\n\nWords.\n\n%%\n## Hidden\n%%\n\n## Two\n\n> [!note]\n> ## In a callout\n\n## After\n\nEnd.\n"
	root := writeNotes(t, map[string]string{"微/a.md": source})
	h := open(t, root, nil)
	body := page(t, h, "/notes/微/a.md")
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	holds(t, "the page", body, `data-path="`+html.EscapeString(filepath.Join(resolved, "微", "a.md"))+`"`, `href="/raw/%E5%BE%AE/a.md"`)
	if raw := page(t, h, "/raw/微/a.md"); raw != source {
		t.Errorf("the raw file reads %q, want its own bytes", raw)
	}
	lines := map[string]string{}
	for _, m := range regexp.MustCompile(`<div class="y-sect"(?: data-source-line="([0-9]+)")?><h[1-6] data-mark-anchor id="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		lines[m[2]] = m[1]
	}
	if diff := cmp.Diff(map[string]string{"two": "6", "two-2": "14", "after": "19"}, lines); diff != "" {
		t.Errorf("the lines the sections name (-want +got):\n%s", diff)
	}

	lacks(t, "the page in a folder Obsidian never opened", body, "obsidian://")
	if err := os.Mkdir(filepath.Join(root, ".obsidian"), 0o750); err != nil {
		t.Fatal(err)
	}
	holds(t, "the page in an Obsidian vault", page(t, h, "/notes/微/a.md"), `href="obsidian://open?path=`)
}

// The browser keeps a reader's place under these two names, so two vaults must
// not share one.
func TestTheNotePageNamesItsVaultForTheBrowsersPlace(t *testing.T) {
	name := regexp.MustCompile(` data-note-vault="([0-9a-f]{32})"[^>]* data-note-path="([^"]*)"| data-note-path="([^"]*)"[^>]* data-note-vault="([0-9a-f]{32})"`)
	files := map[string]string{"one.md": "# One\n", "two.md": "# Two\n"}
	first, second := open(t, writeNotes(t, files), nil), open(t, writeNotes(t, files), nil)
	one, two, other := name.FindString(page(t, first, "/notes/one.md")), name.FindString(page(t, first, "/notes/two.md")), name.FindString(page(t, second, "/notes/one.md"))
	if one == "" || one == other || strings.Replace(one, "one.md", "two.md", 1) != two {
		t.Errorf("the names are %q and %q in one vault and %q in another, want one vault apart from the other", one, two, other)
	}
	if home := name.FindString(page(t, first, "/")); home != "" {
		t.Errorf("the desk names a note: %q", home)
	}
}

func TestTheFactsAreTheAuthorsOwn(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Writing/Needs.md": "---\ntype: writing\ncreated: 2026-07-01\nverified_on: \"2026-07-20\"\nprerequisites:\n" +
			"  - \"[[Writing/Needs]]\"\n  - \"[[Writing/Basics]]\"\n  - \"[[Writing/Basics|again]]\"\n  - \"[[No such note|in the author's words]]\"\n" +
			"  - \"[[Twin]]\"\n  - \"plain words\"\n---\nbody\n",
		"Writing/Basics.md": "---\ntype: writing\n---\n# Basics\n",
		"Writing/Twin.md":   "# Twin\n",
		"Notes/Twin.md":     "# Twin\n",
	}), nil)
	body := page(t, h, "/notes/Writing/Needs.md")
	holds(t, "the note", body, `<time datetime="2026-07-20">2026-07-20</time>`)
	lacks(t, "the note", body, "2026-07-01")
	lacks(t, "a note nobody checked", page(t, h, "/notes/Writing/Basics.md"), "<time")
	var needs []string
	for _, m := range regexp.MustCompile(`<li>(.*?)</li>`).FindAllStringSubmatch(between(t, body, ">先備知識</div>", "</ul>"), -1) {
		needs = append(needs, html.UnescapeString(m[1]))
	}
	want := []string{
		`<a class="ui-navitem" href="/notes/Writing/Basics.md">Basics</a>`, `<span class="ui-navitem">in the author's words</span>`,
		`<span class="ui-navitem">Twin</span>`, `<span class="ui-navitem">plain words</span>`,
	}
	if diff := cmp.Diff(want, needs); diff != "" {
		t.Errorf("what to read first (-want +got):\n%s", diff)
	}
}

func TestDeclaredSourcesLinkToThePlacesTheyName(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Source.md": "# Source\n\n## Methods\n\nmethod ^quote-1\n\n## Limits\n",
		"Other.md":  "## Observation\n",
		"A/Twin.md": "one\n", "B/Twin.md": "two\n",
		"paper.pdf": "%PDF-1.4\n",
		"Claim.md": "---\nbased_on:\n" +
			" - \"[[Source#Limits|Study limits]]\"\n - Other#observation\n - \"[[Source#Methods|Method evidence]]\"\n - \"[[Source#Methods|Second alias]]\"\n" +
			" - \"[[Source#^quote-1]]\"\n - \"[[Source]]\"\n - \"[[Source#Missing]]\"\n - \"[[Source#^absent]]\"\n - \"[[Twin]]\"\n - \"[[paper.pdf#page=3]]\"\n---\nThe claim.\n",
	}), rules(t))
	body := page(t, h, "/notes/Claim.md")
	declared := between(t, body, `<nav class="y-basedon"`, "</nav>")
	var got []string
	for _, m := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(declared, -1) {
		got = append(got, m[1])
	}
	want := []string{
		"/notes/Source.md", "/notes/Source.md#limits", "/notes/Source.md#methods", "/notes/Source.md#%5Equote-1", "/notes/Source.md#missing", "/notes/Source.md",
		"/notes/Other.md#observation", "/notes/paper.pdf",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the declared sources link to (-want +got):\n%s\n%s", diff, declared)
	}
	holds(t, "the declared sources", declared, "Study limits", "Method evidence", "Twin")
	conditions := conditionsOf(t, body)
	holds(t, "note health", conditions, "Missing", "absent")
	lacks(t, "note health", conditions, "page=3")
}

func TestASourceSaysWhichOfItsPlacesANoteRestsOn(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Book.md":    "# Book\n\n## First & second\n\nWords. ^Q-1\n\n`code ^inline`\n",
		"Thought.md": "---\nbased_on: ['[[Book#First & second]]', '[[Book#^q-1]]', '[[Book]]', '[[Book#Missing]]', '[[Book#^inline]]']\n---\nMine.\n",
	}), nil)
	links := regexp.MustCompile(`<(?:a[^>]*href="(#[^"]*)"[^>]*|span[^>]*)>(#[^<]*|整篇[^<]*)</`)
	for _, tt := range []struct{ target, prefix string }{{"/notes/Book.md", "#"}, {"/compare/Thought.md?with=Book.md", "#b-"}} {
		got := map[string]string{}
		for _, m := range links.FindAllStringSubmatch(between(t, page(t, h, tt.target), " data-declared-by>", "</nav>"), -1) {
			got[html.UnescapeString(m[2])] = m[1]
		}
		want := map[string]string{
			"#First & second": tt.prefix + "first-second", "#^q-1": tt.prefix + "%5Eq-1", wording.WholeSource.In(wording.ZhHant): tt.prefix + "book",
			"#Missing": "", "#^inline": "",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GET %s: the places rested on (-want +got):\n%s", tt.target, diff)
		}
	}
}

func TestAnAliasOrAnotherSpellingOfTheExtensionStillLinks(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Target.md": "---\naliases: Solo Name\n---\n", "UPPER.MD": "# Upper heading\n", "long.markdown": "# Long\n",
		"home.md": "[[Solo Name]] [[upper]] [[long]] [rel](long.markdown)\n",
	}), nil)
	holds(t, "the note", page(t, h, "/notes/home.md"), `href="/notes/Target.md" class="wikilink">Solo Name<`, `href="/notes/UPPER.MD" class="wikilink`,
		`href="/notes/long.markdown" class="wikilink`, `<a href="/notes/long.markdown">rel</a>`)
	lacks(t, "a note named .MD", page(t, h, "/notes/UPPER.MD"), "# Upper heading")
}

func TestTheContentsListLeavesOutWhatAClosedCalloutHides(t *testing.T) {
	body := page(t, open(t, writeNotes(t, map[string]string{
		"N.md": "# N\n\n> [!question]-\n> ## Hidden Answer\n\n> [!tip]+\n> ## Open Answer\n\n## After\n",
	}), nil), "/notes/N.md")
	holds(t, "the page", body, `href="#open-answer"`, `href="#after"`, `id="hidden-answer"`)
	lacks(t, "the page", body, `href="#hidden-answer"`)
}

func TestAPageCarriesOnlyTheControlsItsWordsNeed(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"plain.md": "words\n", "furigana.md": "<ruby>今日<rt>きょう</rt></ruby>\n", "drawn.md": "```mermaid\ngraph TD\n```\n",
	}), nil)
	const heights = `sessionStorage.getItem("yomihon.diagramHeights")`
	for target, want := range map[string]struct{ furigana, heights bool }{
		"/notes/plain.md": {}, "/": {},
		"/notes/furigana.md":                 {furigana: true},
		"/notes/drawn.md":                    {heights: true},
		"/compare/plain.md?with=drawn.md":    {heights: true},
		"/compare/furigana.md?with=plain.md": {furigana: true},
		"/compare/plain.md?with=furigana.md": {furigana: true},
		"/compare/drawn.md?with=furigana.md": {furigana: true, heights: true},
	} {
		body := page(t, h, target)
		if got := strings.Contains(body, "data-ruby-toggle"); got != want.furigana {
			t.Errorf("GET %s draws the furigana switch = %v, want %v", target, got, want.furigana)
		}
		if got := strings.Contains(body, heights); got != want.heights {
			t.Errorf("GET %s reads the remembered diagram heights = %v, want %v", target, got, want.heights)
		}
	}
}

func TestTheBookmarkStandsOnTheNoteThatHoldsIt(t *testing.T) {
	root := writeNotes(t, map[string]string{
		"Maps/path.md":    "---\ntype: study-path\n---\n# Path\n\n## Part {sequence=primary}\n\n- [[Open]]\n- [[Done]]\n",
		"Writing/Open.md": "---\ntype: lesson\n---\n# Open\n\n## First\n\nWords.\n\n## Second\n", "Writing/Done.md": "---\ntype: lesson\n---\n# Done\n",
	})
	from := sources(t, root, rules(t))
	from.MarkAddress = "/mark"
	kept := false
	from.Bookmark = func() (mark.Bookmark, bool) { return mark.Bookmark{RelPath: "Writing/Open.md", Anchor: "first"}, kept }
	h := handlerOf(from)
	lacks(t, "a page of a reader who kept no place", page(t, h, "/notes/Writing/Open.md"), " data-mark-kept", `class="y-bookmark"`)
	kept = true
	here, beside := page(t, h, "/notes/Writing/Open.md"), page(t, h, "/notes/Writing/Done.md")
	holds(t, "the note that holds the place", here, " data-mark-kept")
	holds(t, "its first section", between(t, here, `id="first"`, `id="second"`), "data-section-bookmark")
	lacks(t, "the lesson beside it", beside, " data-mark-kept", "data-section-bookmark")
	for _, body := range []string{here, beside} {
		holds(t, "the row of the note that holds the place", between(t, between(t, body, `<aside class="y-rail-left"`, "</aside>"), `href="/notes/Writing/Open.md"`, "</a>"), `class="y-bookmark"`)
	}
}
