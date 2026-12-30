package render_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// destBody is one note carrying block addresses of every shape a reader
// actually writes: at the end of a paragraph, on a list item, inside a quote,
// and under a paragraph that runs over several lines.
const destBody = "FIRST paragraph.\n\n" +
	"SECOND the addressed paragraph. ^quux\n\n" +
	"- item one ^itm\n" +
	"- item two\n\n" +
	"> quoted line ^qq\n\n" +
	"LAST line one\nline two\n^under\n"

func blockRenderer(t *testing.T) *render.Pipeline {
	t.Helper()
	return newRenderer(t, []graph.NoteInput{{RelPath: "B.md"}}, nil, transclusions{"B.md": destBody})
}

// Authored marker bytes decide whether a block exists. A page id alone is
// insufficient: the excerpt must cut the same block and keep its authored text.
func TestSupportedBlockAddressesOnPageAndExcerpt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		line     string
		fragment string
		span     string
		literal  string
		cut      string
		found    bool
	}{
		{name: "paragraph", line: "Para ^abc-1", fragment: "^abc-1", span: `<span id="^abc-1"></span>`, cut: "Para ^abc-1", found: true},
		{name: "marker only", line: "^abc-1", fragment: "^abc-1", span: `<span id="^abc-1"></span>`, cut: "^abc-1", found: true},
		{name: "tab boundary", line: "Para\t^abc-1", fragment: "^abc-1", span: `<span id="^abc-1"></span>`, cut: "Para\t^abc-1", found: true},
		{name: "trailing spaces and tabs", line: "Para ^abc-1 \t", fragment: "^abc-1", span: `<span id="^abc-1"></span>`, cut: "Para ^abc-1 \t", found: true},
		{name: "carriage return ending the line", line: "Para ^abc-1\r", fragment: "^abc-1", span: `<span id="^abc-1"></span>`, cut: "Para ^abc-1\r", found: true},
		{name: "ASCII case", line: "Para ^AbC-1", fragment: "^abc-1", span: `<span id="^abc-1"></span>`, cut: "Para ^AbC-1", found: true},
		{name: "hyphen is significant", line: "Para ^abc-1", fragment: "^abc1", span: `<span id="^abc-1"></span>`},
		{name: "underscore", line: "Para ^a_b", fragment: "^a_b", literal: `<p>Para ^a_b</p>`},
		{name: "dot", line: "Para ^a.b", fragment: "^a.b", literal: `<p>Para ^a.b</p>`},
		{name: "Unicode", line: "Para ^\u304c", fragment: "^\u304c", literal: "<p>Para ^\u304c</p>"},
		{name: "punctuation", line: "Para ^abc!", fragment: "^abc!", literal: `<p>Para ^abc!</p>`},
		{name: "glued caret", line: "Para^abc-1", fragment: "^abc-1", literal: `<p>Para^abc-1</p>`},
		{name: "empty token", line: "Para ^", fragment: "^abc-1", literal: `<p>Para ^</p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("hit: page and excerpt block-address case %s", tt.name)
			body := "Outside before.\n\n" + tt.line + "\n\nOutside after.\n"
			page := newRenderer(t, nil, nil, nil).HTML("B.md", "", body, wording.En)
			if tt.span != "" {
				if !strings.Contains(page.HTML, tt.span) {
					t.Errorf("caught: supported block address lost page anchor: HTML(%q) missing %q:\n%s", tt.line, tt.span, page.HTML)
				}
			} else if strings.Contains(page.HTML, `<span id="^`) {
				t.Errorf("caught: unsupported block address became page anchor: HTML(%q) = %s", tt.line, page.HTML)
			}
			if tt.literal != "" && !strings.Contains(page.HTML, tt.literal) {
				t.Errorf("caught: unsupported block address lost authored text: HTML(%q) missing %q:\n%s", tt.line, tt.literal, page.HTML)
			}
			cut, found := render.Excerpt(body, tt.fragment)
			want := struct {
				Cut   string
				Found bool
			}{Cut: tt.cut, Found: tt.found}
			got := struct {
				Cut   string
				Found bool
			}{Cut: cut, Found: found}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("caught: unsupported block address answered excerpt or supported cut changed: Excerpt(%q, %q) (-want +got):\n%s", body, tt.fragment, diff)
			}
		})
	}
}

