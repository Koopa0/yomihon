package vault_test

import (
	"testing"

	"github.com/koopa0/yomihon/internal/vault"
)

func TestATOMLBlockIsNeitherBodyNorFrontmatter(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, content, body string
		line                int
		found               bool
	}{
		{name: "a Hugo post", content: "+++\ntitle = \"A post\"\ndraft = true\n+++\n\n# Post\n", body: "\n# Post\n", line: 5, found: true},
		{name: "carriage returns", content: "+++\r\ntitle = 'A post'\r\n+++\r\nwords\r\n", body: "words\r\n", line: 4, found: true},
		{name: "a byte-order mark", content: "\xef\xbb\xbf+++\nweight = 1\n+++\nwords\n", body: "words\n", line: 4, found: true},
		{name: "a comment, a blank line and a table", content: "+++\n# fields\n\n[params]\nk = 1\n+++\nwords\n", body: "words\n", line: 7, found: true},
		{name: "a closing line that ends the file", content: "+++\ntitle = \"A post\"\n+++", line: 4, found: true},
		{name: "an empty block", content: "+++\n+++\nwords\n", body: "words\n", line: 3, found: true},
		{name: "never closed", content: "+++\ntitle = \"A post\"\nwords\n", body: "+++\ntitle = \"A post\"\nwords\n", line: 1},
		{name: "prose between two rows of plus signs", content: "+++\nA passage set apart.\n+++\nwords\n", body: "+++\nA passage set apart.\n+++\nwords\n", line: 1},
		{name: "a block further down", content: "words\n\n+++\na = 1\n+++\n", body: "words\n\n+++\na = 1\n+++\n", line: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := vault.Parse("Post.md", []byte(tt.content))
			if n.Body != tt.body || n.BodyLine != tt.line || n.TOMLFrontmatter != tt.found {
				t.Errorf("Parse(%q) = body %q from line %d, TOML %v; want body %q from line %d, TOML %v",
					tt.content, n.Body, n.BodyLine, n.TOMLFrontmatter, tt.body, tt.line, tt.found)
			}
			if n.HasFrontmatter || n.Frontmatter != nil {
				t.Errorf("Parse(%q) read the TOML as frontmatter: %v", tt.content, n.Frontmatter)
			}
		})
	}
}
