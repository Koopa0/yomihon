package note_test

import (
	"net/url"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/wording"
)

// drawn renders Markdown as the page of a note in a small folder does.
func drawn(snap *snapshot.Generation) func(markdown string) string {
	return func(markdown string) string { return snap.Render("Notes/Page.md", markdown, wording.En).HTML }
}

func TestACitationKeepsTheWordsAndLinksInsideTheFolder(t *testing.T) {
	draw := drawn(scan(t, openVault(t, writeNotes(t, map[string]string{"Notes/Page.md": "words\n"})), nil).Current())
	fenced := func(quote string) string { return "> ```\n> " + quote + "\n> ```\n\n— [T](N.md)" }
	for _, tt := range []struct {
		name string
		in   note.Citation
		lang wording.Lang
		want string
	}{
		{name: "a passage of a section", in: note.Citation{Title: "Pipeline", Path: "Notes/P.md", Section: "Two signals", Quote: "It waits."}, want: "> It waits.\n\n— [Pipeline](Notes/P.md), Two signals"},
		{name: "a whole section", in: note.Citation{Title: "Pipeline", Path: "Notes/P.md", Section: "Two signals"}, want: "— [Pipeline](Notes/P.md), Two signals"},
		{name: "in Chinese", in: note.Citation{Title: "管線", Path: "Notes/管線.md", Section: "訊號", Quote: "等。"}, lang: wording.ZhHant, want: "> 等。\n\n— [管線](Notes/管線.md)，訊號"},
		{name: "with the reader's words", in: note.Citation{Title: "T", Path: "N.md", Quote: "x", Words: "\n  my first line\nmy second\n\n"}, want: "> x\n\n— [T](N.md)\n\n  my first line\nmy second"},
		{name: "no title", in: note.Citation{Path: "Notes/pipeline-notes.md", Quote: "x"}, want: "> x\n\n— [pipeline-notes](Notes/pipeline-notes.md)"},
		{name: "markup in the title and section", in: note.Citation{Title: "A [b] *c* `d` <e> &f\nand g\\", Path: "N.md", Section: "x_y_z\\"}, want: "— [A \\[b\\] \\*c\\* \\`d\\` \\<e\\> \\&f and g\\\\](N.md), x\\_y\\_z\\\\"},
		{name: "lines however they end", in: note.Citation{Title: "T", Path: "N.md", Quote: "one\r\ntwo\rthree"}, want: "> one\n> two\n> three\n\n— [T](N.md)"},

		// A quote the page would draw as anything but its words is fenced.
		{name: "a list", in: note.Citation{Title: "T", Path: "N.md", Quote: "1. first"}, want: fenced("1. first")},
		{name: "a heading", in: note.Citation{Title: "T", Path: "N.md", Quote: "# words"}, want: fenced("# words")},
		{name: "emphasis", in: note.Citation{Title: "T", Path: "N.md", Quote: "a *b* c"}, want: fenced("a *b* c")},
		{name: "HTML", in: note.Citation{Title: "T", Path: "N.md", Quote: "<img src=x onerror=1>"}, want: fenced("<img src=x onerror=1>")},
		{name: "a label the words after it may define", in: note.Citation{Title: "T", Path: "N.md", Quote: "see [a] now"}, want: fenced("see [a] now")},
		{name: "a character reference", in: note.Citation{Title: "T", Path: "N.md", Quote: "AT&amp;T"}, want: fenced("AT&amp;T")},
		{name: "a wikilink", in: note.Citation{Title: "T", Path: "N.md", Quote: "see [[Page]] now"}, want: fenced("see [[Page]] now")},
		{name: "a block name", in: note.Citation{Title: "T", Path: "N.md", Quote: "words ^block-id"}, want: fenced("words ^block-id")},
		{name: "a comment", in: note.Citation{Title: "T", Path: "N.md", Quote: "kept %%hidden%% kept"}, want: fenced("kept %%hidden%% kept")},
		{name: "a highlight", in: note.Citation{Title: "T", Path: "N.md", Quote: "a ==marked== word"}, want: fenced("a ==marked== word")},
		{name: "code", in: note.Citation{Title: "T", Path: "N.md", Quote: "x := 1", Code: true, Language: "c++"}, want: "> ```c++\n> x := 1\n> ```\n\n— [T](N.md)"},
		{name: "code with fences in it", in: note.Citation{Title: "T", Path: "N.md", Quote: "a ````` b\n```", Code: true}, want: "> ``````\n> a ````` b\n> ```\n> ``````\n\n— [T](N.md)"},
		{name: "code in a language that is not one word", in: note.Citation{Title: "T", Path: "N.md", Quote: "x", Code: true, Language: "go`\n# [x](y)"}, want: fenced("x")},

		// A path is a place in the folder and never an address elsewhere.
		{name: "spaces and parentheses", in: note.Citation{Title: "T", Path: "My notes (draft)/a(b.md"}, want: "— [T](<My notes (draft)/a(b.md>)"},
		{name: "a scheme", in: note.Citation{Title: "T", Path: "javascript:alert(1).md"}, want: "— [T](<./javascript:alert(1).md>)"},
		{name: "a host", in: note.Citation{Title: "T", Path: "//evil.example/x.md"}, want: "— [T](.///evil.example/x.md)"},
		{name: "a host in backslashes", in: note.Citation{Title: "T", Path: `\\evil.example\x.md`}, want: `— [T](<./\\\\evil.example\\x.md>)`},
		{name: "a fragment, a query and an escape", in: note.Citation{Title: "T", Path: "C#/Why?/%41.md"}, want: "— [T](C%23/Why%3F/%2541.md)"},
	} {
		if tt.lang == "" {
			tt.lang = wording.En
		}
		if diff := cmp.Diff(tt.want, note.Cite(&tt.in, tt.lang, draw)); diff != "" {
			t.Errorf("%s: Cite() (-want +got):\n%s", tt.name, diff)
		}
	}
}

