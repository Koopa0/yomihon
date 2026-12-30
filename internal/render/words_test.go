package render_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
)

// TestWords holds what search is given for a note: a line for each block, then
// what an excerpt shows of it, what it strikes through, and where a control
// the page adds would stand.
func TestWords(t *testing.T) {
	t.Parallel()
	eachCase(t, "testdata/words", searched)
}

func searched(body string) string {
	p := render.PlainProjection(body)
	var b strings.Builder
	start := 0
	for _, block := range p.Blocks {
		kind := "block"
		if block.Heading {
			kind = fmt.Sprintf("h%d", block.HeadingLevel)
		}
		fmt.Fprintf(&b, "%s: %q", kind, p.Text[start:block.End])
		if block.Verbatim {
			b.WriteString(" verbatim")
		}
		for _, r := range block.ContextRanges {
			fmt.Fprintf(&b, " %q", p.Text[r[0]:r[1]])
		}
		b.WriteByte('\n')
		start = block.End
	}
	for _, r := range p.FenceRanges {
		fmt.Fprintf(&b, "code: %q\n", p.Text[r[0]:r[1]])
	}
	shown, struck := display(&p)
	fmt.Fprintf(&b, "shown: %q\nstruck: %q\ncontrols after:", shown, struck)
	for _, at := range p.Insertions {
		fmt.Fprintf(&b, " %q", p.Text[max(0, at-4):at])
	}
	return b.String()
}

// display is what an excerpt shows of p, and which of it is struck through.
func display(p *render.Projection) (shown, struck string) {
	hidden, deleted := make([]bool, len(p.Text)), make([]bool, len(p.Text))
	for _, s := range p.DisplaySpans {
		for i := s.Start; i < s.End; i++ {
			hidden[i], deleted[i] = hidden[i] || s.Hidden, deleted[i] || s.Deleted
		}
	}
	var kept, gone strings.Builder
	for i := range len(p.Text) {
		if hidden[i] {
			continue
		}
		kept.WriteByte(p.Text[i])
		if deleted[i] {
			gone.WriteByte(p.Text[i])
		}
	}
	return kept.String(), gone.String()
}

// TestTheTitleHeadingIsDroppedOnce holds which heading the page's title stands
// for: search does not count that one as a heading of the text.
func TestTheTitleHeadingIsDroppedOnce(t *testing.T) {
	t.Parallel()
	for body, dropped := range map[string]bool{
		"# A *title* ##\n\nWords.":   true,
		"Words.\n\nA\n title\n===":   true,
		"%% x %%\n   # A\ttitle\nx":  true,
		"# Another\n\n# A title":     false,
		"## A title":                 false,
		"```\n# A title\n```\n\nx":   false,
		"> # A title\n\n- # A title": false,
	} {
		if got := render.DropsTitleHeading("A title", body); got != dropped {
			t.Errorf("DropsTitleHeading(%q) = %t, want %t", body, got, dropped)
		}
		counted := false
		for _, block := range render.PlainProjectionOfPage("A title", body).Blocks {
			counted = counted || block.Heading
		}
		if want := !dropped && !strings.HasPrefix(body, "```"); counted != want {
			t.Errorf("PlainProjectionOfPage(%q) counts a heading = %t, want %t", body, counted, want)
		}
	}
}

