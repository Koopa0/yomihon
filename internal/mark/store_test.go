package mark_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// TestTheFilesNameTheirVault holds the half of the directory decision a person
// acts on. The directory is a digest and says nothing, so what tells them which
// vault they are looking at is inside the file.
func TestTheFilesNameTheirVault(t *testing.T) {
	t.Parallel()
	const root = "/vaults/notes"
	store := newStoreFor(t, t.TempDir(), root)
	if err := moveBookmark(store, aPlace()); err != nil {
		t.Fatal(err)
	}
	data := contents(t, progressPath(store))
	var doc struct {
		Version int    `json:"version"`
		Vault   string `json:"vault"`
	}
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Vault != root || doc.Version != 1 {
		t.Errorf("progress.json names vault %q at version %d, want %q at 1", doc.Vault, doc.Version, root)
	}
}

// TestNothingIsCreatedUntilSomethingIsKept holds the footprint: a reader who
// keeps nothing leaves nothing on their machine, and asking is not keeping.
func TestNothingIsCreatedUntilSomethingIsKept(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	store := newStoreFor(t, config, "/vaults/notes")
	if _, found, err := store.Bookmark(); err != nil || found {
		t.Fatalf("Bookmark() = %v, %v", found, err)
	}
	if held, err := store.FinishedNotes(); err != nil || len(held) != 0 {
		t.Fatalf("FinishedNotes() = %v, %v", held, err)
	}
	if _, err := os.Stat(filepath.Join(config, "yomihon")); !os.IsNotExist(err) {
		t.Errorf("asking created %s", filepath.Join(config, "yomihon"))
	}
}

func TestTwoVaultsKeepTwoSetsOfProgress(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	first := newStoreFor(t, config, "/vaults/notes")
	second := newStoreFor(t, config, "/vaults/other")
	if first.Dir() == second.Dir() {
		t.Fatalf("two vaults share one directory at %s", first.Dir())
	}
	if err := moveBookmark(first, aPlace()); err != nil {
		t.Fatal(err)
	}
	if err := first.SetFinished("Notes/a.md", true); err != nil {
		t.Fatal(err)
	}
	if held, found, err := second.Bookmark(); err != nil || found {
		t.Errorf("a bookmark kept for one vault is found for another: %v, %v, %v", held, found, err)
	}
	if held, err := second.FinishedNotes(); err != nil || len(held) != 0 {
		t.Errorf("a note finished in one vault is listed for another: %v, %v", held, err)
	}
}

func TestProgressSurvivesARestartAndDeletingTheFileClearsIt(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	store := newStoreFor(t, config, "/vaults/one")
	kept := aPlace()
	if err := moveBookmark(store, kept); err != nil {
		t.Fatal(err)
	}
	reopened := newStoreFor(t, config, "/vaults/one")
	held, found := bookmarkOf(t, reopened)
	if !found {
		t.Fatal("a reopened store has no bookmark")
	}
	if diff := cmp.Diff(*kept, held); diff != "" {
		t.Fatalf("reopened bookmark (-want +got):\n%s", diff)
	}
	if err := os.Remove(progressPath(store)); err != nil {
		t.Fatal(err)
	}
	if held, found = bookmarkOf(t, reopened); found {
		t.Fatalf("a deleted file still reports %v", held)
	}
}

// TestAskingToTakeAwayWhatIsNotThereLeavesNoDirectory holds the footprint
// against the lock: clearing or unfinishing on a store that holds nothing is not
// keeping, and a directory made to hold the lock would be.
func TestAskingToTakeAwayWhatIsNotThereLeavesNoDirectory(t *testing.T) {
	t.Parallel()
	for name, ask := range map[string]func(*mark.Store) error{
		"clear a bookmark": func(s *mark.Store) error {
			_, cleared, err := s.ClearBookmark()
			if cleared {
				return errors.New("cleared a bookmark in a store that holds none")
			}
			return err
		},
		"say a note is not finished": func(s *mark.Store) error { return s.SetFinished("Notes/a.md", false) },
		"move a bookmark that expects one kept": func(s *mark.Store) error {
			at := time.Now()
			_, _, err := s.MoveBookmark(aPlace(), &mark.Expectation{At: &at})
			if !errors.Is(err, mark.ErrChanged) {
				return errors.Join(errors.New("a move that expects a bookmark in a store that holds none was not refused as ErrChanged"), err)
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			config := t.TempDir()
			if err := ask(newStoreFor(t, config, "/vaults/notes")); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(config, "yomihon")); !os.IsNotExist(err) {
				t.Errorf("asking created %s", filepath.Join(config, "yomihon"))
			}
		})
	}
}

