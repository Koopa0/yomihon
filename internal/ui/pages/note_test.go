package pages

import (
	"html"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func drawNote(t *testing.T, view *NoteView) string {
	t.Helper()
	return draw(t, Note(*view, layouts.Chrome{Lang: wording.En, Vault: "V"}))
}

// The order a note is read in: where it is, its title, what the reader must
// know before the text, the text, what belongs with it, and the way on.
func TestANoteIsLaidOutInReadingOrder(t *testing.T) {
	t.Parallel()
	view := fullNote(library(t))
	view.DeclaredBy = []DeclaringNoteView{{Note: nav.NoteRef{Name: "D", RelPath: "D.md"}, Locations: []DeclaredPlaceView{{Label: "Part", Href: "/notes/D.md#part"}, {Label: "gone"}}}}
	page := drawNote(t, &view)
	inOrder(t, page, `<article class="y-article" lang="ja"`, `class="y-notewhere"`, `href="/courses/Maps/Go%20path.md?from=Writing%2Flessons%2Fgo%2FL01.md"`, `<h1 class="y-title">L01</h1>`,
		`data-note-stale`, `data-frontmatter-unclosed`, `data-schema-notice`, `<code>concept</code>`,
		`data-readaloud-play`, `data-ruby-toggle`, `<h2 id="first"`,
		`id="_y-end" tabindex="-1"`, `href="/compare/Writing/lessons/go/L01.md?with=Notes%2FOther.md"`,
		`href="/notes/Writing/lessons/go/L00.md" lang="ja"`, `<span class="ui-navitem">not written yet</span>`,
		`href="/notes/Book.md"`, `href="/notes/Book.md#methods"`, `href="/notes/D.md"`, `href="/notes/D.md#part"`, `<span class="ui-navitem">gone</span>`, `href="/notes/Concepts/go/C01.md"`,
		`<code class="y-diag__target">Ghost#Part</code>`, `<code lang="en">boom</code>`,
		`rel="prev"`, `rel="next"`, `href="/raw/Writing/lessons/go/L01.md"`, `<time datetime="2026-07-10">`, `href="obsidian://`, `data-section-thought`, `href="/thought/Writing/lessons/go/L01.md"`)
	contains(t, page, `<template id="_y-concept-c1" data-title="Particle">`)
	// What the reader is told is said in the interface's language, not the note's.
	for _, class := range []string{"y-notewhere", "y-headnotes", "y-notetools", "y-related", "y-colophon"} {
		contains(t, between(t, page, `class="`+class+`"`, ">"), `lang="en"`)
	}
}

// Nothing is drawn for what a note does not have.
func TestABareNoteDrawsNoEmptyParts(t *testing.T) {
	t.Parallel()
	page := drawNote(t, &NoteView{Title: "T", BodyHTML: "<p>x</p>"})
	contains(t, page, `<article class="y-article">`)
	lacks(t, page, "y-headnotes", "y-notetools", "y-related", "y-colophon", "_y-end", "y-ribbon", "data-freshness-", "data-readaloud-", "data-marks-", "data-question-", "data-nothing", "_y-concept", "obsidian:", "/thought/")
}

// The contents name the end of the text by the first thing that stands there.
func TestTheContentsLeadToWhatFollowsTheText(t *testing.T) {
	t.Parallel()
	ref := []nav.NoteRef{{Name: "N", RelPath: "N.md"}}
	shell := shellOf(library(t))
	for want, view := range map[string]NoteView{
		wording.CompareOffer.In(wording.En):  {Pair: ref[0], CitedBy: ref},
		wording.Prerequisites.In(wording.En): {Prerequisites: ref, BasedOn: []snapshot.DeclaredSource{{Name: "B"}}},
		wording.BasedOn.In(wording.En):       {BasedOn: []snapshot.DeclaredSource{{Name: "B"}}, DeclaredBy: []DeclaringNoteView{{}}},
		wording.DeclaredBy.In(wording.En):    {DeclaredBy: []DeclaringNoteView{{}}, CitedBy: ref},
		wording.CitedBy.In(wording.En):       {CitedBy: ref, Diagnostic: "x"},
		wording.NoteHealth.In(wording.En):    {Diagnostic: "x"},
	} {
		view.Sidebar = NewNoteSidebar(shell, "Concepts/go/C01.md", "")
		view.TOC = []render.TOCEntry{{ID: "a", Level: 2, Text: "A"}}
		contains(t, drawNote(t, &view), `<a href="#a" data-level="2">A</a>`, `<a href="#_y-end" lang="en" data-level="2">`+want+`</a>`)
	}
}

func TestAnEmptyNoteSaysSoOnlyWhenNothingWasSwallowed(t *testing.T) {
	t.Parallel()
	contains(t, drawNote(t, &NoteView{BodyHTML: " \n"}), `data-nothing="note"`)
	lacks(t, drawNote(t, &NoteView{RenderDiagnostics: []render.Diagnostic{{Kind: render.DiagCommentUnclosed}}}), "data-nothing")
}

// A page older than the file says which of the two reasons it has, and does
// not also offer to watch the file it could not read.
func TestAStaleNoteSaysWhy(t *testing.T) {
	t.Parallel()
	stale := drawNote(t, &NoteView{Stale: true, RelPath: "a.md", ContentIdentity: "i"})
	contains(t, stale, html.EscapeString(wording.NoteStale.In(wording.En)))
	lacks(t, stale, "data-freshness-identity")
	parse := drawNote(t, &NoteView{Stale: true, ParsePanic: true, ParseReason: "index out of range"})
	contains(t, parse, html.EscapeString(wording.NoteParseStale.In(wording.En)), "index out of range")
	lacks(t, parse, html.EscapeString(wording.NoteStale.In(wording.En)))

	fresh := drawNote(t, &NoteView{RelPath: "a.md", ContentIdentity: "i", TranscludedIdentity: "e"})
	contains(t, fresh, `data-freshness-path="a.md"`, `data-freshness-identity="i"`, `data-freshness-embeds="e"`)
}

func TestTheReadersControlsStandOnlyWhereTheyWork(t *testing.T) {
	t.Parallel()
	const speak, ruby = `<button data-tts="x">`, `<ruby>a<rt>b</rt></ruby>`
	full := NoteView{RelPath: "a.md", ContentIdentity: "i", MarkAddress: "/bookmark", FinishedAddress: "/finished", MarksOn: true, MarkRoutes: "/mark", BodyHTML: "<p>x</p>",
		Asked: []AskedPlace{{Path: "a.md", Anchor: "here"}, {Path: "b.md", Anchor: "there", ID: "q1"}}}
	with := func(edit func(*NoteView)) NoteView { v := full; edit(&v); return v }
	for name, tt := range map[string]struct {
		view      NoteView
		has, gone []string
	}{
		"marks, finishing and a bookmark": {full, []string{`data-finish-control="a.md"`, `aria-pressed="false"`, "y-ribbon", `data-marks-path="a.md"`, `data-marks-toolbar`, `there`}, []string{`data-mbar="copy"`, "data-marks-cite", "&#34;here&#34;", "data-readaloud-", "data-ruby-toggle"}},
		"finished":                        {with(func(v *NoteView) { v.Finished = true }), []string{`<button class="y-xbtn y-finish__button" type="button" aria-pressed="true">`}, nil},
		"nothing identifies the text":     {with(func(v *NoteView) { v.ContentIdentity = "" }), nil, []string{"y-ribbon"}},
		"an index is not finished":        {with(func(v *NoteView) { v.Kind = KindIndex }), nil, []string{"data-finish-control"}},
		"no writer for marks":             {with(func(v *NoteView) { v.MarkRoutes = "" }), []string{"data-marks-strings"}, []string{"data-marks-endpoint", "data-marks-toolbar", "data-question-"}},
		"copyable":                        {with(func(v *NoteView) { v.Copyable = true }), []string{`data-mbar="copy"`, `data-marks-cite="/cite"`}, nil},
		"something to say aloud":          {with(func(v *NoteView) { v.BodyHTML = speak }), []string{"data-readaloud-play ", "data-readaloud-stop="}, []string{"data-ruby-toggle"}},
		"a drill speaks for itself":       {with(func(v *NoteView) { v.BodyHTML = `<button data-slot-action="speak">` }), []string{"data-readaloud-stop="}, []string{"data-readaloud-play "}},
		"readings":                        {with(func(v *NoteView) { v.BodyHTML = ruby }), []string{"data-ruby-toggle"}, nil},
		"readings in a concept":           {with(func(v *NoteView) { v.Concepts = []drill.ConceptDoc{{ID: "c", HTML: ruby}} }), []string{"data-ruby-toggle", `data-title="` + wording.ConceptNote.In(wording.En) + `"`}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := drawNote(t, &tt.view)
			contains(t, page, tt.has...)
			lacks(t, page, tt.gone...)
		})
	}
}