// TestExcerpt holds the part of a note an address cuts, and what a preview
// shows of the same address. An empty want is an address the note does not
// answer.
func TestExcerpt(t *testing.T) {
	t.Parallel()
	const note = "Lede.\n\n# Title\n\nOpening.\n\n## A &amp; <ruby>字<rt>じ</rt></ruby> {sequence=primary}\n\nUnder A.\n\n### Deep\n\nIn A.\n\n" +
		"```\n    ```\n## Fenced\n```\n\n    ~~~\n\nSetext\n---\n\n> ## Deep\n> quoted ^q\n\n- one\n- two ^row\n  more\n\n%% ^hid %%\n\n> [!note] T ^known\n\n> [!nosuch] T ^odd\n\n| a | ^cell\n\n    > [!note] T ^shown\n\n> ```\n> x\n> y ^code\n> ```\n> z ^after\n\nPara\nlines ^p\n\n^alone\n\n<pre/>\n\n## Raw\n"
	for _, tt := range []struct{ address, want, preview string }{
		{address: "a-字", want: "## A &amp; <ruby>字<rt>じ</rt></ruby> {sequence=primary}\n\nUnder A.\n\n### Deep\n\nIn A.\n\n```\n    ```\n## Fenced\n```\n\n    ~~~"},
		{address: "Title#Deep", want: "### Deep\n\nIn A.\n\n```\n    ```\n## Fenced\n```\n\n    ~~~"},
		{address: "Title#Nowhere"},
		{address: "Setext#Deep"},
		{address: "fenced"},
		{address: "raw"},
		{address: "^q", want: "> ## Deep\n> quoted ^q"},
		{address: "^ROW", want: "- two ^row\n  more"},
		{address: "^p", want: "Para\nlines ^p"},
		{address: "^alone", want: "^alone"},
		{address: "^hid"},
		{address: "^known"},
		{address: "^odd", want: "> [!nosuch] T ^odd"},
		{address: "^cell"},
		{address: "^shown", want: "> [!note] T ^shown"},
		{address: "^code"},
		{address: "^after", want: "> ```\n> x\n> y ^code\n> ```\n> z ^after"},
		{address: "", want: strings.Replace(note, "%% ^hid %%", "", 1), preview: "Lede."},
	} {
		slice, found := render.Excerpt(note, tt.address)
		if found != (tt.want != "") || found && strings.TrimSpace(slice) != strings.TrimSpace(tt.want) {
			t.Errorf("Excerpt(%q) = %q, %t; want %q", tt.address, slice, found, tt.want)
		}
		want := tt.preview
		if want == "" {
			want = tt.want
		}
		slice, found, narrowed := render.ExcerptPreview(note, tt.address)
		if found != (want != "") || narrowed != (tt.preview != "") || found && strings.TrimSpace(slice) != want {
			t.Errorf("ExcerptPreview(%q) = %q, %t, %t; want %q", tt.address, slice, found, narrowed, want)
		}
	}
	for body, want := range map[string]string{"# T\n\nA\n\n## B\n\nx": "# T\n\nA\n", "# T\n\nA": "", "A": ""} {
		narrowedTo := want
		if want == "" {
			want = body
		}
		if slice, _, narrowed := render.ExcerptPreview(body, ""); slice != want || narrowed != (narrowedTo != "") {
			t.Errorf("ExcerptPreview(%q) = %q, %t; want %q", body, slice, narrowed, want)
		}
	}
	for slice, want := range map[string]string{"## A [[N|b]] {sequence=local}\n\nx": "A b", "Under\n===": "Under", "x\n\n## A": ""} {
		if got := render.ExcerptHeading(slice); got != want {
			t.Errorf("ExcerptHeading(%q) = %q, want %q", slice, got, want)
		}
	}
}