func TestUnsupportedBlockTailKeepsInlineFootnoteAndAdjacentNoteLink(t *testing.T) {
	t.Parallel()

	t.Run("inline footnote", func(t *testing.T) {
		t.Parallel()
		t.Log("hit: inline footnote block-address boundary")
		const body = "Para ^[note]\n"
		page := newRenderer(t, nil, nil, nil).HTML("B.md", "", body, wording.En)
		for _, want := range []string{`<sup id="fnref:1"><a href="#fn:1" class="footnote-ref" role="doc-noteref">1</a></sup>`, `<li id="fn:1">`, "note&#160;"} {
			if !strings.Contains(page.HTML, want) {
				t.Errorf("caught: inline footnote lost: HTML(%q) missing %q:\n%s", body, want, page.HTML)
			}
		}
		if strings.Contains(page.HTML, `<span id="^`) {
			t.Errorf("caught: inline footnote became page anchor: %s", page.HTML)
		}
		if cut, found := render.Excerpt(body, "^[note]"); cut != "" || found {
			t.Errorf("caught: inline footnote answered block excerpt: Excerpt() = (%q, %v), want (%q, false)", cut, found, "")
		}
	})

	t.Run("adjacent resolved note", func(t *testing.T) {
		t.Parallel()
		t.Log("hit: adjacent resolved note block-address boundary")
		const body = "Some text ^ref[[Note]]\n"
		r := newRenderer(t, []graph.NoteInput{{RelPath: "Note.md"}}, nil, transclusions{"Note.md": "A real note.\n"})
		page := r.HTML("B.md", "", body, wording.En)
		const want = `<p>Some text ^ref<a href="/notes/Note.md" class="wikilink">Note</a></p>`
		if !strings.Contains(page.HTML, want) {
			t.Errorf("caught: adjacent note link lost: HTML(%q) missing %q:\n%s", body, want, page.HTML)
		}
		if strings.Contains(page.HTML, `<span id="^`) {
			t.Errorf("caught: adjacent note tail became page anchor: %s", page.HTML)
		}
		if strings.ContainsAny(page.HTML, "\ue000\ue001\ue002\ue003") {
			t.Errorf("caught: adjacent note leaked private marker: %q", page.HTML)
		}
		if diff := cmp.Diff([]render.Diagnostic(nil), page.Diagnostics); diff != "" {
			t.Errorf("adjacent known note diagnostics (-want +got):\n%s", diff)
		}
		if cut, found := render.Excerpt(body, "^ref"); cut != "" || found {
			t.Errorf("caught: adjacent note tail answered block excerpt: Excerpt() = (%q, %v), want (%q, false)", cut, found, "")
		}
	})
}

// A link written at a block says which paragraph it means. Without an anchor
// on the destination the reader was told they were going to one block and
// arrived at the top of the note, with nothing on screen saying so.
func TestBlockAddressIsAnchoredOnItsBlock(t *testing.T) {
	t.Parallel()

	r := blockRenderer(t)
	page := r.HTML("B.md", "", destBody, wording.ZhHant)

	anchors := []struct {
		name string
		want string
	}{
		{name: "a paragraph", want: `<p>SECOND the addressed paragraph. <span id="^quux"></span></p>`},
		{name: "a list item", want: `<li>item one <span id="^itm"></span></li>`},
		{name: "a quoted line", want: `<span id="^qq"></span>`},
		{name: "a marker written under its block", want: `<span id="^under"></span>`},
	}
	for _, tt := range anchors {
		if !strings.Contains(page.HTML, tt.want) {
			t.Errorf("%s carries no anchor; want %s in:\n%s", tt.name, tt.want, page.HTML)
		}
	}
}

// The marker is left on screen exactly as the author wrote it. Hiding it is a
// separate question about what a reader should see, and this change does not
// answer it.
func TestBlockAddressStaysVisible(t *testing.T) {
	t.Parallel()

	r := blockRenderer(t)
	page := r.HTML("B.md", "", destBody, wording.ZhHant)
	for _, marker := range []string{"^quux", "^itm", "^qq", "^under"} {
		if !strings.Contains(page.HTML, marker) {
			t.Errorf("the marker %q is no longer on the page:\n%s", marker, page.HTML)
		}
	}
}

