package mark_test

import (
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/mark/marktest"
	"github.com/koopa0/yomihon/internal/vault"
)

func admitEverything(string) bool { return true }

// aMovedVault is one reader's configuration directory holding what was kept for
// a vault at its old path, and a store for the same vault at the path it has
// now, which has kept nothing yet.
type aMovedVault struct {
	config, oldRoot, newRoot string
	old, now                 *mark.Store
}

func movedVault(t *testing.T) aMovedVault {
	t.Helper()
	// The marks are kept under the path a vault resolves to, which a temporary
	// folder reached through a link or a short name is not.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v := aMovedVault{
		config:  filepath.Join(root, "config"),
		oldRoot: filepath.Join(root, "before", "notes"),
		newRoot: filepath.Join(root, "after", "notes"),
	}
	v.old = newStoreFor(t, v.config, v.oldRoot)
	v.now = newStoreFor(t, v.config, v.newRoot)
	if err := os.MkdirAll(v.newRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	return v
}

// adopt is what the marks command does when it is asked to adopt.
func (v aMovedVault) adopt(t *testing.T, admit func(string) bool) error {
	t.Helper()
	return v.adoptFrom(t, v.oldRoot, admit)
}

func (v aMovedVault) adoptFrom(t *testing.T, old string, admit func(string) bool) error {
	t.Helper()
	kept := v.kept(t)
	return errors.Join(kept.Adopt(t.Context(), old, admit), kept.Close())
}

// kept is the marks of the vault at the path it has now.
func (v aMovedVault) kept(t *testing.T) *mark.VaultMarks {
	t.Helper()
	reader, err := vault.Open(v.newRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() }) //nolint:errcheck // the test is over
	return mark.OpenVaultMarks(v.now, reader, slog.New(slog.DiscardHandler))
}

// inVault is the marks the reader has in the vault at the path it has now, the
// ones not deleted, by id.
func (v aMovedVault) inVault(t *testing.T) []machinemarks.Mark {
	t.Helper()
	kept := v.kept(t)
	defer func() { _ = kept.Close() }() //nolint:errcheck // the test is over
	view, err := kept.View()
	if err != nil {
		t.Fatal(err)
	}
	var held []machinemarks.Mark
	for _, e := range view.Entries(mark.AllMarks) {
		if !e.Deleted() {
			held = append(held, e.Mark())
		}
	}
	slices.SortFunc(held, func(a, b machinemarks.Mark) int { return strings.Compare(a.ID, b.ID) })
	return held
}

// keepEverything leaves one of each thing at the old path: a highlight, a
// question and a thought in the vault there, a bookmark, and two finished notes.
// It answers the marks, by id.
func (v aMovedVault) keepEverything(t *testing.T) []machinemarks.Mark {
	t.Helper()
	highlight, question, thought := *aHighlight(), *aQuestion(), *aHighlight()
	thought.Kind, thought.Body, thought.Quote, thought.Anchor = machinemarks.Thought, "this is why", "second", "section-two"
	highlight.ID, question.ID, thought.ID = markID(1), markID(2), markID(3)
	v.leaveAtOldPath(t, highlight, question, thought)
	if err := moveBookmark(v.old, aPlace()); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{"Notes/source.md", "Courses/go/one.md"} {
		if err := v.old.SetFinished(note, true); err != nil {
			t.Fatal(err)
		}
	}
	return []machinemarks.Mark{highlight, question, thought}
}

// leaveAtOldPath leaves marks in the vault while it is at its old path.
func (v aMovedVault) leaveAtOldPath(t *testing.T, marks ...machinemarks.Mark) {
	t.Helper()
	if err := os.MkdirAll(v.oldRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	marktest.Leave(t, v.oldRoot, confdir.At(v.config), marks...)
}

// directoryBytes is every file of dir by name, for telling that nothing in it
// changed or appeared. The locks are left out: the first change makes each,
// empty, and it stays whether the change writes anything or not.
func directoryBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}
	}
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".lock") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name())) // #nosec G304 -- a file of this test's own temporary directory
		if err != nil {
			t.Fatal(err)
		}
		held[entry.Name()] = string(data)
	}
	return held
}

