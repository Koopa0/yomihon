package render_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/figure"
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

func TestThePageSpeaksTheInterfaceLanguage(t *testing.T) {
	t.Parallel()
	got := pipeline().HTMLIn("", "Notes/Page.md", "Page", "> [!warning]\n> x\n\n[[Ghost]] ![[Other#Nowhere]] ![[plan.pdf]] [a](https://e.test)\n\n- [ ]\n", wording.ZhHant).HTML
	for _, want := range []string{
		`<span class="callout-type" lang="zh-Hant">注意</span>`, "還沒有「Ghost」這篇筆記", "找不到「#Nowhere」", "嵌入檔案", "（另開分頁）", "沒有文字的待辦項目",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the page does not say %q:\n%s", want, got)
		}
	}
}

func TestReadAloud(t *testing.T) {
	t.Parallel()
	const picture = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11 5 6 9H2v6h4l5 4z"></path><path d="M15.54 8.46a5 5 0 0 1 0 7.07"></path><path d="M19.07 4.93a10 10 0 0 1 0 14.14"></path></svg>`
	spoken := func(tag, words, paragraph string) string {
		return `<div class="y-reading" lang="` + tag + `"><button class="y-tts" type="button" data-tts="` + words + `" lang="en" aria-label="Read this aloud">` + picture + `</button><p lang="` + tag + `">` + paragraph + `</p></div>`
	}
	for _, tt := range []struct {
		name, body, want string
		marked           []string
	}{
		{
			name: "without its readings, its address or its markup",
			body: "<!-- read-aloud: ZH-hant -->\n<ruby>日<rp>(</rp><rt>ひ</rt><rp>)</rp></ruby>は \"晴れ\" & *e* ^a\n",
			want: spoken("zh-Hant", "日は &#34;晴れ&#34; &amp; e", `<ruby>日<rp>(</rp><rt>ひ</rt><rp>)</rp></ruby>は &quot;晴れ&quot; &amp; <em>e</em> <span id="^a"></span>`),
		},
		{
			name:   "each marked paragraph, and no other",
			body:   "<!-- read-aloud: ja -->\nOne.\n\n<ruby>字<rt>じ</rt></ruby>\n\n> <!-- read-aloud: fr -->\n> Two.\n",
			want:   spoken("ja", "One.", "One.") + "\n<p><ruby>字<rt>じ</rt></ruby></p>\n<blockquote>\n" + spoken("fr", "Two.", "Two.") + "\n</blockquote>",
			marked: []string{spoken("ja", "One.", "One."), spoken("fr", "Two.", "Two.")},
		},
		{
			name: "nothing to say, only its language",
			body: "<!-- read-aloud: en -->\n<ruby><rt>only</rt></ruby>\n",
			want: `<p lang="en"><ruby><rt>only</rt></ruby></p>`, marked: []string{},
		},
		{name: "a mark over a list", body: "<!-- read-aloud: ja -->\n\n- x\n", want: "<!-- read-aloud: ja -->\n<ul>\n<li>x</li>\n</ul>", marked: []string{}},
		{name: "no language", body: "<!-- read-aloud: en_US -->\nKept.\n", want: "\n<p>Kept.</p>", marked: []string{}},
		{name: "a language that would write an attribute", body: "<!-- read-aloud: en\" onclick=\"x -->\nKept.\n", want: "\n<p>Kept.</p>", marked: []string{}},
	} {
		html := page(tt.body).HTML
		if diff := cmp.Diff(tt.want, strings.TrimRight(render.InjectTTS(html, wording.En), "\n")); diff != "" {
			t.Errorf("%s: InjectTTS (-want +got):\n%s", tt.name, diff)
		}
		if tt.marked == nil {
			tt.marked = []string{tt.want}
		}
		if diff := cmp.Diff(tt.marked, append([]string{}, render.MarkedParagraphs(html, wording.En)...)); diff != "" {
			t.Errorf("%s: MarkedParagraphs (-want +got):\n%s", tt.name, diff)
		}
		if !render.MayMarkReadAloud(tt.body) {
			t.Errorf("%s: MayMarkReadAloud = false, so the mark would never be looked for", tt.name)
		}
	}
	const cited = "<!-- read-aloud: en -->\nCited[^1] by [[Ghost]].\n\n[^1]: x\n"
	if got := render.InjectTTS(page(cited).HTML, wording.En); !strings.Contains(got, `data-tts="Cited by Ghost."`) {
		t.Errorf("what the page adds to the words is read aloud: %s", got)
	}
	if got := strings.Join(render.MarkedParagraphs(page(cited).HTML, wording.En), ""); !strings.Contains(got, `<p lang="en">Cited<sup>1</sup> by <span`) {
		t.Errorf("a paragraph read away from its page still leads to its footnote: %s", got)
	}
	for body, may := range map[string]bool{"Plain [[Other]].": false, "![[a.png]] ![[b.pdf|x]]": false, "![[a.png]] ![[Other#Dose|x]]": true} {
		if got := render.MayMarkReadAloud(body); got != may {
			t.Errorf("MayMarkReadAloud(%q) = %t, want %t", body, got, may)
		}
	}
}