// A link to a block reaches the block. The address travels percent-escaped, so
// a block name is safe inside both the attribute and the URL, and the page's
// own anchor is what the browser lands on after it decodes it.
func TestBlockLinkAddressesTheBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "the way Obsidian writes one",
			body: "[[B#^quux]]\n",
			want: `<a href="/notes/B.md#%5Equux" class="wikilink">B#^quux</a>`,
		},
		{
			name: "the bare form",
			body: "[[B^quux]]\n",
			want: `<a href="/notes/B.md#%5Equux" class="wikilink">B^quux</a>`,
		},
		{
			name: "written in different capitals from the marker",
			body: "[[B#^QUUX]]\n",
			want: `<a href="/notes/B.md#%5Equux" class="wikilink">B#^QUUX</a>`,
		},
		{
			name: "a block address beside a section name",
			body: "[[B^quux#Internals]]\n",
			want: `<a href="/notes/B.md#%5Equux" class="wikilink">B^quux#Internals</a>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := blockRenderer(t)
			got := r.HTML("note.md", "", tt.body, wording.ZhHant)
			if !strings.Contains(got.HTML, tt.want) {
				t.Errorf("HTML(%q) missing %q:\n%s", tt.body, tt.want, got.HTML)
			}
			for _, d := range got.Diagnostics {
				if d.Kind == render.DiagLinkFragmentMissing {
					t.Errorf("a block the note carries was reported absent: %s", d.Message)
				}
			}
		})
	}
}

// A block the destination does not carry gets no fragment and says so. An
// address that reaches nothing is the one thing worse than no address: the
// reader is told where they are going and arrives somewhere else.
func TestBlockLinkWithNoSuchBlockDegradesAndReports(t *testing.T) {
	t.Parallel()

	r := blockRenderer(t)
	got := r.HTML("note.md", "", "[[B#^nope]]\n", wording.ZhHant)

	if !strings.Contains(got.HTML, `<a href="/notes/B.md" class="wikilink wikilink-degraded"`) {
		t.Errorf("the link did not fall back to the note itself:\n%s", got.HTML)
	}
	if strings.Contains(got.HTML, "#%5Enope") {
		t.Errorf("the link kept an address the destination has no anchor for:\n%s", got.HTML)
	}

	var messages []string
	for _, d := range got.Diagnostics {
		if d.Kind == render.DiagLinkFragmentMissing {
			messages = append(messages, d.Message)
		}
	}
	want := `no block in "B.md" matched "^nope"; the link leads to the note itself`
	if len(messages) != 1 || messages[0] != want {
		t.Errorf("fragment diagnostics = %q, want exactly one reading %q", messages, want)
	}
}

// Two blocks written under one name are one name: the first is where the
// address leads, the same reading the excerpt scan takes, and the second
// carries no anchor rather than a second element answering to it.
func TestRepeatedBlockAddressBelongsToTheFirstBlock(t *testing.T) {
	t.Parallel()

	const body = "FIRST paragraph. ^dup\n\nSECOND paragraph. ^dup\n"
	r := newRenderer(t, []graph.NoteInput{{RelPath: "B.md"}}, nil, transclusions{"B.md": body})
	page := r.HTML("B.md", "", body, wording.ZhHant)

	if !strings.Contains(page.HTML, `<p>FIRST paragraph. <span id="^dup"></span></p>`) {
		t.Errorf("the first block did not take the address:\n%s", page.HTML)
	}
	if strings.Count(page.HTML, `id="^dup"`) != 1 {
		t.Errorf("the address is stamped %d times, want once:\n%s", strings.Count(page.HTML, `id="^dup"`), page.HTML)
	}
	if !strings.Contains(page.HTML, `<p>SECOND paragraph. <span></span></p>`) {
		t.Errorf("the second block lost its text:\n%s", page.HTML)
	}
}

// A fragment is an offset into a page, so it is written only for a name that
// placed exactly one file. A name that placed none has no page, and one that
// placed several is never chosen between here.
func TestBlockLinkFragmentOnlyWhenTheNoteIsCertain(t *testing.T) {
	t.Parallel()

	t.Run("an unresolved target gets no link at all", func(t *testing.T) {
		t.Parallel()
		r := newRenderer(t, nil, nil, transclusions{"B.md": destBody})
		got := r.HTML("note.md", "", "[[Ghost#^quux]]\n", wording.ZhHant)
		if strings.Contains(got.HTML, "href=") {
			t.Errorf("an unresolved target must not become a link at all:\n%s", got.HTML)
		}
	})

	t.Run("an ambiguous target carrying the block still gets no link", func(t *testing.T) {
		t.Parallel()
		r := newRenderer(t, []graph.NoteInput{{RelPath: "a/Foo.md"}, {RelPath: "b/Foo.md"}}, nil,
			transclusions{"a/Foo.md": destBody, "b/Foo.md": destBody})
		got := r.HTML("note.md", "", "[[Foo#^quux]]\n", wording.ZhHant)
		if strings.Contains(got.HTML, "href=") {
			t.Errorf("an ambiguous target must not become a link at all:\n%s", got.HTML)
		}
	})

	t.Run("a resource that is not a note gets no fragment", func(t *testing.T) {
		t.Parallel()
		r := newRenderer(t, nil, []string{"Files/plan.pdf"}, nil)
		got := r.HTML("note.md", "", "[[plan.pdf#^quux]]\n", wording.ZhHant)
		if strings.Contains(got.HTML, "#%5Equux") {
			t.Errorf("a file nothing inside is addressable from here kept a fragment:\n%s", got.HTML)
		}
	})
}

// A marker shown inside a fenced code block is quoted text, not an address, on
// both surfaces: the page stamps nothing for it and a link naming it leads to
// the note itself.
func TestBlockAddressInsideAFenceIsNotAnAddress(t *testing.T) {
	t.Parallel()

	const body = "```\nsample line ^fenced\n```\n\nordinary paragraph.\n"
	r := newRenderer(t, []graph.NoteInput{{RelPath: "B.md"}}, nil, transclusions{"B.md": body})

	page := r.HTML("B.md", "", body, wording.ZhHant)
	if strings.Contains(page.HTML, `id="^fenced"`) {
		t.Errorf("a marker inside a fence was made into an anchor:\n%s", page.HTML)
	}

	got := r.HTML("note.md", "", "[[B#^fenced]]\n", wording.ZhHant)
	if strings.Contains(got.HTML, "#%5Efenced") {
		t.Errorf("a link named a marker the page shows as code:\n%s", got.HTML)
	}
}

// Every line the excerpt scan can match is a line the page anchors, so a link
// whose fragment survives always has somewhere to land. These are the shapes
// where the two could most easily disagree.
func TestBlockAddressAndExcerptScanAgreeOnUnusualLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		body       string
		address    string
		addressed  bool // the shape carries a block address at all
		reasonWhen string
	}{
		{
			name: "a heading line", address: "^hd", addressed: true,
			body: "## Section ^hd\n\nbody text.\n",
		},
		{
			name: "a line underlined into a heading", address: "^set", addressed: true,
			body: "Section ^set\n===\n\nbody text.\n",
		},
		{
			name: "an indented code line", address: "^ind", addressed: true,
			body: "paragraph.\n\n    sample ^ind\n",
		},
		{
			name: "a line of authored markup", address: "^raw", addressed: true,
			body: "<div>\nraw ^raw\n</div>\n",
		},
		{
			name: "a callout body line", address: "^cal", addressed: true,
			body: "> [!note] Title\n> quoted body ^cal\n",
		},
		{
			name: "a callout's own opening line", address: "^ttl", addressed: false,
			body: "> [!note] Title ^ttl\n> quoted body\n", reasonWhen: "the line is the callout's title",
		},
		{
			name: "a fenced line inside a callout", address: "^cf", addressed: false,
			body: "> [!note] T\n> ```\n> code ^cf\n> ```\n", reasonWhen: "the line is code",
		},
		{
			name: "a table row", address: "^tbl", addressed: false,
			body: "| a | b ^tbl |\n| --- | --- |\n| c | d |\n", reasonWhen: "the address sits inside a cell",
		},
		{
			name: "a table row with the address after its last cell", address: "^tt", addressed: false,
			body: "| a | b |\n| --- | --- |\n| c | d | ^tt\n", reasonWhen: "the row drops what follows its last cell",
		},
		{
			name: "a quoted table row", address: "^qt", addressed: false,
			body: "> [!note] T\n> | a | b |\n> | --- | --- |\n> | c | d | ^qt\n", reasonWhen: "the row drops what follows its last cell",
		},
		{
			name: "an address shown in a code span", address: "^cs", addressed: false,
			body: "text `^cs`\n", reasonWhen: "the address is quoted text",
		},
		{
			name: "an interior caret in a code span", address: "^right`", addressed: false,
			body: "The XOR expression is `result := left ^right`\n", reasonWhen: "the caret is inside a code span",
		},
		{
			name: "an interior caret in a code span written across lines", address: "^right`", addressed: false,
			body: "The XOR expression is `result := left\n^right`\n", reasonWhen: "the caret is inside a code span",
		},
		{
			name: "an interior caret on a code span's opening line", address: "^right", addressed: false,
			body: "The XOR expression is `result := left ^right\nmore`\n", reasonWhen: "the caret is inside a code span",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRenderer(t, []graph.NoteInput{{RelPath: "B.md"}}, nil, transclusions{"B.md": tt.body})
			page := r.HTML("B.md", "", tt.body, wording.ZhHant)
			got := r.HTML("note.md", "", "[[B#"+tt.address+"]]\n", wording.ZhHant)

			hasFragment := strings.Contains(got.HTML, "/notes/B.md#")
			hasAnchor := strings.Contains(page.HTML, `id="`+tt.address+`"`)

			if hasFragment && !hasAnchor {
				t.Errorf("the link carries a fragment the page has no anchor for\nlink: %s\npage: %s", got.HTML, page.HTML)
			}
			if hasAnchor != tt.addressed {
				t.Errorf("the page anchors this address = %v, want %v (%s):\n%s", hasAnchor, tt.addressed, tt.reasonWhen, page.HTML)
			}
			if hasFragment != tt.addressed {
				t.Errorf("the link addresses this block = %v, want %v (%s):\n%s", hasFragment, tt.addressed, tt.reasonWhen, got.HTML)
			}
		})
	}
}

