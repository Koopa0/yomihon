package graph_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
)

func TestFenceOpens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		line   string
		marker byte
		n      int
	}{
		{line: "````text", marker: '`', n: 4},
		{line: "~~~", marker: '~', n: 3},
		{line: "``"},
		{line: "   ```", marker: '`', n: 3},
		{line: "    ```"},
		{line: "\t```"},
	}
	for _, tt := range tests {
		marker, n, ok := graph.FenceOpens(tt.line)
		if marker != tt.marker || n != tt.n || ok != (tt.n > 0) {
			t.Errorf("FenceOpens(%q) = (%q, %d, %v), want (%q, %d)", tt.line, marker, n, ok, tt.marker, tt.n)
		}
	}
}

func TestFenceCloses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		line   string
		opener int
		want   bool
	}{
		{line: "```", opener: 3, want: true},
		{line: "```", opener: 4},
		{line: "`````", opener: 4, want: true},
		{line: "~~~", opener: 3},
		{line: "```text", opener: 3},
		{line: "   ```  \r", opener: 3, want: true},
		{line: "    ```", opener: 3},
		{line: "\t```", opener: 3},
	}
	for _, tt := range tests {
		if got := graph.FenceCloses(tt.line, '`', tt.opener); got != tt.want {
			t.Errorf("FenceCloses(%q, '`', %d) = %v, want %v", tt.line, tt.opener, got, tt.want)
		}
	}
}

func TestHeadings(t *testing.T) {
	t.Parallel()
	// shown is the heading that must still be found after a block that hides one.
	const shown = "\n## Real\n"
	at := func(line, start int) []graph.Heading {
		return []graph.Heading{{Line: line, Start: start, Level: 2, Text: "Real"}}
	}
	tests := []struct {
		name string
		body string
		want []graph.Heading
	}{
		{"empty", "", nil},
		{"underlined with equals", "Title\n=====\n===\n", []graph.Heading{{Level: 1, Text: "Title"}}},
		{"underlined with dashes, indented three", "Title\n   ---\n", []graph.Heading{{Level: 2, Text: "Title"}}},
		{"underline indented four", "Title\n    ---\n", nil},
		{"underlined over two lines", "One line\nand another\n=====\n", []graph.Heading{{Level: 1, Text: "One line\nand another"}}},
		{"marked, indented three", "   ### Deep", []graph.Heading{{Level: 3, Text: "Deep"}}},
		{"marked, indented four", "    #### Not a heading\n", nil},
		{"marked after a tab", "\t# Tabbed in\n", nil},
		{"closing hashes", "##\tBalanced ##  \n", []graph.Heading{{Level: 2, Text: "Balanced"}}},
		{"closing hashes glued", "## Glued##\n", []graph.Heading{{Level: 2, Text: "Glued##"}}},
		{"seven marks", "####### Seven\n" + shown, at(2, 15)},
		{"mark glued to text", "#NotAHeading\n" + shown, at(2, 14)},
		{"marks with no words", "#### \n", []graph.Heading{{Level: 4}}},
		{"in a fence", "```\n# Fenced\n```\n" + shown, at(4, 18)},
		{"in a fence that shows a shorter one", "~~~~\n~~~\n# Fenced\n~~~~\n" + shown, at(5, 24)},
		{"in a fence that shows an indented closer", "```\n    ```\n# Fenced\n```\n" + shown, at(5, 26)},
		{"in an unclosed fence", "```\n# Fenced\n", nil},
		{"after an indented fence example", "    ```\n" + shown, at(2, 9)},
		{"in an HTML block", "<div>\nTitle\n===\n</div>\n" + shown, at(5, 24)},
		{"in a raw text block, over a blank line", "<pre>\n\n# Inside\n</pre>\n" + shown, at(5, 24)},
		{"a break rule", "prose\n\n---\n", nil},
		{"underline after a list item", "- item\n===\n", nil},
		{"underline after a quote", "> quoted\n===\n", nil},
		{"underline after indented code", "prose\n\n    code\n===\n", nil},
		{"underline after a heading", "## Marked\n===\n", []graph.Heading{{Level: 2, Text: "Marked"}}},
		{"a CRLF file", "# #\r\n\r\nOne\r\ntwo\r\n---\r\n", []graph.Heading{{Level: 1, Text: "#"}, {Line: 2, Start: 7, Level: 2, Text: "One\ntwo"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, graph.Headings(tt.body, graph.LineSkipZones(tt.body))); diff != "" {
				t.Errorf("Headings(%q) mismatch (-want +got):\n%s", tt.body, diff)
			}
		})
	}
}
