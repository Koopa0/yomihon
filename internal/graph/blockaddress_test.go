package graph

import "testing"

func TestBlockAddress(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, line, want string }{
		{name: "paragraph, case kept", line: "Para ^AbC-1", want: "^AbC-1"},
		{name: "marker only", line: "^0-9--", want: "^0-9--"},
		{name: "tabs and a CRLF line end", line: "Para\t^abc-1 \t\r", want: "^abc-1"},
		{name: "last token", line: "全 ^first ^last", want: "^last"},
		{name: "heading with words", line: "# Title ^abc", want: "^abc"},
		{name: "heading of only the token", line: "> # ^abc"},
		{name: "hashes glued to the token", line: "#^abc"},
		{name: "no caret", line: "Para abc-1"},
		{name: "empty token", line: "Para ^"},
		{name: "glued caret", line: "Para^abc-1"},
		{name: "underscore", line: "Para ^a_b"},
		{name: "letters outside ASCII", line: "Para ^\u304c"},
		{name: "inline footnote", line: "Para ^[note]"},
		{name: "interior space", line: "Para ^a b"},
		{name: "nonbreaking boundary", line: "Para\u00a0^abc-1"},
		{name: "nonbreaking tail", line: "Para ^abc-1\u00a0"},
	} {
		if got := BlockAddress(tt.line); got != tt.want {
			t.Errorf("%s: BlockAddress(%q) = %q, want %q", tt.name, tt.line, got, tt.want)
		}
	}
}

func TestWithoutBlockAddresses(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Title ^abc":  "Title",
		"# ^0":        "#",
		"  ^0 ":       "  ^0 ",
		"Title\n^abc": "Title\n",
		"^a\n^b":      "^a\n^b",
	} {
		if got := WithoutBlockAddresses(text); got != want {
			t.Errorf("WithoutBlockAddresses(%q) = %q, want %q", text, got, want)
		}
	}
}
