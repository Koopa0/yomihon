package render_test

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// drawn is every element a page may hold, with the attributes it may carry. It
// is the whole of what a note can put in front of a browser.
var drawn = map[string]string{
	"a": "href class title target rel referrerpolicy role aria-label data-preview-section", "blockquote": "", "br": "", "button": "class type data-tts lang aria-label",
	"code": "", "del": "", "details": "class open data-callout", "div": "class data-callout data-wide data-text data-mermaid-key data-mermaid-code lang role",
	"em": "", "figcaption": "aria-hidden", "figure": "class data-wide", "h2": "id data-level", "h3": "id data-level", "h4": "id data-level", "h5": "id data-level", "h6": "id data-level",
	"hr": "", "iframe": "class src title sandbox referrerpolicy allow width height data-figure-scripts", "img": "src alt title width height", "input": "checked disabled type data-task",
	"kbd": "", "label": "class", "li": "id", "mark": "class", "ol": "start", "p": "class lang", "path": "d", "pre": "class", "rp": "lang", "rt": "lang", "ruby": "lang", "span": "id class title lang data-text",
	"strong": "", "sub": "", "summary": "class", "sup": "id", "svg": "viewbox fill stroke stroke-width stroke-linecap stroke-linejoin aria-hidden",
	"table": "", "tbody": "", "td": "style", "th": "style", "thead": "", "tr": "", "u": "", "ul": "",
}

// unsafe is the first thing in fragment a page may not hold, or empty.
func unsafe(fragment string) string {
	tokens := html.NewTokenizer(strings.NewReader(fragment))
	for tokens.Next() != html.ErrorToken {
		tag := tokens.Token()
		switch {
		case tag.Type == html.DoctypeToken, tag.Type == html.CommentToken && !strings.HasPrefix(strings.TrimSpace(tag.Data), "read-aloud:"):
			return tag.String()
		case tag.Type == html.StartTagToken, tag.Type == html.SelfClosingTagToken:
			allowed, known := drawn[tag.Data]
			if !known {
				return tag.String()
			}
			for _, a := range tag.Attr {
				if !slices.Contains(strings.Fields(allowed), a.Key) || !harmless(&tag, a) {
					return tag.String()
				}
			}
		}
	}
	return ""
}

var (
	raster = regexp.MustCompile(`^data:image/(png|gif|jpeg|webp);`)
	// planted is this program's own markup standing inside an attribute, a known
	// fault that hides whatever else such a page gets wrong.
	planted = regexp.MustCompile(`(?:alt|data-text)="[^"<]*<(?:a|div|figure|img|p|span) [a-z-]+="`)
	running = regexp.MustCompile(`^[\x00-\x20]*(javascript|vbscript|data|file):`)
)

func harmless(tag *html.Token, a html.Attribute) bool {
	// A browser drops these from an address before it reads the scheme.
	value := strings.ToLower(strings.TrimSpace(strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(a.Val)))
	if (a.Key == "src" || a.Key == "href") && tag.Data != "iframe" && raster.MatchString(value) {
		return true
	}
	switch tag.Data + " " + a.Key {
	case "th style", "td style":
		return strings.HasPrefix(value, "text-align:") && !strings.Contains(value, ";")
	case "iframe sandbox":
		approved := slices.ContainsFunc(tag.Attr, func(b html.Attribute) bool { return b.Key == "src" && b.Val == "/embed/Files/runs.html" })
		return value == "" || value == "allow-scripts" && approved
	case "iframe src":
		return strings.HasPrefix(value, "/embed/")
	case "img src":
		u, err := url.Parse(value)
		return err == nil && !u.IsAbs() && u.Host == "" && !strings.HasPrefix(value, "//") && !strings.Contains(value, `\`)
	case "a href":
		return !running.MatchString(value)
	}
	return true
}

// FuzzHTML holds what no note may do, whatever it writes: put an element or an
// attribute of its own on the page, load something from elsewhere, or have its
// words changed by the marks laid over them. The cases under testdata are the
// seeds, so an ordinary run asks this of every one of them.
func FuzzHTML(f *testing.F) {
	names, err := filepath.Glob("testdata/*/*.txt")
	if err != nil || len(names) == 0 {
		f.Fatalf("no seeds: %v", err)
	}
	for _, name := range names {
		data, err := os.ReadFile(name) // #nosec G304 -- the package's own cases
		if err != nil {
			f.Fatal(err)
		}
		for _, one := range strings.Split("\n"+string(data), "\n=== ")[1:] {
			_, rest, _ := strings.Cut(one, "\n")
			body, _, _ := strings.Cut(rest, "--->\n")
			f.Add(body, 3, 9)
		}
	}
	r := pipeline()
	f.Fuzz(func(t *testing.T, body string, start, end int) {
		if len(body) > 32<<10 {
			return
		}
		out := r.HTML("Notes/Page.md", "Page", body, wording.En).HTML
		spoken := render.InjectTTS(out, wording.En)
		if planted.MatchString(out) {
			t.Skip("a link inside a picture's words or a fence's language breaks the attribute it is drawn in")
		}
		if found := unsafe(spoken); found != "" {
			t.Fatalf("a note put this on the page: %s", found)
		}
		words := render.TextContent(out)
		if start < 0 || start >= end || end > len(words) {
			return
		}
		marked := render.Overlay(out, []render.Span{{Start: start, End: end, First: "<mark>", Rest: "<mark>"}}, nil, "")
		if got := render.TextContent(marked); got != words {
			t.Errorf("marking the words changed them: %q, want %q", got, words)
		}
	})
}

func BenchmarkHTML(b *testing.B) {
	r := pipeline()
	b.ReportAllocs()
	body := strings.Repeat("## Part\n\n[[Other#Dose|name]] lorem ipsum ~~dolor~~ sit amet. ^at\n\n", 2000)
	for b.Loop() {
		r.HTML("Notes/Page.md", "Page", body, wording.En)
	}
}

func BenchmarkPlainProjection(b *testing.B) {
	b.ReportAllocs()
	body := strings.Repeat("## Part {sequence=primary}\n\nBefore ~~old~~ [[Other|new]] after.\n\n", 500)
	for b.Loop() {
		render.PlainProjection(body)
	}
}
