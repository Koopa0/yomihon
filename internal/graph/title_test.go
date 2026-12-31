package graph

import (
	"testing"

	"github.com/koopa0/yomihon/internal/vault"
)

func TestTitleOf(t *testing.T) {
	t.Parallel()
	declared := map[string]any{"title": "  Declared   title "}
	tests := []struct {
		name string
		note vault.Note
		want string
	}{
		{"the first level-one heading, wherever it stands", vault.Note{Frontmatter: declared, Body: "## Lede\n\n# First\n\n# Second\n"}, "First"},
		{"a heading with no words is passed over", vault.Note{Body: "# \n\n# Second\n"}, "Second"},
		{"the declared title when there is no heading", vault.Note{Frontmatter: declared, Body: "Prose.\n"}, "Declared title"},
		{"a blank declared title falls through", vault.Note{RelPath: "dir/note.ja.md", Frontmatter: map[string]any{"title": "  "}}, "note.ja"},
		{"a declared title that is not text falls through", vault.Note{RelPath: "a.md", Frontmatter: map[string]any{"title": 42}}, "a"},

		{"emphasis and code marks", vault.Note{Body: "#   The   **bold** `code` title ##\n"}, "The bold code title"},
		{"a link and a wikilink name their words", vault.Note{Body: "# [Docs](https://example.com) and [[Other|alias]]\n"}, "Docs and alias"},
		{"an escape and an entity resolve", vault.Note{Body: "# Fish &amp; \\*chips\\*\n"}, "Fish & *chips*"},
		{"code is literal", vault.Note{Body: "# Use `&amp;` in `a\\*b`\n"}, "Use &amp; in a\\*b"},
		{"an underlined heading over two lines", vault.Note{Body: "First line\nsecond line\n===\n"}, "First line second line"},
		{"an inline footnote", vault.Note{Body: "# Title^[inline footnote]\n"}, "Title"},
		{"a footnote reference", vault.Note{Body: "# Title[^1]\n\n[^1]: The note.\n"}, "Title"},
		{"a reference to no footnote is text", vault.Note{Body: "# Title[^1]\n"}, "Title[^1]"},
		{"a block address", vault.Note{Body: "# Title ^t-1\n"}, "Title"},
		{"a heading that is only a block address keeps it", vault.Note{Body: "# ^0\n"}, "^0"},
		{"only the last closing run is marks", vault.Note{Body: "# a b #  #\n"}, "a b #"},
		{"a run that is the whole of the words is text", vault.Note{Body: "# #\n"}, "#"},

		{"a comment hides the lines it covers", vault.Note{Body: "Intro %% start\n# hidden\nend %% \n# Real\n"}, "Real"},
		{"a comment inside the heading line", vault.Note{Body: "# Real %% a note %% Title\n"}, "Real Title"},
		{"a comment that never closes hides the rest", vault.Note{RelPath: "a.md", Body: "%% never closed\n# Hidden\n"}, "a"},
		{"an HTML comment opened mid-line", vault.Note{Body: "text <!--\n# hidden\n-->\n# Real\n"}, "Real"},
		{"a comment marker in a fence is code", vault.Note{Body: "```\n%%\n```\n\n# Real\n"}, "Real"},
		{"a comment marker in a code span is part of the title", vault.Note{Body: "# Use `%%` marks\n"}, "Use %% marks"},
		{"a math block hides its lines", vault.Note{Body: "$$ a %% b %% c\n# hidden\n$$\n\n# Real\n"}, "Real"},
		{"a math marker with no partner is text", vault.Note{Body: "$$ only once\n\n# Real\n"}, "Real"},
		{"a math marker in a fence pairs with none outside", vault.Note{Body: "```\n$$\n```\n\n# Real\n\nprice $$ 5\n"}, "Real"},
		{"an escaped math marker is text", vault.Note{Body: "Costs \\$$5\n# Real\nmore $$ x\n"}, "Real"},
		{"a math marker in a comment opens no block", vault.Note{Body: "%% $$ %%\n# Real\n\n$$\nx\n$$\n"}, "Real"},
	}
	for _, tt := range tests {
		if got := TitleOf(&tt.note); got != tt.want {
			t.Errorf("%s: TitleOf(%q) = %q, want %q", tt.name, tt.note.Body, got, tt.want)
		}
	}
}

func TestFirstTitleHeadingSaysWhichLinesItTakes(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]TitleHeading{
		"%%\nhidden\n%%\n# Title\n": {Words: "Title", Line: 3, Lines: 1},
		"a\nb\n===\n":               {Words: "a b", Line: 0, Lines: 3},
	} {
		if got, ok := FirstTitleHeading(body); !ok || got != want {
			t.Errorf("FirstTitleHeading(%q) = %+v, %v, want %+v", body, got, ok, want)
		}
	}
}
