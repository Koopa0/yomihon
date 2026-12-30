package mark_test

import (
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
)

const aPrivateNote = "Notes/private.md"

func everything(string) bool { return true }

func notPrivate(rel string) bool { return rel != aPrivateNote }

// aMovedVault is a configuration directory that holds what was kept for a vault
// at its old path: two marks, a bookmark and two finished notes, one mark, the
// bookmark and one finished note of them on the private note. The vault has a
// new path now, and nothing is kept for that.
type aMovedVault struct {
	t            *testing.T
	conf         string
	oldAt, newAt string
	old, now     *mark.Store
	marks        []machinemarks.Mark
}

func movedVault(t *testing.T) *aMovedVault {
	t.Helper()
	// The marks are kept under the path a vault resolves to, which a temporary
	// folder reached through a link or a short name is not.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v := &aMovedVault{t: t, conf: filepath.Join(root, "conf"), oldAt: filepath.Join(root, "before", "notes"), newAt: filepath.Join(root, "after", "notes")}
	v.old, v.now = v.store(v.oldAt), v.store(v.newAt)
	at := time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC)
	v.marks = []machinemarks.Mark{
		{ID: markID(1), Kind: machinemarks.Question, Path: aNote, Anchor: "section-one", Identity: anIdentity, At: at},
		{ID: markID(2), Kind: machinemarks.Thought, Path: aPrivateNote, Body: "a private thought", At: at},
	}
	v.leave(v.oldAt, v.marks...)
	if _, _, err := v.old.MoveBookmark(&mark.Bookmark{RelPath: aPrivateNote, Identity: anIdentity, At: at}, nil); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{aNote, aPrivateNote} {
		if err := v.old.SetFinished(note, true); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

func (v *aMovedVault) store(root string) *mark.Store {
	v.t.Helper()
	if err := os.MkdirAll(root, 0o750); err != nil {
		v.t.Fatal(err)
	}
	store, err := mark.Open(confdir.At(v.conf), root)
	if err != nil {
		v.t.Fatal(err)
	}
	return store
}

func (v *aMovedVault) leave(root string, marks ...machinemarks.Mark) {
	v.t.Helper()
	marktest.Leave(v.t, root, confdir.At(v.conf), marks...)
}

// adopt is what the marks command does when it is asked to adopt.
func (v *aMovedVault) adopt(old string, admit func(string) bool) error {
	v.t.Helper()
	_, kept := openMarks(v.t, v.newAt, v.conf, slog.New(slog.DiscardHandler))
	return errors.Join(kept.Adopt(v.t.Context(), old, admit), kept.Close())
}

// kept is every mark, the bookmark and the finished notes the vault has now.
func (v *aMovedVault) kept() (marks []machinemarks.Mark, bookmark mark.Bookmark, finished []mark.Finished) {
	v.t.Helper()
	_, held := openMarks(v.t, v.newAt, v.conf, slog.New(slog.DiscardHandler))
	marks, err := held.All()
	if err != nil {
		v.t.Fatal(err)
	}
	slices.SortFunc(marks, func(a, b machinemarks.Mark) int { return strings.Compare(a.ID, b.ID) })
	if bookmark, _, err = v.now.Bookmark(); err != nil {
		v.t.Fatal(err)
	}
	if finished, err = v.now.FinishedNotes(); err != nil {
		v.t.Fatal(err)
	}
	return marks, bookmark, finished
}

// files is every file kept for the vault at its new path, in it and outside it.
func (v *aMovedVault) files() map[string]string {
	v.t.Helper()
	held := tree(v.t, v.newAt)
	if _, err := os.Stat(v.now.Dir()); err == nil {
		maps.Copy(held, tree(v.t, v.now.Dir()))
		delete(held, v.now.Dir()) // taking a lock makes the folder, which is no change
	}
	return held
}

// Adopting twice, as a reader who is unsure it worked would, is adopting once,
// and what was kept for the old path is only read.
func TestAdoptBringsAcrossWhatWasKeptForTheOldPath(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	old := tree(t, v.old.Dir())
	spelled := filepath.Dir(v.oldAt) + "/x/../" + filepath.Base(v.oldAt) + "/"
	if err := v.adopt(spelled, everything); err != nil {
		t.Fatal(err)
	}
	marks, bookmark, finished := v.kept()
	if diff := cmp.Diff(v.marks, marks); diff != "" {
		t.Errorf("the marks (-old +now):\n%s", diff)
	}
	if want, _, err := v.old.Bookmark(); err != nil || bookmark != want {
		t.Errorf("the bookmark is %+v, want %+v, %v", bookmark, want, err)
	}
	if want, err := v.old.FinishedNotes(); err != nil || !cmp.Equal(want, finished) {
		t.Errorf("the finished notes are %v, want %v, %v", finished, want, err)
	}
	if held := contents(t, filepath.Join(v.now.Dir(), "progress.json")); !strings.Contains(held, strconv.Quote(v.newAt)) {
		t.Errorf("the file that was written does not name this vault: %s", held)
	}
	once := v.files()
	if err := v.adopt(v.oldAt, everything); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(once, v.files()); diff != "" {
		t.Errorf("adopting again changed something (-once +twice):\n%s", diff)
	}
	if diff := cmp.Diff(old, tree(t, v.old.Dir())); diff != "" {
		t.Errorf("what was kept for the old path changed (-before +after):\n%s", diff)
	}
}

// What the reader did since the vault moved is the newer word.
func TestAdoptKeepsWhatTheVaultAlreadyHas(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	own := machinemarks.Mark{ID: markID(3), Kind: machinemarks.Question, Path: aNote, Anchor: "section-one", Identity: anIdentity, At: v.marks[0].At}
	v.leave(v.newAt, own)
	bookmark := mark.Bookmark{RelPath: aNote, Offset: 7, Identity: anIdentity, At: own.At}
	if _, _, err := v.now.MoveBookmark(&bookmark, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond) // so that it is not finished at the same time here and there
	if err := v.now.SetFinished(aNote, true); err != nil {
		t.Fatal(err)
	}
	_, _, before := v.kept()
	if err := v.adopt(v.oldAt, everything); err != nil {
		t.Fatal(err)
	}
	marks, kept, finished := v.kept()
	if diff := cmp.Diff([]machinemarks.Mark{v.marks[1], own}, marks); diff != "" {
		t.Errorf("the marks, of which one asks what the vault's own does (-want +got):\n%s", diff)
	}
	if kept != bookmark {
		t.Errorf("the bookmark of this vault became %+v", kept)
	}
	if len(finished) != 2 || finished[0] != before[0] || finished[1].RelPath != aPrivateNote {
		t.Errorf("the finished notes are %v, want %v and the private note", finished, before)
	}
}

// What the vault withholds or does not hold stays where it was, wherever the
// folder came from: another folder than the vault that moved, or a copy of it
// that has been marked since the copy was made.
func TestAdoptBringsAcrossOnlyWhatIsAdmitted(t *testing.T) {
	t.Parallel()
	for refused, arrange := range map[string]func(v *aMovedVault){
		aPrivateNote: func(*aMovedVault) {},
		"written since": func(v *aMovedVault) { // the copy has the private thought already
			if err := os.CopyFS(v.newAt, os.DirFS(v.oldAt)); err != nil {
				v.t.Fatal(err)
			}
			v.leave(v.oldAt, machinemarks.Mark{ID: markID(4), Kind: machinemarks.Thought, Path: aPrivateNote, Body: "written since"})
		},
	} {
		t.Run(refused, func(t *testing.T) {
			t.Parallel()
			v := movedVault(t)
			arrange(v)
			if err := v.adopt(v.oldAt, notPrivate); err != nil {
				t.Fatal(err)
			}
			for file, data := range v.files() {
				if strings.Contains(data, refused) {
					t.Errorf("%s holds what was refused: %s", file, data)
				}
			}
			marks, bookmark, finished := v.kept()
			if !slices.ContainsFunc(marks, func(m machinemarks.Mark) bool { return m.ID == markID(1) }) {
				t.Errorf("the marks are %+v, and the one that is admitted is not among them", marks)
			}
			if bookmark != (mark.Bookmark{}) || len(finished) != 1 || finished[0].RelPath != aNote {
				t.Errorf("the bookmark %+v and the finished notes %v came across", bookmark, finished)
			}
		})
	}
}

func TestAdoptWithNothingAdmittedWritesNothing(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	before := v.files()
	if err := v.adopt(v.oldAt, nil); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, v.files()); diff != "" {
		t.Errorf("(-before +after):\n%s", diff)
	}
}