func TestWhatThePageCarriesIsAskedOfItsMarkup(t *testing.T) {
	t.Parallel()
	drawn := page("<ruby>字<rt>じ</rt></ruby>\n\n```mermaid\ngraph TD\n```\n").HTML
	shown := page("`<rt>` `<div class=\"mermaid-diagram\" data-mermaid-key=\"x\">`\n\n<div class=\"mermaid-diagram\" data-mermaid-key=\"x\">\n").HTML
	if !render.CarriesReadings(drawn) || !render.CarriesDiagrams(drawn) || render.CarriesReadings(shown) || render.CarriesDiagrams(shown) {
		t.Errorf("a reading or a diagram is missed in\n%s\nor found in\n%s", drawn, shown)
	}
}

// TestAPageMovedIntoAnother holds the three rewrites a finished page takes to
// stand beside or inside another: its places renamed, dropped, or one level down.
func TestAPageMovedIntoAnother(t *testing.T) {
	t.Parallel()
	const body = "## Here ^b\n\nCited[^1] [[#Here]] [up](#) [out](Other.md#Dose) `id=\"x\" href=\"#x\"`\n\n###### Six\n\n[^1]: note\n"
	const html = `<h3 id="here" data-level="2">Here <span id="^b"></span></h3>
<p>Cited<sup id="fnref:1"><a href="#fn:1" class="footnote-ref" role="doc-noteref">1</a></sup> <a href="#here" class="wikilink">#Here</a> <a href="#">up</a> <a href="/notes/Notes/Other.md#dose">out</a> <code>id=&quot;x&quot; href=&quot;#x&quot;</code></p>
<h6 id="six" data-level="6">Six</h6>
<div class="footnotes" role="doc-endnotes">
<hr>
<ol>
<li id="fn:1">
<p>note&#160;<a href="#fnref:1" class="footnote-backref" role="doc-backlink">&#x21a9;&#xfe0e;</a></p>
</li>
</ol>
</div>
`
	got := page(body)
	if diff := cmp.Diff(html, got.HTML); diff != "" {
		t.Fatalf("HTML (-want +got):\n%s", diff)
	}
	places := []string{` id="here"`, ` id="^b"`, ` id="fnref:1"`, ` href="#fn:1"`, ` href="#here"`, ` href="#"`, ` id="six"`, ` id="fn:1"`, ` href="#fnref:1"`}
	renamed, dropped := html, html
	for _, place := range places {
		dropped = strings.Replace(dropped, place, "", 1)
		if place != ` href="#"` {
			renamed = strings.Replace(renamed, place, strings.NewReplacer(`="#`, `="#p-`, `="`, `="p-`).Replace(place), 1)
		}
	}
	if diff := cmp.Diff(dropped, render.StripAnchors(got.HTML)); diff != "" {
		t.Errorf("StripAnchors (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(strings.NewReplacer("<h3 ", "<h4 ", "</h3>", "</h4>").Replace(html), render.NestHeadings(got.HTML)); diff != "" {
		t.Errorf("NestHeadings (-want +got):\n%s", diff)
	}
	want := render.Result{
		HTML: renamed + `<p aria-describedby="p-a p-b"><label for="p-c">x</label></p>`, TitleAnchor: "p-t", Blocks: []string{"p-^b"},
		TOC: []render.TOCEntry{{Level: 2, Text: "Here", ID: "p-here"}, {Level: 6, Text: "Six", ID: "p-six"}},
	}
	got.HTML += `<p aria-describedby="a b"><label for="c">x</label></p>`
	got.TitleAnchor = "t"
	render.Qualify("p-", &got)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Qualify (-want +got):\n%s", diff)
	}
	if region := pipeline().ExcerptHTMLIn("side-", "Notes/Page.md", "Page", "Cited[^1] ![[Other#^lead]] [[#Here]]\n\n[^1]: note\n", wording.En); !strings.Contains(region.HTML, `<li id="side-fn:1">`) ||
		!strings.Contains(region.HTML, `<a href="/notes/Notes/Page.md#here"`) {
		t.Errorf("an excerpt in another page keeps places of its own there:\n%s", region.HTML)
	}
}

