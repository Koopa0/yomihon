package mark_test

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
)

// A place the files cannot hold is refused and nothing is written: one case for
// each rule a bookmark holds beside a mark's (machinemarks.TestValidate holds
// the path and the anchor), and one for the path, for the wiring.
func TestARefusedPlaceIsNotStored(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		spoil func(*mark.Bookmark)
	}{
		{"a path that climbs out", func(c *mark.Bookmark) { c.RelPath = "../outside.md" }},
		{"an anchor that could cut the address", func(c *mark.Bookmark) { c.Anchor = "here#elsewhere" }},
		{"an offset past any document", func(c *mark.Bookmark) { c.Offset = 1 << 30 }},
		{"an identity that is not one", func(c *mark.Bookmark) { c.Identity = "not-a-digest" }},
		{"no time", func(c *mark.Bookmark) { c.At = time.Time{} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			refused := aPlace()
			tt.spoil(refused)
			if err := moveBookmark(store, refused); !errors.Is(err, mark.ErrInvalid) {
				t.Fatalf("MoveBookmark(%s) = %v, want ErrInvalid", tt.name, err)
			}
			if _, statErr := os.Stat(progressPath(store)); !os.IsNotExist(statErr) {
				t.Errorf("a refused place created %s", progressPath(store))
			}
		})
	}
}

