package mark_test

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/wording"
)

func (r *rig) progressPath() string { return filepath.Join(r.store.Dir(), "progress.json") }

func (r *rig) progress() string { return contents(r.t, r.progressPath()) }

// placeIn is the request that keeps the bookmark in note.
func placeIn(note string) fields {
	return fields{"path": note, "anchor": "section-one", "offset": 420, "identity": anIdentity}
}

type moved struct {
	Bookmark mark.Bookmark  `json:"bookmark"`
	Previous *mark.Bookmark `json:"previous"`
}

func (r *rig) putBookmark(body fields) moved {
	r.t.Helper()
	return decoded[moved](r.t, r.do(http.StatusOK, http.MethodPut, "/bookmark", body))
}

// undoing is the request that puts b back where replaces is kept, the time of a
// bookmark or nil for none.
func undoing(b *mark.Bookmark, replaces any) fields {
	return fields{"path": b.RelPath, "anchor": b.Anchor, "offset": b.Offset, "identity": b.Identity, "at": b.At, "replaces": replaces}
}

// A move and a deletion are both undone with what they answered, and the file is
// then as it was, byte for byte.
func TestTheBookmarkIsMovedClearedAndPutBack(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.do(http.StatusNoContent, http.MethodGet, "/bookmark", nil)
	r.do(http.StatusNotFound, http.MethodDelete, "/bookmark", nil)
	if entries, err := os.ReadDir(r.conf); err != nil || len(entries) != 0 {
		t.Errorf("asking after a bookmark that is not there made %v, %v", entries, err)
	}

	first := r.putBookmark(placeIn(aNote))
	want := mark.Bookmark{RelPath: aNote, Anchor: "section-one", Offset: 420, Identity: anIdentity, At: first.Bookmark.At}
	if first.Previous != nil || first.Bookmark != want {
		t.Errorf("the first bookmark was answered %+v", first)
	}
	if at := want.At; time.Since(at) > time.Minute || at.Location() != time.UTC || !at.Equal(at.Truncate(time.Millisecond)) {
		t.Errorf("the bookmark was kept at %s, want now, in UTC and to the millisecond", at)
	}
	got := r.do(http.StatusOK, http.MethodGet, "/bookmark", nil)
	shown := fields{"path": aNote, "anchor": "section-one", "offset": 420.0, "at": want.At.Format(time.RFC3339Nano)}
	if diff := cmp.Diff(shown, decoded[fields](t, got)); diff != "" || got.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("GET, cached %q (-want +got):\n%s", got.Header().Get("Cache-Control"), diff)
	}

	before := r.progress()
	time.Sleep(2 * time.Millisecond) // two bookmarks of one millisecond are not told apart
	second := r.putBookmark(placeIn(otherNote))
	if second.Previous == nil || *second.Previous != want || second.Bookmark.RelPath != otherNote {
		t.Fatalf("the move was answered %+v", second)
	}
	r.putBookmark(undoing(second.Previous, second.Bookmark.At))
	if after := r.progress(); after != before {
		t.Errorf("a move undone left %s, want %s", after, before)
	}
	cleared := decoded[mark.Bookmark](t, r.do(http.StatusOK, http.MethodDelete, "/bookmark", nil))
	r.do(http.StatusNoContent, http.MethodGet, "/bookmark", nil)
	r.putBookmark(undoing(&cleared, nil))
	if after := r.progress(); after != before {
		t.Errorf("a deletion undone left %s, want %s", after, before)
	}
}

// A page undoes only its own move: replaces is what it expects to find.
func TestAnUndoOverAnotherPagesBookmarkIsRefused(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	put := func(status int, replaces any) {
		t.Helper()
		before := r.progress()
		body := placeIn(otherNote)
		body["replaces"] = replaces
		r.do(status, http.MethodPut, "/bookmark", body)
		if r.progress() != before {
			t.Errorf("replaces %v was refused and changed the file", replaces)
		}
	}
	put(http.StatusConflict, "2001-01-01T00:00:00Z")
	r.putBookmark(placeIn(aNote))
	put(http.StatusConflict, "2001-01-01T00:00:00Z")
	put(http.StatusConflict, nil)
	put(http.StatusBadRequest, "yesterday")
}