// finishedFor is every finished note, failing the test when the file cannot be
// read.
func finishedFor(t *testing.T, store *mark.Store) []mark.Finished {
	t.Helper()
	held, err := store.FinishedNotes()
	if err != nil {
		t.Fatalf("FinishedNotes: %v", err)
	}
	return held
}

// finishedAtFor is when note was finished, failing the test when it is not.
func finishedAtFor(t *testing.T, store *mark.Store, note string) time.Time {
	t.Helper()
	at, found := finishedAt(t, store, note)
	if !found {
		t.Fatalf("%q is not finished", note)
	}
	return at
}

func TestAdoptBringsAcrossWhatWasKeptForTheOldPath(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	want := v.keepEverything(t)
	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if diff := cmp.Diff(want, v.inVault(t)); diff != "" {
		t.Errorf("the marks are not the old vault's (-old +now):\n%s", diff)
	}
	if got, found := bookmarkOf(t, v.now); !found || got != *aPlace() {
		t.Errorf("the bookmark = %+v, %v, want the one kept at the old path", got, found)
	}
	if diff := cmp.Diff(finishedFor(t, v.old), finishedFor(t, v.now)); diff != "" {
		t.Errorf("the finished notes (-old +now):\n%s", diff)
	}
}

// Running it twice, as a reader who is unsure it worked would, changes nothing
// the second time.
func TestAdoptTwiceChangesNothingTheSecondTime(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)
	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("the first Adopt: %v", err)
	}
	after, vaultAfter := directoryBytes(t, v.now.Dir()), tree(t, v.newRoot)
	if len(after) == 0 {
		t.Fatal("the first Adopt wrote nothing, so the second proves nothing")
	}
	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("the second Adopt: %v", err)
	}
	if diff := cmp.Diff(after, directoryBytes(t, v.now.Dir())); diff != "" {
		t.Errorf("the second Adopt changed a file (-after the first +after the second):\n%s", diff)
	}
	if diff := cmp.Diff(vaultAfter, tree(t, v.newRoot)); diff != "" {
		t.Errorf("the second Adopt changed the vault (-after the first +after the second):\n%s", diff)
	}
}

// The old directory is only read: what was refused, or the reader takes for the
// wrong folder, is still there to be adopted from.
func TestAdoptLeavesTheOldDirectoryAsItWas(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)
	before := directoryBytes(t, v.old.Dir())
	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if diff := cmp.Diff(before, directoryBytes(t, v.old.Dir())); diff != "" {
		t.Errorf("the old directory changed (-before +after):\n%s", diff)
	}
}

// What this vault has kept since it moved is the reader's newer word, and
// stays; only what it does not have comes across.
func TestAdoptKeepsWhatTheVaultAlreadyHas(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)

	ownHighlight := *aHighlight()
	ownHighlight.ID = markID(10)
	marktest.Leave(t, v.newRoot, confdir.At(v.config), ownHighlight)
	ownBookmark := aPlace()
	ownBookmark.Anchor, ownBookmark.Offset = "a-newer-place", 7
	if err := moveBookmark(v.now, ownBookmark); err != nil {
		t.Fatal(err)
	}
	if err := v.now.SetFinished("Notes/source.md", true); err != nil {
		t.Fatal(err)
	}
	ownFinishedAt := finishedAtFor(t, v.now, "Notes/source.md")

	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	held := v.inVault(t)
	if len(held) != 3 || !slices.ContainsFunc(held, func(m machinemarks.Mark) bool { return m.ID == ownHighlight.ID }) {
		t.Errorf("the marks are %+v, want 3: the highlight this vault has, and the question and thought it has not", held)
	}
	if got, _ := bookmarkOf(t, v.now); got.Anchor != "a-newer-place" {
		t.Errorf("the bookmark this vault kept was replaced by %+v", got)
	}
	if at := finishedAtFor(t, v.now, "Notes/source.md"); !at.Equal(ownFinishedAt) {
		t.Errorf("a note finished here is finished at %v, want the time it was finished here, %v", at, ownFinishedAt)
	}
	if finished := finishedFor(t, v.now); len(finished) != 2 {
		t.Errorf("%d notes are finished, want 2", len(finished))
	}
}