// A progress file this version does not recognise is the reader's only record
// of where they were. It is reported and kept as it is, and what the reader
// keeps next is refused until they have looked at it: nothing here can say what
// it meant, and replacing it would be the one way to lose it.
func TestAProgressFileThatCannotBeReadIsReportedAndNeverReplaced(t *testing.T) {
	t.Parallel()
	finished := `{"path":"a.md","at":"2026-09-17T10:00:00Z"}`
	for _, tt := range []struct{ name, body string }{
		{"not JSON at all", "this is not a file yomihon wrote\n"},
		{"an empty file", ""},
		{"a version from another day", `{"version":99,"vault":"/v","finished":[` + finished + `]}`},
		{"no version", `{"vault":"/v","finished":[` + finished + `]}`},
		{"no vault", `{"version":1,"finished":[` + finished + `]}`},
		{"two values", `{"version":1,"vault":"/v"} {}`},
		{"a bookmark with no place in it", `{"version":1,"vault":"/v","bookmark":{}}`},
		{"a field it does not know", `{"version":1,"vault":"/v","streak":3}`},
		{"a note finished twice", `{"version":1,"vault":"/v","finished":[` + finished + `,` + finished + `]}`},
		{"a finished note with no time", `{"version":1,"vault":"/v","finished":[{"path":"a.md","at":"0001-01-01T00:00:00Z"}]}`},
		{"a finished path the shape refuses", `{"version":1,"vault":"/v","finished":[{"path":"../outside.md","at":"2026-09-17T10:00:00Z"}]}`},
		{"a finished note with a field it does not know", `{"version":1,"vault":"/v","finished":[{"path":"a.md","at":"2026-09-17T10:00:00Z","stars":5}]}`},
		{"a place the shape refuses", `{"version":1,"vault":"/v","bookmark":{"path":"../outside.md","offset":0,"identity":"` + anIdentity + `","at":"2026-09-17T10:00:00Z"}}`},
		{"a path carrying a control character", `{"version":1,"vault":"/v","bookmark":{"path":"Notes/a\u0000b\nc.md","offset":1,"identity":"` + anIdentity + `","at":"2026-09-17T10:00:00Z"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			writeFile(t, progressPath(store), tt.body)
			if _, _, err := store.Bookmark(); !errors.Is(err, mark.ErrUnreadable) {
				t.Errorf("Bookmark over %s = %v, want ErrUnreadable", tt.name, err)
			}
			if err := moveBookmark(store, aPlace()); !errors.Is(err, mark.ErrUnreadable) || errors.Is(err, mark.ErrInvalid) {
				t.Errorf("MoveBookmark over %s = %v, want ErrUnreadable and not ErrInvalid", tt.name, err)
			}
			if data, err := os.ReadFile(progressPath(store)); err != nil || string(data) != tt.body {
				t.Errorf("the file changed to %q: %v", data, err)
			}
		})
	}
}

func TestAFinishedNoteComesBackWithWhenItWasFinished(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	store := newStoreFor(t, config, "/vaults/notes")
	before := time.Now().Add(-time.Second)
	if err := store.SetFinished("Notes/a.md", true); err != nil {
		t.Fatal(err)
	}
	at, finished := finishedAt(t, store, "Notes/a.md")
	if !finished || at.Before(before) || at.After(time.Now().Add(time.Second)) {
		t.Errorf("finished = %v at %v; want finished a moment ago", finished, at)
	}
	if _, finished = finishedAt(t, store, "Notes/b.md"); finished {
		t.Error("a note nobody finished is finished")
	}
	reopened := newStoreFor(t, config, "/vaults/notes")
	if _, finished = finishedAt(t, reopened, "Notes/a.md"); !finished {
		t.Error("after a restart the note is not finished")
	}
}

// Saying what is already so changes nothing, so the first time stays the time
// and a store nobody finished anything in is not given a file.
func TestFinishedIsSaidOnceAndUndoneByNotFinished(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	if err := store.SetFinished("Notes/a.md", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(progressPath(store)); !os.IsNotExist(err) {
		t.Errorf("saying a note is not finished created %s", progressPath(store))
	}
	if err := store.SetFinished("Notes/a.md", true); err != nil {
		t.Fatal(err)
	}
	first, _ := finishedAt(t, store, "Notes/a.md")
	time.Sleep(5 * time.Millisecond)
	if err := store.SetFinished("Notes/a.md", true); err != nil {
		t.Fatal(err)
	}
	if again, _ := finishedAt(t, store, "Notes/a.md"); !again.Equal(first) {
		t.Errorf("finishing a finished note moved its time from %v to %v", first, again)
	}
	if err := store.SetFinished("Notes/a.md", false); err != nil {
		t.Fatal(err)
	}
	if _, finished := finishedAt(t, store, "Notes/a.md"); finished {
		t.Error("a note said not to be finished is still finished")
	}
}

func TestFinishedNotesAreListedInTheOrderTheyWereFinished(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	for _, note := range []string{"Notes/c.md", "Notes/a.md", "Notes/b.md"} {
		if err := store.SetFinished(note, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetFinished("Notes/a.md", false); err != nil {
		t.Fatal(err)
	}
	held, err := store.FinishedNotes()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range held {
		got = append(got, f.RelPath)
	}
	if diff := cmp.Diff([]string{"Notes/c.md", "Notes/b.md"}, got); diff != "" {
		t.Errorf("finished notes (-want +got):\n%s", diff)
	}
}

func TestAnInvalidNoteCannotBeFinished(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	if err := store.SetFinished("../outside.md", true); !errors.Is(err, mark.ErrInvalid) {
		t.Errorf("SetFinished of a path that climbs out = %v, want ErrInvalid", err)
	}
	if _, err := os.Stat(progressPath(store)); !os.IsNotExist(err) {
		t.Errorf("a refused note created %s", progressPath(store))
	}
}

// What is finished and where the reader left off are separate things in one
// file, and neither replaces the other.
func TestFinishedAndTheBookmarkShareAFileAndKeepEachOther(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	if err := moveBookmark(store, aPlace()); err != nil {
		t.Fatal(err)
	}
	if err := store.SetFinished("Notes/a.md", true); err != nil {
		t.Fatal(err)
	}
	other := aPlace()
	other.RelPath = "Notes/z.md"
	if err := moveBookmark(store, other); err != nil {
		t.Fatal(err)
	}
	if got, found, err := store.Bookmark(); err != nil || !found || got.RelPath != "Notes/z.md" {
		t.Errorf("the bookmark = %v, %v, %v", got, found, err)
	}
	if _, finished := finishedAt(t, store, "Notes/a.md"); !finished {
		t.Error("setting a bookmark undid a finished note")
	}
	if _, _, err := store.ClearBookmark(); err != nil {
		t.Fatal(err)
	}
	if _, finished := finishedAt(t, store, "Notes/a.md"); !finished {
		t.Error("clearing a bookmark undid a finished note")
	}
}

func TestMoreFinishedNotesThanTheBoundAreRefusedWhenAddedAndKeptWhenStored(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	var entries []string
	for i := range 10000 {
		entries = append(entries, `{"path":"Notes/n`+strconv.Itoa(i)+`.md","at":"2026-09-17T10:00:00Z"}`)
	}
	writeFile(t, progressPath(store), `{"version":1,"vault":"/v","finished":[`+strings.Join(entries, ",")+`]}`)
	if err := store.SetFinished("Notes/one-more.md", true); !errors.Is(err, mark.ErrInvalid) {
		t.Errorf("finishing one more = %v, want ErrInvalid", err)
	}
	if err := store.SetFinished("Notes/n0.md", false); err != nil {
		t.Errorf("clearing one at the bound = %v, want nil", err)
	}
	if err := store.SetFinished("Notes/one-more.md", true); err != nil {
		t.Errorf("finishing one after clearing one = %v, want nil", err)
	}
	writeFile(t, progressPath(store), `{"version":1,"vault":"/v","finished":[`+strings.Join(append(entries, `{"path":"Notes/over.md","at":"2026-09-17T10:00:00Z"}`), ",")+`]}`)
	if _, err := store.FinishedNotes(); !errors.Is(err, mark.ErrUnreadable) {
		t.Errorf("a file beyond the bound = %v, want ErrUnreadable", err)
	}
}

func TestClearingABookmarkAnswersItAndWritesNothingWhereThereIsNone(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	if _, removed, err := store.ClearBookmark(); err != nil || removed {
		t.Fatalf("ClearBookmark on an empty store = %v, %v", removed, err)
	}
	if _, err := os.Stat(progressPath(store)); !os.IsNotExist(err) {
		t.Errorf("clearing nothing created %s", progressPath(store))
	}
	if err := moveBookmark(store, aPlace()); err != nil {
		t.Fatal(err)
	}
	before := contents(t, progressPath(store))
	removed, had, err := store.ClearBookmark()
	if err != nil || !had || removed != *aPlace() {
		t.Fatalf("ClearBookmark = %v, %v, %v, want the bookmark that was kept", removed, had, err)
	}
	if _, found := bookmarkOf(t, store); found {
		t.Error("a cleared bookmark is still kept")
	}
	if _, had, err = store.ClearBookmark(); err != nil || had {
		t.Errorf("clearing a bookmark twice = %v, %v", had, err)
	}
	if err = moveBookmark(store, &removed); err != nil {
		t.Fatal(err)
	}
	if after := contents(t, progressPath(store)); after != before {
		t.Errorf("clearing a bookmark and setting it back changed the file:\nbefore %s\nafter  %s", before, after)
	}
}

// A page that moves the bookmark says where it was and offers to put it back,
// so the store has to hand back what it replaced exactly, and setting that
// back has to give the file it had.
func TestMovingABookmarkAnswersTheOneItReplacedAndSettingItBackRestoresTheFile(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	first := aPlace()
	if previous, had, err := store.MoveBookmark(first, nil); err != nil || had || previous != (mark.Bookmark{}) {
		t.Fatalf("the first MoveBookmark = %v, %v, %v; want nothing replaced", previous, had, err)
	}
	before := contents(t, progressPath(store))

	later := aPlace()
	later.RelPath, later.Anchor, later.Offset = "Notes/z.md", "", 7
	later.At = first.At.Add(time.Hour)
	previous, had, err := store.MoveBookmark(later, nil)
	if err != nil || !had || previous != *first {
		t.Fatalf("MoveBookmark = %v, %v, %v; want the first bookmark back", previous, had, err)
	}
	if got, found, err := store.Bookmark(); err != nil || !found || got != *later {
		t.Errorf("the bookmark after moving = %v, %v, %v; want the later one", got, found, err)
	}
	if _, _, err := store.MoveBookmark(&previous, nil); err != nil {
		t.Fatal(err)
	}
	if after := contents(t, progressPath(store)); after != before {
		t.Errorf("setting the old bookmark back changed the file:\nbefore %s\nafter  %s", before, after)
	}
}

// An undo that says what it expects to replace is refused where something else
// is kept, and changes nothing, so another page's move is not lost.
func TestAMoveThatExpectsAnotherBookmarkIsRefusedAndChangesNothing(t *testing.T) {
	t.Parallel()
	first := aPlace()
	later := aPlace()
	later.RelPath, later.At = "Notes/z.md", first.At.Add(time.Hour)

	for name, tt := range map[string]struct {
		kept    bool
		expect  *mark.Expectation
		changed bool
	}{
		"the bookmark kept":              {true, &mark.Expectation{At: &first.At}, false},
		"no condition":                   {true, nil, false},
		"another bookmark":               {true, &mark.Expectation{At: &later.At}, true},
		"none, where one is kept":        {true, &mark.Expectation{}, true},
		"none, where none is kept":       {false, &mark.Expectation{}, false},
		"a bookmark, where none is kept": {false, &mark.Expectation{At: &first.At}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			var held string
			if tt.kept {
				if err := moveBookmark(store, first); err != nil {
					t.Fatal(err)
				}
				held = contents(t, progressPath(store))
			}

			_, _, err := store.MoveBookmark(later, tt.expect)
			if errors.Is(err, mark.ErrChanged) != tt.changed || (err != nil) != tt.changed {
				t.Fatalf("MoveBookmark = %v, want refused = %v", err, tt.changed)
			}
			kept, found, readErr := store.Bookmark()
			if readErr != nil {
				t.Fatal(readErr)
			}
			switch {
			case !tt.changed:
				if !found || kept.RelPath != later.RelPath || !kept.At.Equal(later.At) {
					t.Errorf("the bookmark kept = %+v, %v after a move taken, want %+v", kept, found, *later)
				}
			case tt.kept:
				if got := contents(t, progressPath(store)); got != held {
					t.Errorf("a refused move changed the file:\nbefore %s\nafter  %s", held, got)
				}
			case found:
				t.Errorf("a refused move kept the bookmark %+v", kept)
			}
		})
	}
}