func TestOpenings(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("very long clause ", 60)
	for _, tt := range []struct {
		body, opening, sentence, cover string
		more                           bool
	}{
		{body: "What it is. For whom.\n\nMore.\n\n## Part\n", opening: "What it is. For whom.\n\nMore.\n", sentence: "What it is.", cover: "What it is. For whom.", more: true},
		{body: "# Title\n\nShown%%hidden%% `a.b()`. Second\nline.\n\n### Deeper\n\nx", opening: "Shown `a.b()`. Second\nline.\n", sentence: "Shown a.b().", cover: "Shown%%hidden%% `a.b()`. Second\nline.", more: true},
		{body: "Title\n===\n\n<ruby>辞書<rt>じしょ</rt></ruby>はどこ？次。", opening: "<ruby>辞書<rt>じしょ</rt></ruby>はどこ？次。", sentence: "辞書はどこ？", cover: "<ruby>辞書<rt>じしょ</rt></ruby>はどこ？次。"},
		{body: "# Title\n\n## Part\n\nx", cover: "x"},
		{body: "## Part\n\nx", cover: "x"},
		{body: "「はい。」次。", opening: "「はい。」次。", sentence: "「はい。」", cover: "「はい。」次。"},
		{body: "See [a][r].\n\n[r]: x.md \"T\"", opening: "See [a][r].\n\n[r]: x.md \"T\"", sentence: "See a.", cover: "See [a][r].\n\n[r]: <x.md> \"T\""},
		{body: "- a list\n- of rows", opening: "- a list\n- of rows", sentence: "a list"},
		{body: "| a |\n|---|\n| b |\n\nx", opening: "| a |\n|---|\n| b |\n\nx", sentence: "a"},
		{body: "![only](a.png)", opening: "![only](a.png)", sentence: "only"},
		{body: "Version 3.2 of `it`", opening: "Version 3.2 of `it`", sentence: "Version 3.2 of it", cover: "Version 3.2 of `it`"},
		{body: long, opening: long, sentence: "", cover: strings.TrimSpace(long)},
		{body: " \n"},
	} {
		if got := render.Opening(tt.body); got != tt.opening {
			t.Errorf("Opening(%.40q) = %q, want %q", tt.body, got, tt.opening)
		}
		if got := render.OpeningSentence(tt.body); got != tt.sentence && tt.body != long {
			t.Errorf("OpeningSentence(%.40q) = %q, want %q", tt.body, got, tt.sentence)
		}
		if got, more := render.CoverParagraph(tt.body); strings.TrimSpace(got) != tt.cover || more != tt.more {
			t.Errorf("CoverParagraph(%.40q) = %q, %t; want %q, %t", tt.body, got, more, tt.cover, tt.more)
		}
	}
	if got := render.OpeningSentence(long); !strings.HasSuffix(got, "…") || len(got) >= len(long) {
		t.Errorf("a sentence with no end came back whole: %q", got)
	}

	const body = "Lede.\n\n## Cancel {sequence=primary}\n\nFirst. Second.\n\n### Under\n\n## Empty\n"
	for heading, want := range map[string]string{"Cancel": "First.", "Under": "", "Empty": "", "Missing": ""} {
		if got := render.SectionSentence(body, heading); got != want {
			t.Errorf("SectionSentence(%q) = %q, want %q", heading, got, want)
		}
	}
}