// What a vault does not hold, or does not let be read, stays where it was: a
// mark on it has nowhere to be drawn here, and a list that was never asked about
// it must not carry it.
func TestAdoptBringsAcrossOnlyWhatIsAdmitted(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)
	admit := func(rel string) bool { return rel == "Notes/source.md" }
	if err := v.adopt(t, admit); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	held := v.inVault(t)
	for _, m := range held {
		if m.Path != "Notes/source.md" {
			t.Errorf("a mark on %q came across", m.Path)
		}
	}
	if got := len(held); got != 3 {
		t.Errorf("%d marks came across, want the 3 on the admitted note", got)
	}
	if _, found := bookmarkOf(t, v.now); found {
		t.Error("the bookmark came across although its note is refused")
	}
	finished := finishedFor(t, v.now)
	if len(finished) != 1 || finished[0].RelPath != "Notes/source.md" {
		t.Errorf("finished notes %+v came across, want only Notes/source.md", finished)
	}
}

func TestAdoptWithNoAdmitterBringsNothingAndWritesNothing(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)
	if err := v.adopt(t, nil); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if held := v.inVault(t); len(held) != 0 {
		t.Errorf("%d marks came across", len(held))
	}
	if held := directoryBytes(t, v.now.Dir()); len(held) != 0 {
		t.Errorf("a refused adoption left %d files", len(held))
	}
}

func TestAdoptRefusesWhatCannotBeAdoptedAndNamesNoPath(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)

	roots := t.TempDir()
	elsewhereRoot := filepath.Join(roots, "elsewhere")
	other := newStoreFor(t, v.config, elsewhereRoot)
	if err := moveBookmark(other, aPlace()); err != nil {
		t.Fatal(err)
	}
	// A directory copied by hand to the name another path gives records the path
	// it was made for, and says so.
	copiedRoot := filepath.Join(roots, "copied")
	for name, data := range directoryBytes(t, other.Dir()) {
		writeFile(t, filepath.Join(newStoreFor(t, v.config, copiedRoot).Dir(), name), data)
	}
	// A directory that holds a progress file with nothing in it holds nothing.
	emptiedRoot := filepath.Join(roots, "emptied")
	writeFile(t, progressPath(newStoreFor(t, v.config, emptiedRoot)),
		`{"version":1,"vault":`+strconv.Quote(emptiedRoot)+`}`)

	tests := []struct {
		name string
		path string
		want error
	}{
		{"a relative path", filepath.Join("before", "notes"), mark.ErrInvalid},
		{"this vault's own path", v.newRoot, mark.ErrOwnPath},
		{"a path nothing is kept for", filepath.Join(roots, "never"), mark.ErrNothingKept},
		{"a directory that holds nothing", emptiedRoot, mark.ErrNothingKept},
		{"a directory that records another folder", copiedRoot, mark.ErrOtherVault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := v.adoptFrom(t, tt.path, admitEverything)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Adopt(%q) = %v, want %v", tt.path, err, tt.want)
			}
			if strings.Contains(err.Error(), filepath.Base(tt.path)) {
				t.Errorf("the refusal %q names the path it was given", err)
			}
		})
	}
}

// A path that is another spelling of the old one, with a trailing separator or
// a step that comes back, is the same folder and finds the same directory.
func TestAdoptFindsTheDirectoryOfAnyCleanSpellingOfThePath(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	v.keepEverything(t)
	spelled := v.oldRoot + string(filepath.Separator)
	spelled = filepath.Join(spelled, "..", filepath.Base(v.oldRoot)) + string(filepath.Separator)
	if err := v.adoptFrom(t, spelled, admitEverything); err != nil || len(v.inVault(t)) == 0 {
		t.Fatalf("Adopt(%q) = %v; want the marks kept there", spelled, err)
	}
}

// Marks the vault could not hold beside its own are refused whole, and the
// bookmark with them.
func TestAdoptOfMarksThatWouldPassTheBoundTakesNoneIn(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	question := aQuestion()
	question.ID = markID(machinemarks.MaxLive + 1)
	v.leaveAtOldPath(t, *question)
	if err := moveBookmark(v.old, aPlace()); err != nil {
		t.Fatal(err)
	}
	leaveAsAnotherMachine(t, v.newRoot, manyThoughts("Notes/source.md", machinemarks.MaxLive)...)
	if err := v.adopt(t, admitEverything); !errors.Is(err, mark.ErrInvalid) {
		t.Fatalf("Adopt = %v, want ErrInvalid", err)
	}
	if held := v.inVault(t); len(held) != machinemarks.MaxLive {
		t.Errorf("%d marks are kept, want the %d that were there", len(held), machinemarks.MaxLive)
	}
	if _, found := bookmarkOf(t, v.now); found {
		t.Error("the bookmark came across from an adoption that was refused")
	}
}