func TestABookmarkPutBackKeepsItsTimeInUTC(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	body := placeIn(aNote)
	body["at"] = "2026-09-17T19:00:00.123456+09:00"
	r.putBookmark(body)
	if held := r.progress(); !strings.Contains(held, `"at": "2026-09-17T10:00:00.123Z"`) {
		t.Errorf("the file holds %s", held)
	}
}

// One refusal is given for every place that is not kept, so that it does not say
// which of them the vault holds.
func TestABookmarkThatIsRefusedWritesNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.putBookmark(placeIn(otherNote))
	before := r.progress()
	for _, tt := range []struct {
		field string
		value any
		want  int
	}{
		{"path", "Notes/gone.md", http.StatusUnprocessableEntity},
		{"path", "../escape.md", http.StatusUnprocessableEntity},
		{"at", time.Now().Add(24 * time.Hour), http.StatusUnprocessableEntity},
		{"at", time.Time{}, http.StatusUnprocessableEntity},
		{"identity", "soon", http.StatusUnprocessableEntity},
		{"offset", 1 << 30, http.StatusUnprocessableEntity},
		{"offset", -1, http.StatusUnprocessableEntity},
		{"anchor", "here#elsewhere", http.StatusUnprocessableEntity},
		{"anchor", strings.Repeat("a", 5000), http.StatusRequestEntityTooLarge},
	} {
		body := placeIn(aNote)
		body[tt.field] = tt.value
		response := r.do(tt.want, http.MethodPut, "/bookmark", body)
		if tt.want == http.StatusUnprocessableEntity && strings.TrimSpace(response.Body.String()) != wording.BookmarkRefused.In(wording.En) {
			t.Errorf("%s %v was answered %q", tt.field, tt.value, response.Body)
		}
	}
	if after := r.progress(); after != before {
		t.Errorf("a refusal changed the file from %s to %s", before, after)
	}
}

func TestANoteIsFinishedOnceAndUntilTheReaderSaysNot(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	finished := func(want string) {
		t.Helper()
		response := r.do(http.StatusOK, http.MethodGet, "/finished", nil)
		if got := strings.TrimSpace(response.Body.String()); got != want || response.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET /finished = %s, cached %q, want %s", got, response.Header().Get("Cache-Control"), want)
		}
	}
	r.do(http.StatusNoContent, http.MethodDelete, "/finished/"+aNote, nil)
	if r.progress() != "" {
		t.Error("saying that a note is not finished made a file")
	}
	finished(`[]`)
	r.putBookmark(placeIn(aNote))
	r.do(http.StatusNoContent, http.MethodPut, "/finished/"+otherNote, nil)
	r.do(http.StatusNoContent, http.MethodPut, "/finished/"+aNote, nil)
	finished(`["Notes/other.md","Notes/source.md"]`)
	before := r.progress()
	time.Sleep(2 * time.Millisecond)
	r.do(http.StatusNoContent, http.MethodPut, "/finished/"+aNote, nil)
	r.do(http.StatusNotFound, http.MethodPut, "/finished/Notes/gone.md", nil)
	r.do(http.StatusUnprocessableEntity, http.MethodPut, "/finished/Notes/a%0A.md", nil)
	r.do(http.StatusUnprocessableEntity, http.MethodDelete, "/finished/Notes/a%0A.md", nil)
	if after := r.progress(); after != before {
		t.Errorf("what was so already, or refused, changed the file from %s to %s", before, after)
	}
	r.do(http.StatusOK, http.MethodDelete, "/bookmark", nil)
	finished(`["Notes/other.md","Notes/source.md"]`)
	delete(r.notes, otherNote) // its file is gone, and it can still be said not to be finished
	r.do(http.StatusNoContent, http.MethodDelete, "/finished/"+otherNote, nil)
	finished(`["Notes/source.md"]`)

	reopened, _ := openMarks(t, r.root, r.conf, slog.New(slog.DiscardHandler))
	if held, err := reopened.FinishedNotes(); err != nil || len(held) != 1 || time.Since(held[0].At) > time.Minute {
		t.Errorf("after a restart the finished notes are %v, %v", held, err)
	}
}