func TestTheReadingNoteNeedsBothTheVaultAndThePath(t *testing.T) {
	t.Parallel()
	for _, view := range []NoteView{{VaultID: "v"}, {RelPath: "a.md"}} {
		if view.readingNote() != nil {
			t.Errorf("%+v is remembered as read, with half an address", view)
		}
	}
	if note := (&NoteView{VaultID: "v", RelPath: "a.md"}).readingNote(); note == nil || *note != (layouts.ReadingNote{Vault: "v", Path: "a.md"}) {
		t.Errorf("readingNote() = %v", note)
	}
}

func TestTheHeadSaysWhatKindOfFileThisIs(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		view NoteView
		want []string
	}{
		"note":           {NoteView{}, nil},
		"draft":          {NoteView{Draft: true}, []string{wording.Draft.In(wording.En)}},
		"draft index":    {NoteView{Kind: KindIndex, Draft: true}, []string{wording.SearchKindIndex.In(wording.En), wording.Draft.In(wording.En)}},
		"course":         {NoteView{Kind: KindCourse}, []string{wording.SearchKindCourse.In(wording.En)}},
		"report":         {NoteView{Kind: KindReport}, []string{wording.Report.In(wording.En)}},
		"draft template": {NoteView{Kind: KindTemplate, Draft: true}, []string{wording.Template.In(wording.En)}},
	} {
		var got []string
		for _, st := range tt.view.standings(wording.En) {
			got = append(got, st.Word)
		}
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("%s: standings = %q, want %q", name, got, tt.want)
		}
	}
	page := drawNote(t, &NoteView{RelPath: "A b/C/n.md"})
	inOrder(t, page, `<a href="/">V</a>`, `<a href="/folders/A%20b">A b</a>`, `<a href="/folders/A%20b/C">C</a>`)
}