// A file that cannot be read is reported and left, on either side: a damaged
// file is the reader's to recover, and nothing is built over it.
func TestAdoptWithAnUnreadableFileReportsItAndWritesNothing(t *testing.T) {
	t.Parallel()
	t.Run("in the old directory", func(t *testing.T) {
		t.Parallel()
		v := movedVault(t)
		v.keepEverything(t)
		writeFile(t, progressPath(v.old), `{"version":9,"vault":"x"}`)
		if err := v.adopt(t, admitEverything); !errors.Is(err, mark.ErrEarlierUnreadable) {
			t.Fatalf("Adopt = %v, want ErrEarlierUnreadable", err)
		}
		if held := directoryBytes(t, v.now.Dir()); len(held) != 0 {
			t.Errorf("%d files were written beside an unreadable one", len(held))
		}
	})
	t.Run("in this vault's directory", func(t *testing.T) {
		t.Parallel()
		v := movedVault(t)
		v.keepEverything(t)
		writeFile(t, progressPath(v.now), `not a file this wrote`)
		before := directoryBytes(t, v.now.Dir())
		if err := v.adopt(t, admitEverything); !errors.Is(err, mark.ErrUnreadable) || errors.Is(err, mark.ErrEarlierUnreadable) {
			t.Fatalf("Adopt = %v, want an ErrUnreadable that is not about the earlier path", err)
		}
		if diff := cmp.Diff(before, directoryBytes(t, v.now.Dir())); diff != "" {
			t.Errorf("an unreadable file was built over (-before +after):\n%s", diff)
		}
	})
}

// The files it writes are the vault's own: they name this vault and carry the
// time the reader made each thing, not the time it was brought across.
func TestAdoptWritesFilesThatNameThisVaultAndKeepTheirTimes(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	before := v.keepEverything(t)
	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	data, err := os.ReadFile(progressPath(v.now))
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		Vault string `json:"vault"`
	}
	if err = json.Unmarshal(data, &head); err != nil || head.Vault != v.newRoot {
		t.Errorf("progress.json records the vault %q (%v), want %q", head.Vault, err, v.newRoot)
	}
	for _, m := range v.inVault(t) {
		if !slices.ContainsFunc(before, func(o machinemarks.Mark) bool { return o.ID == m.ID && o.At.Equal(m.At) }) {
			t.Errorf("the mark %s came across made at %v, not when it was made", m.ID, m.At)
		}
	}
	got, want := finishedFor(t, v.now), finishedFor(t, v.old)
	if len(got) != len(want) || len(got) == 0 {
		t.Fatalf("%d finished notes came across, want %d", len(got), len(want))
	}
	for i := range got {
		if !got[i].At.Equal(want[i].At) {
			t.Errorf("the finished note %q is finished at %v, want when it was finished before, %v", got[i].RelPath, got[i].At, want[i].At)
		}
	}
}

// ledgerOf is the file of the ledger of the vault at root in config.
func ledgerOf(t *testing.T, config, root string) string {
	t.Helper()
	dir, err := confdir.VaultDir(confdir.At(config), root)
	if err != nil {
		t.Fatal(err)
	}
	return dir.Join("ledger.jsonl")
}

// aVaultWithMarks is a vault at its old path with a machine file of its own: a
// question on Notes/source.md, and a thought on Notes/private.md.
func aVaultWithMarks(t *testing.T) aMovedVault {
	t.Helper()
	v := movedVault(t)
	thought := aHighlight()
	thought.Kind, thought.Body, thought.Path = machinemarks.Thought, "a private thought", "Notes/private.md"
	v.leaveAtOldPath(t, *aQuestion(), *thought)
	return v
}