func TestInjectConceptTriggers(t *testing.T) {
	t.Parallel()
	html := page("[[Other#Dose|x]] [[Twin]] [m](Other.md) [[a & b.png]] [[Other]] [[日本]]").HTML
	got, refs := render.InjectConceptTriggers(html, func(p string) (string, bool) { return "an-id", p != "Notes/日本.md" })
	want := html
	for _, link := range []string{`Other.md#dose"`, `a%20&amp;%20b.png"`, `Other.md"`} {
		want = strings.Replace(want, link+` class="wikilink"`, link+` class="wikilink concept-link" data-concept="an-id"`, 1)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("InjectConceptTriggers (-want +got):\n%s", diff)
	}
	if want := []string{"Notes/Other.md", "Files/a & b.png"}; !reflect.DeepEqual(refs, want) {
		t.Errorf("refs = %q, want %q", refs, want)
	}
}

// TestHeadingLines holds the line an editor is sent to, and that a section the
// source cannot vouch for has none.
func TestHeadingLines(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]map[string]int{
		"Page\n===\n\n## A\n\n# Page\n":                       {"a": 3, "page-2": 5},
		"## Same\n\n## Same\n\n### Same\n":                    {"same": 0, "same-2": 2, "same-3": 4},
		"## Setup\n\n> [!tip]\n> ## Setup\n\n## Next\n":       {"next": 5},
		"%%\n## Shown\n%%\n\n## Shown\n\nx %%y%%\n\n## Last":  {"shown": 4, "last": 8},
		"```\n## Not\n```\n\nTwo\nlines\n---\n":               {"two-lines": 4},
		"![[Other#Under]]\n\n## Under\n\n> ## Quoted\n":       {"under-2": 2},
		"Words.\n\n<details>\n\n## In a fold\n\n</details>\n": {"in-a-fold": 4},
	} {
		got := page(body)
		if diff := cmp.Diff(want, got.HeadingLines("Page", body)); diff != "" {
			t.Errorf("HeadingLines(%q) (-want +got):\n%s", body, diff)
		}
	}
}

func TestTheOutlineLeavesOutWhatAClosedFoldHolds(t *testing.T) {
	t.Parallel()
	got := page("## A\n\n> [!note]- T\n> ## B\n\n## C\n")
	if diff := cmp.Diff([]render.TOCEntry{{Level: 2, Text: "A", ID: "a"}, {Level: 2, Text: "C", ID: "c"}}, got.Outline()); diff != "" {
		t.Errorf("Outline (-want +got):\n%s", diff)
	}
}

// TestLocations holds where a place declared outside the text leads, and that
// the page it was declared from says when it is not there.
func TestLocations(t *testing.T) {
	t.Parallel()
	r := pipeline()
	const at = "Notes/Other.md"
	result := r.HTMLIn("", at, "Other", "# Other\n\n"+shelf[at], wording.En)
	for _, tt := range []struct {
		link            graph.Wikilink
		display         string
		label, fragment string
		reason, fault   string
	}{
		{link: graph.Wikilink{Heading: "dose"}, label: "Dose", fragment: "dose"},
		{link: graph.Wikilink{Heading: "Dose"}, display: "x", label: "x", fragment: "dose"},
		{link: graph.Wikilink{Heading: "dose-2"}, label: "Dose", fragment: "dose-2"},
		{link: graph.Wikilink{Heading: "Other"}, label: "Other", fragment: "other"},
		{link: graph.Wikilink{Heading: "Dose#Under"}, label: "Dose › Under", fragment: "under"},
		{link: graph.Wikilink{Block: "LEAD"}, label: "^LEAD", fragment: "^lead"},
		{link: graph.Wikilink{Heading: "Gone"}, label: "Gone", fragment: "gone", fault: "link-section-missing"},
		{link: graph.Wikilink{Heading: "Dose#Gone"}, label: "Dose › Gone", fragment: "dose-gone", fault: "link-section-missing"},
		{link: graph.Wikilink{Block: "gone"}, label: "^gone", fault: "link-fragment-missing"},
	} {
		got := r.DeclaredLocation(at, &result, "Other", tt.link, tt.display, wording.En)
		fault := ""
		if got.Diagnostic != nil {
			fault = string(got.Diagnostic.Kind)
		}
		if got.Label != tt.label || got.Fragment != tt.fragment || fault != tt.fault || (got.Reason != "") != (tt.fault != "") {
			t.Errorf("DeclaredLocation(%+v) = %+v, fault %q; want %+v", tt.link, got, fault, tt)
		}
	}
	for want, link := range map[render.SourceLocation]graph.Wikilink{
		{Label: "^b"}:                     {Block: "b"},
		{Label: "A B", Fragment: "a-b"}:   {Heading: "A B"},
		{Label: "A › B", Fragment: "a-b"}: {Heading: "A#B"},
	} {
		if got := render.UncheckedLocation(link, ""); got != want {
			t.Errorf("UncheckedLocation(%+v) = %+v, want %+v", link, got, want)
		}
	}
	if got := render.UncheckedLocation(graph.Wikilink{Block: "b"}, "x"); got.Label != "x" {
		t.Errorf("an alias is not what the place is called: %+v", got)
	}
	for fragment, missing := range map[string]bool{"gone": true, "dose": false, "dose-1": false, "": false, "top": false, "^lead": false, "^gone": true} {
		address, ok := render.MarkdownAddress(fragment)
		if got := r.LinkGap(at, address); (ok && got != nil) != missing {
			t.Errorf("LinkGap(%q) = %+v, want missing = %t", fragment, got, missing)
		}
	}
	if got := r.LinkGap("Notes/Ghost.md", graph.Wikilink{Heading: "gone"}); got != nil {
		t.Errorf("LinkGap says %+v of a note that was never read", got)
	}
}