// A file yomihon cannot read is one the reader may still mend, so nothing is
// written over it.
func TestAProgressFileThatCannotBeReadIsNeverReplaced(t *testing.T) {
	t.Parallel()
	finished := func(path, at string) string {
		return `{"version":1,"vault":"/v","finished":[{"path":"` + path + `","at":"` + at + `"}]}`
	}
	const at = "2026-09-17T10:00:00Z"
	for name, data := range map[string]string{
		"not JSON":                      "this is not a file yomihon wrote\n",
		"empty":                         "",
		"a later version":               `{"version":99,"vault":"/v"}`,
		"no vault":                      `{"version":1}`,
		"two values":                    `{"version":1,"vault":"/v"} {}`,
		"a field it does not know":      `{"version":1,"vault":"/v","streak":3}`,
		"a bookmark with no place":      `{"version":1,"vault":"/v","bookmark":{}}`,
		"a note finished at no time":    finished("a.md", "0001-01-01T00:00:00Z"),
		"a note out of the vault":       finished("../a.md", at),
		"a note finished twice":         strings.Replace(finished("a.md", at), "[", `[{"path":"a.md","at":"`+at+`"},`, 1),
		"more finished notes than fits": finishedNotes(10001),
		"more bytes than a file has":    `{"version":1,"vault":"/v"}` + strings.Repeat(" ", 4<<20),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			writeFile(t, r.progressPath(), data)
			if _, _, err := r.store.Bookmark(); !errors.Is(err, mark.ErrUnreadable) {
				t.Errorf("Bookmark() = %v, want ErrUnreadable", err)
			}
			r.do(http.StatusNoContent, http.MethodGet, "/bookmark", nil)
			r.do(http.StatusNoContent, http.MethodGet, "/finished", nil)
			r.do(http.StatusInternalServerError, http.MethodPut, "/bookmark", placeIn(aNote))
			r.do(http.StatusInternalServerError, http.MethodDelete, "/bookmark", nil)
			r.do(http.StatusInternalServerError, http.MethodPut, "/finished/"+aNote, nil)
			r.do(http.StatusInternalServerError, http.MethodDelete, "/finished/"+aNote, nil)
			if r.progress() != data {
				t.Error("the file was changed")
			}
		})
	}
}

func finishedNotes(n int) string {
	entries := make([]string, n)
	for i := range entries {
		entries[i] = `{"path":"Notes/n` + strconv.Itoa(i) + `.md","at":"2026-09-17T10:00:00Z"}`
	}
	return `{"version":1,"vault":"/v","finished":[` + strings.Join(entries, ",") + `]}`
}

func TestOneFinishedNoteMoreThanFitsIsRefused(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	writeFile(t, r.progressPath(), finishedNotes(10000))
	r.do(http.StatusUnprocessableEntity, http.MethodPut, "/finished/"+aNote, nil)
	r.do(http.StatusNoContent, http.MethodDelete, "/finished/Notes/n0.md", nil)
	r.do(http.StatusNoContent, http.MethodPut, "/finished/"+aNote, nil)
}

// Two processes on one vault each read, change and write the one file.
func TestTwoStoresOnOneDirectoryLoseNothing(t *testing.T) {
	t.Parallel()
	conf := confdir.At(t.TempDir())
	const each = 25
	var writers sync.WaitGroup
	for w := range 2 {
		writers.Go(func() {
			store, err := mark.Open(conf, "/vaults/notes")
			for i := 0; err == nil && i < each; i++ {
				err = confdir.ErrLocked
				for errors.Is(err, confdir.ErrLocked) { // as a reader who presses again
					err = store.SetFinished(fmt.Sprintf("Notes/w%d-%d.md", w, i), true)
				}
			}
			if err != nil {
				t.Errorf("writer %d: %v", w, err)
			}
		})
	}
	writers.Wait()
	store, err := mark.Open(conf, "/vaults/notes")
	if err != nil {
		t.Fatal(err)
	}
	if held, err := store.FinishedNotes(); err != nil || len(held) != 2*each {
		t.Errorf("%d notes are finished, %v, want %d", len(held), err, 2*each)
	}
}