// An interior caret in a code span is an expression being shown, not a block
// address, however the author wrapped the span: the CommonMark spec lets a
// line ending stand inside one, and goldmark draws it as a space. The tail
// match would otherwise take the closing backtick with it, leave goldmark an
// unmatched opener, and invent an id from the caret through that backtick.
// The last row is an ordinary address, which still takes its id: the rule is
// that a span owns its carets, not that carets stopped naming blocks.
func TestInteriorCaretInACodeSpanKeepsTheSpan(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		body      string
		want      string
		addressed bool
	}{
		{
			name: "written on one line",
			body: "The XOR expression is `result := left ^right`\n",
			want: "<code>result := left ^right</code>",
		},
		{
			name: "wrapped, the caret opening the second line",
			body: "The XOR expression is `result := left\n^right`\n",
			want: "<code>result := left ^right</code>",
		},
		{
			name: "wrapped, the caret inside the second line",
			body: "The XOR expression is `result := left\nx ^right`\n",
			want: "<code>result := left x ^right</code>",
		},
		{
			name: "wrapped, the caret on the opening line",
			body: "The XOR expression is `result := left ^right\nmore`\n",
			want: "<code>result := left ^right more</code>",
		},
		{
			// The stray backticks on either side pair only if the run of
			// lines a span is looked over is left unbounded, which would
			// swallow an address two paragraphs away from either of them.
			name:      "an address at the end of its paragraph",
			body:      "An aside about the ` character.\n\nreal paragraph ^genuine\n\nAnd another ` one.\n",
			want:      `<span id="^genuine"></span>`,
			addressed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRenderer(t, []graph.NoteInput{{RelPath: "B.md"}}, nil, transclusions{"B.md": tt.body})
			page := r.HTML("B.md", "", tt.body, wording.ZhHant)

			if !strings.Contains(page.HTML, tt.want) {
				t.Errorf("want %s in:\n%s", tt.want, page.HTML)
			}
			if got := strings.Contains(page.HTML, `id="^`); got != tt.addressed {
				t.Errorf("the page stamps a block address = %v, want %v:\n%s", got, tt.addressed, page.HTML)
			}
		})
	}
}