// TestTranscludedIdentity holds when an open page is told to reload: when words
// it took from another note moved, and only then.
func TestTranscludedIdentity(t *testing.T) {
	t.Parallel()
	stamp := func(host string, bodies captured) string {
		var notes []graph.NoteInput
		for p := range bodies {
			notes = append(notes, graph.NoteInput{RelPath: p})
		}
		return render.New(graph.BuildFromNotes(notes, files), bodies, library{}, library{}).HTMLIn("", "Notes/Page.md", "", host, wording.En).TranscludedIdentity
	}
	base := captured{"X.md": "# S\n\nIn.\n\n# T\n\nOut. ![[Y]]\n", "Y.md": "Deep."}
	for _, tt := range []struct {
		name, host string
		after      captured
		moves      bool
	}{
		{"words inside the excerpt", "![[X#S]]", captured{"X.md": "# S\n\nNew.\n\n# T\n\nOut. ![[Y]]\n", "Y.md": "Deep."}, true},
		{"words outside the excerpt", "![[X#S]]", captured{"X.md": "# S\n\nIn.\n\n# T\n\nNew. ![[Y]]\n", "Y.md": "Deep."}, false},
		{"a second section of the name", "![[X#S]]", captured{"X.md": "# S\n\nIn.\n\n# T\n\nOut. ![[Y]]\n\n# S\n", "Y.md": "Deep."}, true},
		{"an excerpt's own excerpt", "![[X]]", captured{"X.md": base["X.md"], "Y.md": "New."}, false},
		{"a note that is written", "![[Z]]", captured{"X.md": base["X.md"], "Z.md": "New."}, true},
		{"a note written without the section", "![[Z.md#S]]", captured{"Z.md": "New."}, true},
		{"the same words in another folder", "![[X]]", captured{"A/X.md": base["X.md"]}, true},
	} {
		if before := stamp(tt.host, base); before == "" || (before != stamp(tt.host, tt.after)) != tt.moves {
			t.Errorf("%s: the stamp was %q, want it moved = %t", tt.name, before, tt.moves)
		}
	}
	if stamp("![[X]]", base) == stamp("![[X]]\n\n![[X]]", base) {
		t.Error("one excerpt and two carry the same stamp")
	}
	for _, host := range []string{"Plain [[X]].", "`![[X]]` \\![[X]]", "```\n![[X]]\n```", "![[photo.png]]"} {
		if got := stamp(host, base); got != "" {
			t.Errorf("%q shows nobody else's words and carries the stamp %q", host, got)
		}
	}
}

type captured map[string]string

func (c captured) Transclusion(p string) (string, bool) { body, ok := c[p]; return body, ok }

func TestRefusedFiguresSayWhy(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		data string
		kind render.DiagnosticKind
		note string
	}{
		{strings.Repeat("a", figure.MaxBytes+1), render.DiagFigureTooLarge, "is 1.0 MiB, over the 1 MiB limit"},
		{"\xff\xfe<\x00", render.DiagFigureEncoding, "not valid UTF-8"},
		{"<iframe src=x></iframe>", render.DiagFigureNestedFrame, "<iframe>"},
		{"<meta http-equiv=refresh content=0>", render.DiagFigureLoadsElsewhere, "<meta"},
		{"<p onclick=x>", render.DiagFigureScriptOutside, "onclick"},
	} {
		in := figure.Inspect([]byte(tt.data))
		finding := render.FigureFinding(&in, int64(len(tt.data)))
		if note := render.FigureFindingNote(finding.Kind, finding.Detail, wording.En); finding.Kind != tt.kind || !render.IsFigureFinding(finding.Kind) || !strings.Contains(note, tt.note) {
			t.Errorf("a figure of %.30q is %s: %s; want %s: %s", tt.data, finding.Kind, note, tt.kind, tt.note)
		}
	}
	if render.IsFigureFinding(render.DiagWikilinkBroken) {
		t.Error("a broken link reads as a figure's finding")
	}
}