// moveVault puts the old vault's folder where the new one is.
func (v aMovedVault) moveVault(t *testing.T) {
	t.Helper()
	if err := os.Remove(v.newRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(v.oldRoot, v.newRoot); err != nil {
		t.Fatal(err)
	}
}

func notPrivate(rel string) bool { return rel != "Notes/private.md" }

// A vault that moved goes on with the ledger of what this machine wrote at the
// earlier path, byte for byte, so this machine keeps the machine id it had
// there; a mark on withheld ground that is in the vault's file already is no
// reason not to. Adopting again changes nothing, and the earlier ledger is left
// as it was.
func TestAdoptCarriesTheLedgerOfAVaultThatMoved(t *testing.T) {
	t.Parallel()
	v := aVaultWithMarks(t)
	earlier, now := ledgerOf(t, v.config, v.oldRoot), ledgerOf(t, v.config, v.newRoot)
	before := contents(t, earlier)
	v.moveVault(t)
	files := tree(t, v.newRoot)
	for i := range 2 {
		if err := v.adopt(t, notPrivate); err != nil {
			t.Fatalf("Adopt %d of an earlier path with only a ledger: %v", i+1, err)
		}
		if got := contents(t, now); got != before {
			t.Fatalf("after Adopt %d this vault's ledger is %q, want the earlier one byte for byte", i+1, got)
		}
	}
	if diff := cmp.Diff(files, tree(t, v.newRoot)); diff != "" {
		t.Errorf("Adopt changed the file of marks the vault moved with (-before +after):\n%s", diff)
	}
	if got := contents(t, earlier); got != before {
		t.Error("Adopt changed the earlier ledger")
	}
}

// A folder that is not the vault the ledger was kept for takes none of the
// ledger, and of its marks only those that are admitted.
func TestAdoptTakesOnlyAdmittedMarksOutOfALedgerThatIsNotThisVaults(t *testing.T) {
	t.Parallel()
	v := aVaultWithMarks(t)
	if err := v.adopt(t, notPrivate); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if held := v.inVault(t); len(held) != 1 || held[0].Path != "Notes/source.md" {
		t.Errorf("the marks that came across are %+v, want the one that is admitted", held)
	}
	files := directoryBytes(t, v.now.Dir())
	maps.Copy(files, tree(t, v.newRoot))
	for name, data := range files {
		if strings.Contains(data, "private") {
			t.Errorf("%s holds what was refused: %s", name, data)
		}
	}
}

// A copy of a vault is not the vault: what was marked in the vault since, where
// the copy does not admit it, does not reach the copy's file of marks through
// the ledger the two were copied from.
func TestAdoptIntoACopyLeavesWhatWasMarkedInTheVaultSince(t *testing.T) {
	t.Parallel()
	v := aVaultWithMarks(t)
	if err := os.CopyFS(v.newRoot, os.DirFS(v.oldRoot)); err != nil {
		t.Fatal(err)
	}
	since := aHighlight()
	since.ID, since.Kind, since.Path, since.Body = markID(20), machinemarks.Thought, "Notes/private.md", "written since"
	marktest.Leave(t, v.oldRoot, confdir.At(v.config), *since)
	if err := v.adopt(t, notPrivate); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	for name, data := range tree(t, v.newRoot) {
		if strings.Contains(data, "written since") {
			t.Errorf("%s holds a mark that was refused", name)
		}
	}
}

// A vault that has written a ledger of its own since it moved keeps it, and has
// the marks of the earlier one beside its own.
func TestAdoptKeepsTheLedgerThisVaultHas(t *testing.T) {
	t.Parallel()
	v := aVaultWithMarks(t)
	own := aQuestion()
	own.ID, own.Anchor = markID(10), "section-two"
	marktest.Leave(t, v.newRoot, confdir.At(v.config), *own)
	now := ledgerOf(t, v.config, v.newRoot)
	mine := contents(t, now)
	if err := v.adopt(t, admitEverything); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if got := contents(t, now); !strings.HasPrefix(got, mine) {
		t.Errorf("Adopt changed the ledger this vault has to %q, want what it adds after %q", got, mine)
	}
	if held := v.inVault(t); len(held) != 3 {
		t.Errorf("%d marks are kept, want this vault's own and the two of the earlier path", len(held))
	}
}