func childrenOf(n ast.Node) []ast.Node {
	var children []ast.Node
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		children = append(children, c)
	}
	return children
}

// Whatever a note holds, a citation of it is one quotation that says the
// quote's own words and one line with one link, to that note.
func FuzzCite(f *testing.F) {
	for _, s := range [][4]string{
		{"cancel() does not wait", "Pipeline", "Notes/go/Pipeline.md", "Two signals"},
		{"````\n```\n# h", "T", "N.md", "S"},
		{"a\rb\r\n```\r\nc", "T\n\n# h\n\n```", "N\n.md", "S\r\n---"},
		{"line\n\n> nested\n\n- list\n1. one", "]( <a> )[", "a b/(c)/<d>.md", "`code` *s*"},
		{"x", "back\\", "\\<n>&amp;.md", "c\\"},
		{"\x00\x1b[31m\u2028\u202e x", "\x00", "\x1b.md", "\u2029"},
		{"x", "T", "javascript:alert(1).md", "S"},
		{"x", "T", "//evil.example/%41#a?b.md", "S"},
		{"<img src=x onerror=1> <!-- [a] &#60;", "T", "\\\\evil.example/x.md", "S"},
	} {
		f.Add(s[0], s[1], s[2], s[3], "go", false)
		f.Add(s[0], s[1], s[2], s[3], "x y`", true)
	}
	draw := drawn(scan(f, openVault(f, writeNotes(f, map[string]string{"Notes/Page.md": "words\n"})), nil).Current())
	f.Fuzz(func(t *testing.T, quote, title, path, section, language string, code bool) {
		for _, field := range []string{quote, title, path, section, language} {
			if !utf8.ValidString(field) {
				t.Skip("a note's text is UTF-8")
			}
		}
		out := note.Cite(&note.Citation{Title: title, Path: path, Section: section, Quote: quote, Code: code, Language: language}, wording.En, draw)
		if strings.ContainsRune(out, '\r') {
			t.Errorf("%q holds a carriage return, which Markdown reads as a line's end", out)
		}
		src := []byte(out)
		blocks := childrenOf(goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(src)))
		if strings.TrimSpace(quote) != "" {
			block, ok := blocks[0].(*ast.Blockquote)
			if !ok {
				t.Fatalf("%q does not open with a quotation", out)
			}
			sameWords(t, block, src, quote, code, draw(out[:strings.LastIndex(out, "\n\n— [")]))
			blocks = blocks[1:]
		}
		if len(blocks) != 1 {
			t.Fatalf("%q has %d blocks after the quotation, want the one line that names the source", out, len(blocks))
		}
		var links []*ast.Link
		_ = ast.Walk(blocks[0], func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck // the callback returns no error
			if link, ok := n.(*ast.Link); ok && entering {
				links = append(links, link)
			}
			return ast.WalkContinue, nil
		})
		if len(links) != 1 {
			t.Fatalf("%q has %d links in its last line, want one", out, len(links))
		}
		to := string(util.UnescapePunctuations(links[0].Destination))
		u, err := url.Parse(to)
		if err != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
			strings.HasPrefix(to, "/") || strings.HasPrefix(to, `\`) || u.Path != path && u.Path != "./"+path {
			t.Errorf("a citation of %q links to %q, want that path inside the folder (%v)", path, to, err)
		}
	})
}

// sameWords reports whether block says what quote does: line for line in a
// fence, and otherwise in the words the page draws.
func sameWords(t *testing.T, block *ast.Blockquote, src []byte, quote string, code bool, html string) {
	t.Helper()
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, s)
	}
	if inside := childrenOf(block); len(inside) == 1 {
		if fence, ok := inside[0].(*ast.FencedCodeBlock); ok {
			var got []byte
			for _, line := range fence.Lines().Sliced(0, fence.Lines().Len()) {
				got = append(got, line.Value(src)...)
			}
			lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(quote), "\n")
			for strings.TrimSpace(lines[0]) == "" {
				lines = lines[1:]
			}
			for strings.TrimSpace(lines[len(lines)-1]) == "" {
				lines = lines[:len(lines)-1]
			}
			if want := strings.Join(lines, "\n") + "\n"; string(got) != want {
				t.Errorf("the fence holds %q, want %q", got, want)
			}
			return
		}
	}
	if code || strings.ContainsAny(quote, "<[]&") {
		t.Errorf("%q is not fenced, and another reader may draw it as something else", src)
	}
	if got := render.TextContent(html); letters(got) != letters(quote) {
		t.Errorf("the page draws %q for the quote %q", got, quote)
	}
}