// A transcluded body's blocks belong to the note it came from, not to the note
// being read, so an excerpt brings no anchors with it. Left in, an address
// this note does not have would land the reader inside someone else's block.
func TestATranscludedBodyBringsNoBlockAnchors(t *testing.T) {
	t.Parallel()

	r := blockRenderer(t)
	got := r.HTML("note.md", "", "![[B]]\n", wording.ZhHant)

	if !strings.Contains(got.HTML, "SECOND the addressed paragraph.") {
		t.Fatalf("the embed did not reach the body at all:\n%s", got.HTML)
	}
	if strings.Contains(got.HTML, `id="^quux"`) {
		t.Errorf("an embedded note's block address was claimed by the page reading it:\n%s", got.HTML)
	}
}

// A code span is looked for over the run of lines goldmark reads together with
// the address, and that run ends where a block ends, not only at a blank line.
// Two stray backticks an author wrote on either side of a heading, a list
// item, a quote opener, a thematic break or a fence used to pair into a span
// goldmark never draws, and the ordinary paragraph caught between them lost
// its address on all three faces at once: the page stamped no id, the excerpt
// came back not found, and the check called a good link broken. The last two
// rows are a span that really does wrap a line ending, which still owns its
// caret: the window narrowed to the block, it did not shrink to the line.
func TestCodeSpanWindowStopsAtABlockBoundary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		body  string
		at    int
		owned bool
	}{
		{
			name: "an ATX heading on each side",
			body: "Before `\n## Heading\nA paragraph ^genuine\n## Other\nAfter `\n",
			at:   2,
		},
		{
			// "===" underlines the line above it and nothing else reads it,
			// so this row rests on that shape alone.
			name: "a line underlining a heading on each side",
			body: "Before `\n===\nA paragraph ^genuine\n===\nAfter `\n",
			at:   2,
		},
		{
			// "***" is a thematic break and never an underline, so this row
			// rests on that shape alone.
			name: "a thematic break on each side",
			body: "Before `\n***\nA paragraph ^genuine\n***\nAfter `\n",
			at:   2,
		},
		{
			// A list marker ends the line above it, not the one below: the
			// address is the item's own text, continued lazily.
			name: "a list item on each side",
			body: "Before `\n- an item\nA paragraph ^genuine\n- another item\nAfter `\n",
			at:   2,
		},
		{
			name: "a quote opening under the stray",
			body: "Before `\n> A paragraph ^genuine\n> after `\n",
			at:   1,
		},
		{
			name: "a callout opening under the stray",
			body: "Before `\n> [!note] Title\n> A paragraph ^genuine\n> after `\n",
			at:   2,
		},
		{
			// Tilde fences, so the boundary being read is the fence line and
			// not a backtick run the span reader would count.
			name: "a fenced block on each side",
			body: "Before `\n~~~\ncode\n~~~\nA paragraph ^genuine\n~~~\ncode\n~~~\nAfter `\n",
			at:   4,
		},
		{
			name:  "a span the author wrapped inside one paragraph",
			body:  "The XOR is `left ^genuine\nright` ends it\n",
			at:    0,
			owned: true,
		},
		{
			name:  "a span the author wrapped inside one quote",
			body:  "> The XOR is `left ^genuine\n> right` ends it\n",
			at:    0,
			owned: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			addressed := !tt.owned

			if got := render.CodeSpanOwnedAddresses(strings.Split(tt.body, "\n"))[tt.at]; got != tt.owned {
				t.Errorf("a code span owns the address = %v, want %v", got, tt.owned)
			}
			if _, found := render.Excerpt(tt.body, "^genuine"); found != addressed {
				t.Errorf("the excerpt finds the address = %v, want %v", found, addressed)
			}

			r := newRenderer(t, []graph.NoteInput{{RelPath: "B.md"}}, nil, transclusions{"B.md": tt.body})
			page := r.HTML("B.md", "", tt.body, wording.ZhHant)
			if got := strings.Contains(page.HTML, `<span id="^genuine"></span>`); got != addressed {
				t.Errorf("the page anchors the address = %v, want %v:\n%s", got, addressed, page.HTML)
			}
			if tt.owned && !strings.Contains(page.HTML, "<code>left ^genuine right</code>") {
				t.Errorf("the page no longer draws the span that owns the caret:\n%s", page.HTML)
			}
		})
	}
}