// TestTwoStoresOnOneDirectoryLoseNeitherOnesChanges is the command line and the
// running server: two values over the same file, each with a lock of its own,
// whose changes must not write one another away. A write that answered nil is in
// the file; how long the other store kept the lock is not what this holds.
func TestTwoStoresOnOneDirectoryLoseNeitherOnesChanges(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	const each = 100
	var writers sync.WaitGroup
	for w := range 2 {
		store := newStoreFor(t, config, "/vaults/notes")
		writers.Go(func() {
			for i := range each {
				note := fmt.Sprintf("Notes/w%d-%d.md", w, i)
				if err := pressedAgain(func() error { return store.SetFinished(note, true) }); err != nil {
					t.Errorf("writer %d note %d: %v", w, i, err)
					return
				}
				if err := pressedAgain(func() error { return moveBookmark(store, aPlace()) }); err != nil {
					t.Errorf("writer %d bookmark %d: %v", w, i, err)
					return
				}
			}
		})
	}
	writers.Wait()
	reader := newStoreFor(t, config, "/vaults/notes")
	if held := finishedFor(t, reader); len(held) != 2*each {
		t.Errorf("%d notes are finished, want the %d the two stores answered for", len(held), 2*each)
	}
	if _, found := bookmarkOf(t, reader); !found {
		t.Error("the bookmark is not in the file")
	}
}

// pressedAgain makes a write the way a reader does while another process holds
// the lock: a refusal with ErrLocked is one the reader is shown, and they press
// the control again. Any other answer is the write's own.
func pressedAgain(write func() error) error {
	for {
		if err := write(); !errors.Is(err, confdir.ErrLocked) {
			return err
		}
	}
}

// TestAChangeThatCannotTakeTheLockIsRefusedAndChangesNothing is the other half
// of pressedAgain: another process holds the lock past the wait, and the change
// answers ErrLocked, which the reader is shown, and leaves the file as it was.
func TestAChangeThatCannotTakeTheLockIsRefusedAndChangesNothing(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	store := newStoreFor(t, config, "/vaults/notes")
	if err := store.SetFinished("Notes/one.md", true); err != nil {
		t.Fatal(err)
	}
	before := directoryBytes(t, store.Dir())
	dir, err := confdir.VaultDir(confdir.At(config), "/vaults/notes")
	if err != nil {
		t.Fatal(err)
	}
	held, err := confdir.Acquire(t.Context(), dir, "progress.lock", 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Release() }) //nolint:errcheck // the temporary directory goes with it

	if err := store.SetFinished("Notes/another.md", true); !errors.Is(err, confdir.ErrLocked) {
		t.Fatalf("SetFinished while another process holds the lock past the wait = %v, want ErrLocked", err)
	}
	if diff := cmp.Diff(before, directoryBytes(t, store.Dir())); diff != "" {
		t.Errorf("a refused change changed a file (-before +after):\n%s", diff)
	}
}

// A file longer than anything a write installs is read as damaged, left as it
// is, and never taken in whole.
func TestAFileBeyondItsReadCapIsUnreadableAndKept(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	path := progressPath(store)
	data := `{"version":1,"vault":"/v","finished":[]}` + strings.Repeat(" ", 4<<20)
	writeFile(t, path, data)
	if _, _, err := store.Bookmark(); !errors.Is(err, mark.ErrUnreadable) {
		t.Errorf("reading a file over its cap = %v, want ErrUnreadable", err)
	}
	if contents(t, path) != data {
		t.Error("the file was changed")
	}
}
