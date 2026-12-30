package note_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/wording"
)

// A Markdown file is a note however its extension is spelled: it opens as one,
// and a link reaches it by its bare name. Two notes that differ only in extension share a bare
// name, so a link written with it is ambiguous and one naming the file is not.
func TestAMarkdownFileIsANoteWhateverItsExtensionIsSpelled(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeVaultNote(t, root, "UPPER.MD", "# Upper heading\n\nrarespelunker\n")
	writeVaultNote(t, root, "long.markdown", "# Long heading\n")
	writeVaultNote(t, root, "twin.md", "# Twin short\n")
	writeVaultNote(t, root, "twin.markdown", "# Twin long\n")
	writeVaultNote(t, root, "home.md", "[[upper]] [[long]] [rel](long.markdown)\n\n[[twin]] [[twin.markdown]]\n")
	srv := newServer(t, root)

	for rel, heading := range map[string]string{"UPPER.MD": "Upper heading", "long.markdown": "Long heading"} {
		code, page := get(t, srv.Client(), srv.URL+"/notes/"+rel)
		if code != http.StatusOK || !strings.Contains(page, "y-prose") || strings.Contains(page, "# "+heading) {
			t.Errorf("GET /notes/%s = %d, want the rendered note and not its source", rel, code)
		}
	}
	home := getInLanguage(t, srv.Client(), srv.URL+"/notes/home.md", wording.En)
	for href, want := range map[string]int{
		`href="/notes/UPPER.MD" class="wikilink`:      1,
		`href="/notes/long.markdown" class="wikilink`: 1,
		`<a href="/notes/long.markdown">rel</a>`:      1,
		`href="/notes/twin.markdown" class="wikilink`: 1,
		`href="/notes/twin.md" class="wikilink`:       0,
	} {
		if got := strings.Count(home, href); got != want {
			t.Errorf("the page writes %s %d times, want %d", href, got, want)
		}
	}
}
