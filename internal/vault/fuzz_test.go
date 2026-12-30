package vault

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

// FuzzParse holds the parser of what anybody wrote to never failing, and to
// splitting a note without losing or inventing a byte of it.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", "hi\n", mark + mark + "# hi\n", mark + "---\r\na: 1\r\n---\r\nhi\r\n", "---\na: \"1\n---\nhi\n", "---\na: 1\na: 2\n---\nhi\n",
		"---\nb: &b {a: 1}\nm: {<<: *b}\n---\nhi\n", "---\nm:\n  c: d\n  <<:\n    c: &c {self: *c}\n    t:\n      ? [1]\n      : 2\n---\nhi\n",
		"---\na: 1\n--\n\nhi\n", "+++\na = 1\n+++\nhi\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256<<10 {
			t.Skip()
		}
		block, found := SplitFrontmatter(data)
		head, ok := bytes.CutSuffix(data, block.Body)
		if !ok || !found && len(head) != 0 && string(head) != mark {
			t.Errorf("the body %q is not what is left of the note %q", block.Body, data)
		}
		if found && !bytes.HasPrefix(data[block.ContentStart:], block.Content) {
			t.Errorf("the frontmatter %q is not at %d of the note %q", block.Content, block.ContentStart, data)
		}
		lines := bytes.Count(head, []byte("\n")) + 1
		if len(head) > 0 && found && head[len(head)-1] != '\n' {
			lines++ // the closing fence ends the file
		}
		if block.BodyStartLine != lines {
			t.Errorf("the body of %q starts on line %d, want %d", data, block.BodyStartLine, lines)
		}
		if found && OpensUnclosedFrontmatter(data) {
			t.Errorf("the block of %q is closed and unclosed", data)
		}
		n := Parse("note.md", data)
		if n.HasFrontmatter != found || !bytes.HasSuffix(block.Body, []byte(n.Body)) || !n.TOMLFrontmatter && n.Body != string(block.Body) {
			t.Errorf("Parse(%q) = %+v, want the split's own answer %q, %t", data, n, block.Body, found)
		}
		if utf8.Valid(data) && !utf8.ValidString(n.Body) {
			t.Errorf("Parse(%q) broke a character of the body %q", data, n.Body)
		}
	})
}
