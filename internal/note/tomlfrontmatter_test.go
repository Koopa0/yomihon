package note_test

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/wording"
)

func TestTOMLFieldsStandInNoteHealthAndNotInTheText(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hugo-post.md"), []byte("+++\ntitle = \"Molybdenum\"\n+++\n\nThe first paragraph.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newServer(t, root)
	page := html.UnescapeString(getInLanguage(t, srv.Client(), srv.URL+"/notes/hugo-post.md", wording.En))
	if strings.Contains(page, "Molybdenum") {
		t.Error("the page prints the note's TOML fields")
	}
	if said := noteConditions(t, page); !strings.Contains(said, wording.DiagFrontmatterTOMLNote.In(wording.En)) {
		t.Errorf("Note health does not say the TOML was not read: %s", said)
	}
	found := getInLanguage(t, srv.Client(), srv.URL+"/", wording.En)
	if strings.Contains(found, "Molybdenum") {
		t.Error("the home page quotes the note's TOML fields")
	}
}