// A vault that moved goes on with the ledger of the earlier path, byte for
// byte, and so with the machine id it had there. A mark on withheld ground is
// no reason not to where the vault's own file has it already.
func TestAdoptCarriesTheLedgerOfAVaultThatMoved(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	if err := errors.Join(os.Remove(v.newAt), os.Rename(v.oldAt, v.newAt)); err != nil {
		t.Fatal(err)
	}
	vault, ledger := tree(t, v.newAt), contents(t, filepath.Join(v.old.Dir(), "ledger.jsonl"))
	for range 2 {
		if err := v.adopt(v.oldAt, notPrivate); err != nil {
			t.Fatal(err)
		}
		if got := contents(t, filepath.Join(v.now.Dir(), "ledger.jsonl")); got != ledger {
			t.Errorf("the ledger is %q, want the earlier one, %q", got, ledger)
		}
	}
	if diff := cmp.Diff(vault, tree(t, v.newAt)); diff != "" {
		t.Errorf("the vault changed (-before +after):\n%s", diff)
	}
}

// A refusal is printed, and says nothing of the path it was given.
func TestAdoptRefusesWhatCannotBeAdoptedAndNamesNoPath(t *testing.T) {
	t.Parallel()
	v := movedVault(t)
	roots := t.TempDir()
	recorded := func(name, vault string) {
		writeFile(t, filepath.Join(v.store(filepath.Join(roots, name)).Dir(), "progress.json"), `{"version":1,"vault":`+strconv.Quote(vault)+`}`)
	}
	recorded("emptied", filepath.Join(roots, "emptied"))
	recorded("copied", filepath.Join(roots, "elsewhere"))
	recorded("damaged", "")
	for path, want := range map[string]error{
		filepath.Join("before", "notes"): mark.ErrInvalid,
		v.newAt:                          mark.ErrOwnPath,
		filepath.Join(roots, "never"):    mark.ErrNothingKept,
		filepath.Join(roots, "emptied"):  mark.ErrNothingKept,
		filepath.Join(roots, "copied"):   mark.ErrOtherVault,
		filepath.Join(roots, "damaged"):  mark.ErrEarlierUnreadable,
	} {
		err := v.adopt(path, everything)
		if !errors.Is(err, want) || strings.Contains(err.Error(), filepath.Base(path)) {
			t.Errorf("Adopt(%q) = %v, want %v, without the path", path, err, want)
		}
	}
}

// Nothing is taken where one part of it cannot be.
func TestAnAdoptionThatIsRefusedBringsNothing(t *testing.T) {
	t.Parallel()
	for want, arrange := range map[error]func(v *aMovedVault){
		mark.ErrUnreadable: func(v *aMovedVault) {
			writeFile(v.t, filepath.Join(v.now.Dir(), "progress.json"), "not a file this wrote")
		},
		mark.ErrInvalid: func(v *aMovedVault) { fillTo(v.t, v.newAt, machinemarks.MaxLive) },
	} {
		t.Run(want.Error(), func(t *testing.T) {
			t.Parallel()
			v := movedVault(t)
			arrange(v)
			before := v.files()
			if err := v.adopt(v.oldAt, everything); !errors.Is(err, want) || errors.Is(err, mark.ErrEarlierUnreadable) {
				t.Errorf("Adopt = %v, want %v", err, want)
			}
			after := v.files()
			delete(after, filepath.Join(v.now.Dir(), "ledger.jsonl")) // holds this computer's id by now, and no mark
			if diff := cmp.Diff(before, after); diff != "" {
				t.Errorf("a refused adoption changed something (-before +after):\n%s", diff)
			}
		})
	}
}