// The answer is read for a whole body at once, and each line's is its own: a
// run holds several addresses and several spans, and a span can hold the second
// of three addresses and neither of the others.
func TestCodeSpanOwnedAddressesAnswersEveryLineOfABody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want []bool
	}{
		{
			name: "addresses no span reaches, either side of a blank line",
			body: "plain\nword ^one\n\nother `x` ^two",
			want: []bool{false, false, false, false},
		},
		{
			name: "a closing backtick makes the raw address tail unsupported",
			body: "`a` ^one\n`b` `c ^two`\n`d` ^three",
			want: []bool{false, false, false},
		},
		{
			name: "the addresses either side of a span that holds a terminal candidate",
			body: "`a` ^one\n`b` `c ^two\nclose`\n`d` ^three",
			want: []bool{false, true, false, false},
		},
		{
			name: "a span the author wrapped holds the address inside it and not the one after",
			body: "x `left ^one\nright` ^two",
			want: []bool{true, false},
		},
		{
			name: "a span across three lines holds the two addresses between its backticks",
			body: "`a ^one\nb ^two\nc` d ^three",
			want: []bool{true, true, false},
		},
		{
			name: "a backtick either side of a heading pairs with nothing",
			body: "`a ^one\n## Heading\nb` ^two",
			want: []bool{false, false, false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := render.CodeSpanOwnedAddresses(strings.Split(tt.body, "\n"))
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("CodeSpanOwnedAddresses(%q) mismatch (-want +got):\n%s", tt.body, diff)
			}
		})
	}
}

