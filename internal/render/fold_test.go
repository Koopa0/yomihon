package render_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

const (
	foldOpener  = `<details class="y-fold">`
	foldSummary = `<summary class="y-fold__name">`
)

func TestAPairedFoldIsAFold(t *testing.T) {
	t.Parallel()
	r := newRenderer(t, nil, nil, nil)

	for _, tt := range []struct {
		name, body string
		want       []string
		escaped    []string
	}{
		{
			name: "around Markdown",
			body: "<details><summary>Raw log</summary>\n\n```\nlog\n```\n\n</details>\n\nAfter.\n",
			want: []string{foldOpener + foldSummary + "Raw log</summary>", "log", "</details>", "<p>After.</p>"},
		},
		{
			name: "that starts open",
			body: "<details open>\n<summary>Raw log</summary>\n\nlog\n\n</details>\n",
			want: []string{`<details class="y-fold" open>`, foldSummary, "Raw log</summary>", "<p>log</p>", "</details>"},
		},
		{
			name: "written in one block",
			body: "<details><summary>Raw log</summary>log</details>\n",
			want: []string{foldOpener + foldSummary + "Raw log</summary>log</details>"},
		},
		{
			name: "one inside another",
			body: "<details>\n<summary>Outer</summary>\n\n<details>\n<summary>Inner</summary>\n\nlog\n\n</details>\n\nrest\n\n</details>\n",
			want: []string{foldOpener, "Outer", foldOpener, "Inner", "<p>log</p>", "</details>", "<p>rest</p>", "</details>"},
		},
		{
			name: "in a list item",
			body: "- item\n\n  <details>\n  <summary>Raw log</summary>\n\n  log\n\n  </details>\n",
			want: []string{"<li>", foldOpener, "Raw log</summary>", "log", "</details>", "</li>"},
		},
		{
			name: "around a callout",
			body: "<details>\n<summary>Raw log</summary>\n\n> [!note] Title\n> words\n\n</details>\n",
			want: []string{foldOpener, `<div class="callout`, "words", "</div></div>", "</details>"},
		},
		{
			name:    "with no closer",
			body:    "<details>\n<summary>Raw log</summary>\n\nlog\n",
			escaped: []string{"&lt;details&gt;", "&lt;summary&gt;Raw log&lt;/summary&gt;"},
		},
		{
			name:    "with no opener",
			body:    "log\n\n</details>\n",
			escaped: []string{"&lt;/details&gt;"},
		},
		{
			name:    "with a summary left open",
			body:    "<details>\n<summary>Raw log\n\nlog\n\n</details>\n",
			want:    []string{foldOpener, "&lt;summary&gt;Raw log", "<p>log</p>", "</details>"},
			escaped: []string{"&lt;summary&gt;"},
		},
		{
			name:    "a summary with nothing to fold",
			body:    "<summary>Raw log</summary>\n",
			escaped: []string{"&lt;summary&gt;Raw log&lt;/summary&gt;"},
		},
		{
			name:    "carrying any other attribute",
			body:    "<details ontoggle=\"alert(1)\">\n<summary onclick=\"alert(1)\">Raw log</summary>\n\nlog\n\n</details>\n",
			escaped: []string{"&lt;details ontoggle=&quot;alert(1)&quot;&gt;", "&lt;summary onclick=", "&lt;/details&gt;"},
		},
		{
			name:    "inside a line",
			body:    "a <details><summary>b</summary>c</details> d\n",
			escaped: []string{"&lt;details&gt;&lt;summary&gt;b&lt;/summary&gt;c&lt;/details&gt;"},
		},
		{
			name:    "opened in a callout and closed after it",
			body:    "> [!note] Title\n> <details>\n\nlog\n\n</details>\n",
			escaped: []string{"&lt;details&gt;", "&lt;/details&gt;"},
		},
		{
			name:    "opened before a callout and closed in it",
			body:    "<details>\n\n> [!note] Title\n> </details>\n\nlog\n",
			escaped: []string{"&lt;details&gt;", "&lt;/details&gt;"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := r.HTML("note.md", "", tt.body, wording.En).HTML
			at := 0
			for _, piece := range tt.want {
				next := strings.Index(got[at:], piece)
				if next < 0 {
					t.Fatalf("%q does not follow what came before it in:\n%s", piece, got)
				}
				at += next + len(piece)
			}
			for _, piece := range tt.escaped {
				if !strings.Contains(got, piece) {
					t.Errorf("%q is not shown as text in:\n%s", piece, got)
				}
			}
			if len(tt.want) == 0 && strings.Contains(got, "y-fold") {
				t.Errorf("a tag with no partner became markup:\n%s", got)
			}
		})
	}
}

var structuralTag = regexp.MustCompile(`<(/?)(details|summary|div|li|ul|blockquote)\b[^>]*>`)

// An element left open, or closed inside another, reaches past the note into
// the page around it, so whatever a note writes its folds must nest.
func TestFoldsNestWhateverTheNoteWrites(t *testing.T) {
	t.Parallel()
	r := newRenderer(t, nil, nil, nil)

	pieces := []string{
		"<details>", "<details open>", "</details>", "<summary>", "</summary>", "<details><summary>x</summary>",
		"> [!note]- Title\n> <details>", "> [!note] Title\n> </details>", "- <details>", "> <summary>",
	}
	const length = 4
	for n := range pow(len(pieces), length) {
		var body strings.Builder
		for range length {
			body.WriteString(pieces[n%len(pieces)] + "\n\n")
			n /= len(pieces)
		}
		got := r.HTML("note.md", "", body.String(), wording.En).HTML
		var open []string
		for _, tag := range structuralTag.FindAllStringSubmatch(got, -1) {
			switch {
			case tag[1] == "":
				open = append(open, tag[2])
			case len(open) == 0 || open[len(open)-1] != tag[2]:
				t.Fatalf("%s closes while %v is open, for the note\n%s\npage:\n%s", tag[0], open, body.String(), got)
			default:
				open = open[:len(open)-1]
			}
		}
		if len(open) > 0 {
			t.Fatalf("%v is left open, for the note\n%s\npage:\n%s", open, body.String(), got)
		}
	}
}

func pow(base, exponent int) int {
	n := 1
	for range exponent {
		n *= base
	}
	return n
}

func TestTheOutlineOmitsHeadingsInsideAClosedFold(t *testing.T) {
	t.Parallel()
	r := newRenderer(t, nil, nil, nil)

	body := "## Before\n\n<details>\n<summary>Answer</summary>\n\n## Hidden\n\n</details>\n\n<details open>\n\n## Shown\n\n</details>\n\n## After\n"
	want := []render.TOCEntry{
		{Level: 2, Text: "Before", ID: "before"},
		{Level: 2, Text: "Shown", ID: "shown"},
		{Level: 2, Text: "After", ID: "after"},
	}
	got := r.HTML("note.md", "", body, wording.En)
	if diff := cmp.Diff(want, got.Outline()); diff != "" {
		t.Errorf("Outline() (-want +got):\n%s", diff)
	}
}