func TestTextContentIsTheWordsASelectionHolds(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		`<p>a <em>b</em>c<br>d &amp; <code>e()</code></p><p>f</p>`:        " a bc d & e()  f ",
		`<table><tr><td>a</td><td>b</td></tr></table>`:                    "   a  b   ",
		`<ruby>漢<rp>(</rp><rt>かん</rt>字<rtc>じ</rtc></ruby>の<!-- c -->話`:    "漢字の話",
		`<p>a</p><script>"<p>b</p>"</script><style>c</style>`:             " a ",
		`<template>x<template>y</template>z</template><p>w</p><rt>r</rt>`: " w ",
	} {
		if got := render.TextContent(in); got != want {
			t.Errorf("TextContent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCodeAtIsTheBlockAsItIsWritten(t *testing.T) {
	t.Parallel()
	res := page("before\n\n```go\nfor {\n\twork()\n}\n```\n\nbetween\n\n```\nplain\n```\n")
	text := render.TextContent(res.HTML)
	for _, tt := range []struct {
		from, to, code, language string
	}{
		{from: "\twork", to: "()", code: "\twork()", language: "go"},
		{from: "plain", to: "plain", code: "plain"},
		{from: "between", to: "between"},
		{from: "work", to: "between"},
		{from: "work", to: "plain"},
	} {
		start, end := strings.Index(text, tt.from), strings.Index(text, tt.to)+len(tt.to)
		code, language, ok := render.CodeAt(res.HTML, start, end)
		if code != tt.code || language != tt.language || ok != (tt.code != "") {
			t.Errorf("from %q to %q = %q, %q, %t; want %q, %q", tt.from, tt.to, code, language, ok, tt.code, tt.language)
		}
	}
}

// TestOverlay writes the words to mark between brackets and what is drawn as
// <1> for the first piece and <2> for the rest, with N for the note after it.
func TestOverlay(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, words, in, want string }{
		{"inside one text", "beta", `<p>Alpha beta.</p><p>x</p>`, `<p>Alpha <1>beta</mark>.</p>N<p>x</p>`},
		{"through an element", "ha beta ga", `<p>Alpha <em>beta</em> gamma</p>`, `<p>Alp<1>ha </mark><em><2>beta</mark></em><2> ga</mark>mma</p>N`},
		{"through two paragraphs", "two.  Three", `<p>One two.</p><p>Three four</p>`, `<p>One <1>two.</mark></p><p><2>Three</mark> four</p>N`},
		{"what markup spells", "< b &", `<p>a &lt; b &amp; c</p>`, `<p>a <1>&lt; b &amp;</mark> c</p>N`},
		{"past a reading", "境の", `<h2>国<ruby>境<rt>きょう</rt></ruby>の長</h2>`, `<h2>国<ruby><1>境</mark><rt>きょう</rt></ruby><2>の</mark>長</h2>N`},
		{"a list item keeps its note", "beta", `<ul><li>beta</li><li>x</li></ul>`, `<ul><li><1>beta</mark>N</li><li>x</li></ul>`},
		{"a scrolling table", "beta", `<div class="y-tablewrap"><table><tr><td>beta</td></tr></table></div>x`, `<div class="y-tablewrap"><table><tr><td><1>beta</mark></td></tr></table></div>Nx`},
		{"a table", "beta", `<table><tr><th>beta</th></tr></table>x`, `<table><tr><th><1>beta</mark></th></tr></table>Nx`},
		{"code", "beta", `<div class="y-code"><pre><code>beta</code></pre></div>x`, `<div class="y-code"><pre><code><1>beta</mark></code></pre></div>Nx`},
		{"a block of loose words", "beta", `<div class="callout-body">beta</div>`, `<div class="callout-body"><1>beta</mark>N</div>`},
		{"a fold's title", "beta", `<details><summary><div>beta</div></summary><p>x</p></details>y`, `<details><summary><div><1>beta</mark></div></summary><p>x</p></details>Ny`},
		{"a fold's body", "beta", `<details><summary>T</summary><p>beta</p>x</details>`, `<details><summary>T</summary><p><1>beta</mark></p>Nx</details>`},
		{"a fold's loose words", "beta", `<details><summary>T</summary>beta</details>x`, `<details><summary>T</summary><1>beta</mark>N</details>x`},
	} {
		at := strings.Index(render.TextContent(tt.in), tt.words)
		span := render.Span{Start: at, End: at + len(tt.words), First: "<1>", Rest: "<2>"}
		if got := render.Overlay(tt.in, []render.Span{span}, []render.Note{{At: span.End, HTML: "N"}}, "tail"); got != tt.want+"tail" {
			t.Errorf("%s = %s\nwant %s", tt.name, got, tt.want+"tail")
		}
	}
	const in = `<p>Alpha beta gamma</p>`
	spans := []render.Span{{Start: 1, End: 11, First: "<1>", Rest: "<2>"}, {Start: 7, End: 17, First: "<3>", Rest: "<4>"}}
	if got, want := render.Overlay(in, spans, nil, ""), `<p><1>Alpha </mark><2><3>beta</mark></mark><4> gamma</mark></p>`; got != want {
		t.Errorf("two marks over the same words = %s, want %s", got, want)
	}
	if got := render.Overlay(in, nil, nil, ""); got != in {
		t.Errorf("nothing to draw = %s, want it as it came", got)
	}
	if got := render.Overlay(in, nil, nil, "tail"); got != in+"tail" {
		t.Errorf("a tail alone = %s", got)
	}
}

// TestHeadingWords holds the id a heading's source gives it to the one its page
// stamps, which is how a link by that name lands.
func TestHeadingWords(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"A [[Other|name]] [[Other]]":                             "a-name-other",
		"a < b <kbd>K</kbd> `<u>c</u>`":                          "a-b-k-u-c-u",
		`\<sub>d</sub> <sub>e`:                                   "sub-d-sub-e",
		"Map<K,V> &amp; [<u>[[Other|f]]</u>]":                    "map-k-v-f",
		"<ruby>漢<rt lang=\"ja\">かん</rt></ruby> <!-- x > y --> z": "漢-z",
		"<!-- read-aloud: ja --> spoken <h3>x</h3>":              "spoken-h3-x-h3",
	} {
		if got := graph.SectionID(render.HeadingWords(raw)); got != want {
			t.Errorf("SectionID(HeadingWords(%q)) = %q, want %q", raw, got, want)
		}
		if r := page("## " + raw); len(r.TOC) != 1 || r.TOC[0].ID != want {
			t.Errorf("the page stamps %q with %+v, want %q", raw, r.TOC, want)
		}
	}
}