// The page numbers the sections of a note whose author has not.
func TestSectionsAreNumberedOnlyWhenTheAuthorDidNot(t *testing.T) {
	t.Parallel()
	for heading, want := range map[string]bool{
		"Methods": true, "一般情形": true, "Install": true, "": true,
		"1. Methods": false, "§2": false, "第三章": false, "二、方法": false, "IV. Methods": false,
	} {
		view := NoteView{TOC: []render.TOCEntry{{Level: 2, Text: "Opening"}, {Level: 3, Text: "1 deeper"}, {Level: 2, Text: heading}}}
		if got := view.numbersSections(); got != want {
			t.Errorf("a note with a section %q is numbered: %v, want %v", heading, got, want)
		}
	}
	if (&NoteView{TOC: []render.TOCEntry{{Level: 3, Text: "x"}}}).numbersSections() {
		t.Error("a note without sections is numbered")
	}
}

// A finding the page has no words for shows the program's own name for it.
func TestEveryDiagnosticIsExplained(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("../../render/render.go")
	if err != nil {
		t.Fatal(err)
	}
	kinds := regexp.MustCompile(`DiagnosticKind = "([a-z-]+)"`).FindAllSubmatch(source, -1)
	if len(kinds) < 20 {
		t.Fatalf("found %d kinds of diagnostic, so this looks in the wrong place", len(kinds))
	}
	unknown := diagnosticSummary(&render.Diagnostic{Kind: "nobody-declares-this"}, wording.En)
	for _, match := range kinds {
		kind := render.DiagnosticKind(match[1])
		if label := diagKindLabel(kind, wording.En); label == string(kind) || label == "" {
			t.Errorf("%s has no label", kind)
		}
		if summary := diagnosticSummary(&render.Diagnostic{Kind: kind}, wording.En); summary == unknown || summary == "" {
			t.Errorf("%s has no explanation", kind)
		}
	}
}

func TestADiagnosticNamesTheAddressThatWasWritten(t *testing.T) {
	t.Parallel()
	page := drawNote(t, &NoteView{Diagnostic: "yaml: line 2: bad", RenderDiagnostics: []render.Diagnostic{
		{Kind: render.DiagLinkFragmentMissing, Target: "A", Block: "b1"},
		{Kind: render.DiagLinkSectionMissing, Target: "B", Section: "S"},
		{Kind: render.DiagWikilinkBroken, Target: "C", Section: "half"},
	}})
	contains(t, page, `<span class="y-diagcount">4</span>`, "yaml: line 2", ">A#^b1<", ">B#S<", ">C#half<")
	if got := strings.Count(page, `class="y-diag__split"`); got != 1 {
		t.Errorf("%d findings explain a name split at #, want the broken link alone", got)
	}
}

// A source that could not be followed is still named, with the reason, and
// leads as far as it can.
func TestADeclaredSourceKeepsWhatCouldNotBeFound(t *testing.T) {
	t.Parallel()
	page := drawNote(t, &NoteView{BasedOn: []snapshot.DeclaredSource{
		{Name: "Unwritten"},
		{Name: "One", RelPath: "One.md", Locations: []render.SourceLocation{{Label: "part", Fragment: "a b"}}},
		{Name: "Two", RelPath: "Two.md", Locations: []render.SourceLocation{{Label: "x", Fragment: "x"}, {Label: "gone", Reason: "no such heading"}}},
	}})
	inOrder(t, page, `<span class="ui-navitem">Unwritten</span>`, `href="/notes/One.md#a%20b"`, "One › part", `href="/notes/Two.md"`, `href="/notes/Two.md#x"`, `wikilink-broken wikilink-degraded" href="/notes/Two.md" title="no such heading"`, "no such heading")
}

