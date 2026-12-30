package render_test

import (
	"iter"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"

	"github.com/koopa0/yomihon/internal/render"
)

// stuck never finishes a line of this text within the highlighter's time, and
// broken panics after it has begun to answer.
var _ = lexers.Register(chroma.MustNewLexer(&chroma.Config{Name: "stuck", Filenames: []string{"*.stuck"}}, func() chroma.Rules {
	return chroma.Rules{"root": {{Pattern: `(a+)+b`, Type: chroma.Text}, {Pattern: `.|\n`, Type: chroma.Text}}}
}))

var _ = lexers.Register(broken{chroma.MustNewLexer(&chroma.Config{Name: "broken"}, func() chroma.Rules { return chroma.Rules{"root": {}} })})

type broken struct{ chroma.Lexer }

func (b broken) SetRegistry(*chroma.LexerRegistry) chroma.Lexer { return b }

func (broken) Tokenise(string, ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	return func(yield func(chroma.Token) bool) {
		yield(chroma.Token{Type: chroma.Keyword, Value: "half"})
		panic("unknown state in aaaa")
	}, nil
}

// TestCodeThatCannotBeColouredIsShownPlain holds the page around a fence the
// highlighter fails on, and that the finding never repeats the code.
func TestCodeThatCannotBeColouredIsShownPlain(t *testing.T) {
	t.Parallel()
	code := strings.Repeat("a", 32) + "<"
	for language, reason := range map[string]string{"stuck": "timed out", "broken": "failed"} {
		got := page("Before.\n\n```" + language + "\n" + code + "\n```\n\nAfter.\n")
		want := `<p>Before.</p>
<div class="y-code"><div class="y-code__head"><span class="y-code__lang" data-text="` + language + `"></span><div class="y-codecopy-slot"></div></div><pre class="chroma"><code>` + strings.Replace(code, "<", "&lt;", 1) + "\n</code></pre></div><p>After.</p>\n"
		if got.HTML != want {
			t.Errorf("a fence in %s:\n%s\nwant:\n%s", language, got.HTML, want)
		}
		if len(got.Diagnostics) != 1 || got.Diagnostics[0].Kind != render.DiagHighlightFailed || got.Diagnostics[0].Target != language || !strings.Contains(got.Diagnostics[0].Message, reason) || strings.Contains(got.Diagnostics[0].Message, "aaaa") {
			t.Errorf("a fence in %s is reported as %+v", language, got.Diagnostics)
		}
	}
	if got := render.SourceHTML("x.stuck", code); !strings.HasSuffix(got, `<pre class="chroma"><code>`+strings.Repeat("a", 32)+"&lt;</code></pre></div>") {
		t.Errorf("a file the highlighter fails on is shown as %q", got)
	}
}

func TestSourceHTML(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"board.canvas": `<span class="nt">&#34;a&#34;</span>`,
		"view.base":    `<span class="nt">&#34;a&#34;: </span>`,
		"main.go":      `<span class="s">&#34;a&#34;</span>`,
		"evil.nosuch":  `<span class="cl">{&#34;a&#34;: &#34;&lt;b&gt;&#34;}</span>`,
	} {
		if got := render.SourceHTML(name, `{"a": "<b>"}`); !strings.Contains(got, want) || strings.Contains(got, "<b>") {
			t.Errorf("SourceHTML(%q) = %s\nwant it to hold %s", name, got, want)
		}
	}
}

func TestIsText(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{"": true, "日本語 🖋\n": true, "text\x00more": false, "\xff\xfeA": false, "あ\xe6\x97": false} {
		if got := render.IsText([]byte(in)); got != want {
			t.Errorf("IsText(%q) = %t, want %t", in, got, want)
		}
	}
	for in, want := range map[string]bool{"あ\xe6": true, "あ\xe6\x97": true, "あ日": true, "あ\xff": false, "\x00\xe6": false} {
		if got := render.IsTextPrefix([]byte(in)); got != want {
			t.Errorf("IsTextPrefix(%q) = %t, want %t", in, got, want)
		}
	}
}

func TestWhatANameSaysTheFileIs(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]struct{ pdf, picture, file bool }{
		"Sources/Paper.PDF": {pdf: true, file: true},
		"a.SVG":             {picture: true, file: true},
		"board.canvas":      {},
		"v1.2":              {},
		"paper.pdf.md":      {},
		"pdf":               {},
	} {
		if pdf, picture, file := render.IsPDF(name), render.IsPicture(name), render.NamesAFile(name); pdf != want.pdf || picture != want.picture || file != want.file {
			t.Errorf("%q: PDF %t, picture %t, file %t; want %+v", name, pdf, picture, file, want)
		}
	}
}

// TestChromaCSS holds one sheet that colours a keyword for each theme, light on
// paper whatever the theme, and never over a rule of the page's own.
func TestChromaCSS(t *testing.T) {
	t.Parallel()
	const lightKeyword, darkKeyword = "#cf222e", "#ff7b72"
	light, dark, found := strings.Cut(render.ChromaCSS(), "@media not print")
	if !found || !strings.HasPrefix(strings.TrimSpace(light), "@layer ") || !strings.Contains(dark, `:root[data-theme="dark"]`) || !strings.Contains(dark, `:root:not([data-theme="light"])`) {
		t.Fatalf("the sheet is not one layer with a dark part kept off paper:\n%.200s", light)
	}
	if !strings.Contains(light, lightKeyword) || strings.Contains(light, darkKeyword) || !strings.Contains(dark, darkKeyword) || strings.Contains(dark, lightKeyword) {
		t.Error("a theme is given the other's colours")
	}
}