// A paragraph whose every line ends in an address, which is what a transcript
// with one per line is, is a single run for the code-span question. The page
// and the excerpt read it once for the body; read once per line it cost the
// square of the lines, six seconds to view 2,000 of them. Four times the lines
// make about four times the allocations when the run is read once, and about
// sixteen times as many when each address reads it again, so a ratio of six
// separates them without a clock.
func TestBlockAddressCostGrowsLinearlyWithTheLinesOfARun(t *testing.T) {
	// Not parallel: testing.AllocsPerRun pins GOMAXPROCS for its measurement
	// and must not run alongside other parallel tests.
	r := blockRenderer(t)
	const line = "これは字幕の行です ^t\n"
	page := func(body string) { _ = r.HTML("note.md", "", body, wording.ZhHant) }

	tests := []struct {
		name string
		body func(lines int) string
		run  func(body string)
	}{
		{
			name: "the page stamps the anchors",
			body: func(lines int) string { return strings.Repeat(line, lines) },
			run:  page,
		},
		{
			name: "the page stamps the anchors in a callout body",
			body: func(lines int) string { return "> [!note] 字幕\n" + strings.Repeat("> "+line, lines) },
			run:  page,
		},
		{
			name: "the excerpt cuts to the last address",
			body: func(lines int) string { return strings.Repeat(line, lines) + "最後の行です ^last\n" },
			run: func(body string) {
				if _, found := render.Excerpt(body, "^last"); !found {
					t.Fatal("the excerpt did not find the last address")
				}
			},
		},
	}
	const lines = 200
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			small, large := tt.body(lines), tt.body(4*lines)
			smallAllocs := testing.AllocsPerRun(1, func() { tt.run(small) })
			largeAllocs := testing.AllocsPerRun(1, func() { tt.run(large) })
			if growth := largeAllocs / smallAllocs; growth > 6 {
				t.Errorf("%d addressed lines made %.0f allocations and %d made %.0f, %.1fx for 4x the lines; want at most 6x",
					lines, smallAllocs, 4*lines, largeAllocs, growth)
			}
		})
	}
}

