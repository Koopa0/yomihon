package snapshot

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/koopa0/yomihon/internal/vault"
)

// TestReading holds what a page is told of a note: its title from its heading,
// else its frontmatter, else its file; what its frontmatter declares; and a block
// that never closes told apart from none.
func TestReading(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, time.July, 12, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		data string
		want Reading
	}{
		{
			"---\ntype: concept\ndraft: true\nslug: s\nlang: ja\ntitle: Written\ncreated: 2026-07-12\nupdated: 2026-08-01\n---\n# Heading\n",
			Reading{Title: "Heading", Titled: true, Type: "concept", Draft: true, Slug: "s", Language: "ja", Created: created, HasFrontmatter: true, Body: "# Heading\n", BodyLine: 10},
		},
		{"---\ntitle: Written\n---\n## Lesser\n", Reading{Title: "Written", Titled: true, HasFrontmatter: true, Body: "## Lesser\n", BodyLine: 4}},
		{"text\n", Reading{Title: "file name", Body: "text\n", BodyLine: 1}},
		{"---\n---\ntext\n", Reading{Title: "file name", HasFrontmatter: true, Body: "text\n", BodyLine: 3}},
		{"---\ntype: note\n--\n\ntext\n", Reading{Title: "file name", FrontmatterUnclosed: true, Body: "---\ntype: note\n--\n\ntext\n", BodyLine: 1}},
		{"---\n\ntext\n", Reading{Title: "file name", Body: "---\n\ntext\n", BodyLine: 1}},
	} {
		got := newReading(vault.Parse("N/file name.md", []byte(tt.data)), []byte(tt.data), testContract(t, t.TempDir()).ArticleLanguage())
		tt.want.RelPath, tt.want.ContentIdentity = "N/file name.md", vault.ContentIdentity([]byte(tt.data))
		if diff := cmp.Diff(tt.want, got, cmpopts.EquateEmpty()); diff != "" {
			t.Errorf("newReading(%q) (-want +got):\n%s", tt.data, diff)
		}
	}
	broken := []byte("---\ntype: [broken\nlang: 7\n---\n")
	if got := newReading(vault.Parse("n.md", broken), broken, testContract(t, t.TempDir()).ArticleLanguage()); !got.HasFrontmatter || got.FrontmatterDiagnostic == "" {
		t.Errorf("a block that does not parse = %+v, want it there with the reason", got)
	}
}
