package note_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/wording"
)

// A mark on a whole note has neither words nor a section to be named by, and
// under a heading that names the note its row still has to say what it leads to.
func TestAMarkOnAWholeNoteIsNamedUnderItsNote(t *testing.T) {
	t.Parallel()
	s := newShelfServer(t, shelfVault(), []machinemarks.Mark{
		{Kind: machinemarks.Thought, Path: "Notes/Source.md", Body: "about all of it", At: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)},
	})
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/marks?order=source", http.NoBody))
	if body := rec.Body.String(); !strings.Contains(body, ">"+wording.WholeSource.In(wording.ZhHant)+"</span>") {
		t.Errorf("the row of a mark on the whole note has no name: %s", body)
	}
}