// TestABlockAddressIsNeverShown holds that the address an author writes to
// name a block is syntax, not words: it leaves the page, the preview and the
// searchable text, while the id it made still answers a link, and a caret the
// author shows in a code span stays.
func TestABlockAddressIsNeverShown(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, body, shown, id string }{
		{"paragraph", "A claim. ^claim-1\n", "A claim.", "^claim-1"},
		{"list item", "- item ^item-1\n- other\n", "item", "^item-1"},
		{"quote", "> quoted ^quote-1\n", "quoted", "^quote-1"},
		{"heading", "## Heading ^h-1\n\ntext\n", "Heading", "^h-1"},
		{"known callout title", "> [!note] Title ^callout-1\n> body\n", "Title", ""},
		{"unknown callout title", "> [!zzz] Title ^callout-1\n> body\n", "Title", "^callout-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			page := newRenderer(t, nil, nil, nil).HTML("B.md", "", tt.body, wording.En)
			if strings.Contains(strings.ReplaceAll(page.HTML, `id="^`, `id="`), "^") {
				t.Errorf("a caret is shown on the page:\n%s", page.HTML)
			}
			if tt.id != "" && !strings.Contains(page.HTML, `id="`+tt.id+`"`) {
				t.Errorf("the page lost the id %q a link reaches:\n%s", tt.id, page.HTML)
			}
			if text := render.PlainText(tt.body); strings.Contains(text, "^") || !strings.Contains(text, tt.shown) {
				t.Errorf("PlainText(%q) = %q, want %q and no caret", tt.body, text, tt.shown)
			}
		})
	}

	page := newRenderer(t, nil, nil, nil).HTML("B.md", "", "Shown `^kept-1` here ^id-1\n", wording.En)
	if !strings.Contains(page.HTML, "<code>^kept-1</code>") {
		t.Errorf("a caret in a code span was removed:\n%s", page.HTML)
	}
	if text := render.PlainText("Shown `^kept-1` here ^id-1\n"); !strings.Contains(text, "^kept-1") || strings.Contains(text, "^id-1") {
		t.Errorf("PlainText = %q, want the code span's caret kept and the address gone", text)
	}
}

// TestAHeadingCarryingABlockAddressIsOneNameEverywhere holds that such a
// heading is named by its words alone wherever a reader or an author reaches
// it: the id the page stamps, a wikilink, a Markdown link, and an embed of the
// section all answer to "Heading", and none to the words with the address.
func TestAHeadingCarryingABlockAddressIsOneNameEverywhere(t *testing.T) {
	t.Parallel()

	const target = "# T\n\nintro\n\n## Heading ^anchor\n\nSECTION BODY\n\n## Next\n\nafter\n\n## Parent\n\n### Child ^kid\n\nCHILD BODY\n"
	notes := []graph.NoteInput{{RelPath: "T.md"}}
	r := newRenderer(t, notes, nil, transclusions{"T.md": target})

	page := r.HTML("T.md", "", target, wording.En)
	if !strings.Contains(page.HTML, `id="heading"`) || !strings.Contains(page.HTML, `id="^anchor"`) {
		t.Errorf("the page stamps the heading by its words and keeps the block id; HTML = %s", page.HTML)
	}
	for _, id := range page.TOC {
		if strings.Contains(id.Text, "^") {
			t.Errorf("the outline names the heading with its address: %q", id.Text)
		}
	}

	for name, link := range map[string]struct{ body, lands string }{
		"wikilink":      {"[[T#Heading]]", `T.md#heading"`},
		"markdown link": {"[x](T.md#Heading)", `T.md#heading"`},
		"a path":        {"[[T#Parent#Child]]", `T.md#child"`},
	} {
		got := r.HTML("S.md", "", link.body, wording.En)
		if !strings.Contains(got.HTML, link.lands) {
			t.Errorf("%s does not land on %s; HTML = %s", name, link.lands, got.HTML)
		}
		if len(got.Diagnostics) != 0 {
			t.Errorf("%s drew diagnostics %v", name, got.Diagnostics)
		}
	}

	embed := r.HTML("S.md", "", "![[T#Heading]]", wording.En)
	if !strings.Contains(embed.HTML, "SECTION BODY") || strings.Contains(embed.HTML, "after") || len(embed.Diagnostics) != 0 {
		t.Errorf("the embed does not cut the section; HTML = %s; diagnostics = %v", embed.HTML, embed.Diagnostics)
	}
	child := r.HTML("S.md", "", "![[T#Parent#Child]]", wording.En)
	if !strings.Contains(child.HTML, "CHILD BODY") || len(child.Diagnostics) != 0 {
		t.Errorf("the embed by a path does not cut the section; HTML = %s; diagnostics = %v", child.HTML, child.Diagnostics)
	}
}