func TestTheStepsAtTheFootOfANote(t *testing.T) {
	t.Parallel()
	a, b, course := nav.NoteRef{Name: "A", RelPath: "a.md", Language: "ja"}, nav.NoteRef{Name: "B", RelPath: "b.md"}, nav.NoteRef{Name: "Course", RelPath: "c.md"}
	for name, tt := range map[string]struct {
		view      NoteView
		has, gone []string
	}{
		"in a folder":            {NoteView{Prev: a, Next: b, StepsLabel: "Folder"}, []string{`aria-label="Folder"`, `href="/notes/a.md" rel="prev"`, `lang="ja"`, `href="/notes/b.md" rel="next"`}, []string{"/courses/"}},
		"in a course":            {NoteView{Next: b, StepsCourse: true, StepsPath: course, RelPath: "n.md"}, []string{`href="/courses/c.md?from=n.md"`, `rel="next"`}, []string{`rel="prev"`}},
		"beside the course":      {NoteView{StepsCourse: true, StepsPath: course, StepsBack: a, StepsOnward: b, StepsAsides: []nav.NoteRef{a}}, []string{`href="/notes/a.md"`, `href="/notes/b.md"`, `class="y-steps__asidelink" href="/notes/a.md"`}, []string{`rel="`}},
		"at the end of an aside": {NoteView{StepsCourse: true, StepsPath: course, StepsToContents: true, RelPath: "n.md"}, []string{`y-steps__link--onward" href="/courses/c.md?from=n.md"`}, []string{`rel="`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			steps := between(t, drawNote(t, &tt.view), `<nav class="y-steps`, "</nav>")
			contains(t, steps, tt.has...)
			lacks(t, steps, tt.gone...)
		})
	}
}

// Two notes on one page keep their own ids, marks and headings, and stand one
// level below the page's own title.
func TestAComparisonIsTwoWholeNotes(t *testing.T) {
	t.Parallel()
	column := func(prefix string) NoteView {
		return NoteView{Title: "T " + prefix, RelPath: prefix + ".md", Language: "ja", IDPrefix: prefix, MarkRoutes: "/mark", FinishedAddress: "/finished", ContentIdentity: "i", MarkAddress: "/bookmark",
			BodyHTML: `<h2 id="` + prefix + `h">H</h2><button data-tts="x">`, TOC: []render.TOCEntry{{Level: 2, Text: "H", ID: prefix + "h"}}, CitedBy: []nav.NoteRef{{Name: "C", RelPath: "C.md"}}}
	}
	page := draw(t, Compare(CompareView{A: column("a-"), B: column("b-")}, layouts.Chrome{Lang: wording.En}))
	for _, p := range []string{"a-", "b-"} {
		inOrder(t, page, `href="/notes/`+p+`.md"`, `<article class="y-article" lang="ja"`, `data-question-prefix="`+p+`"`, `<h2 class="y-title">T `+p+`</h2>`,
			`<a href="#`+p+`h"`, `<a href="#`+p+`_y-end"`, `<h3 id="`+p+`h"`, `id="`+p+`_y-end"`)
	}
	contains(t, page, "data-readaloud-stop=")
	lacks(t, page, "data-readaloud-play ", "data-finish-control", "y-ribbon", "data-running-head", "data-section-numbers")
}

func TestAPageThatIsNotThereSaysWhichWay(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		view      NotFoundView
		has, gone []string
	}{
		"missing":         {NotFoundView{Asked: "/notes/a b.md"}, []string{`href="/search"`, "/notes/a b.md"}, []string{"data-read-again", "y-nothing--fault"}},
		"unreadable":      {NotFoundView{Asked: "/notes/a b?.md", Unreadable: true}, []string{"y-nothing--unreadable", `href="/notes/a%20b%3F.md" data-read-again`}, nil},
		"parser stopped":  {NotFoundView{Asked: "/notes/a.md", Unreadable: true, ParsePanic: true, Reason: "index out of range"}, []string{"y-nothing--fault", "index out of range", "data-read-again"}, []string{"y-nothing--unreadable"}},
		"another machine": {NotFoundView{Asked: "//elsewhere.example/a", Unreadable: true}, []string{`href="/search"`}, []string{"data-read-again"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			response := httptest.NewRecorder()
			if err := WriteNotFound(t.Context(), response, tt.view, layouts.Chrome{Lang: wording.En}); err != nil {
				t.Fatal(err)
			}
			if response.Code != 404 || response.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Errorf("answered %d %q", response.Code, response.Header().Get("Content-Type"))
			}
			contains(t, response.Body.String(), tt.has...)
			lacks(t, response.Body.String(), tt.gone...)
		})
	}
}
