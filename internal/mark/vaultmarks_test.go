package mark_test

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
)

func TestReadingCreatesNothing(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	marks := c.marks()
	marks.Mend()
	if err := marks.Writable(); err != nil {
		t.Errorf("Writable = %v in a vault of no marks", err)
	}
	c.wantShown()
	c.wantAside()
	if made := tree(t, c.root); len(made) > 0 {
		t.Errorf("reading made %v in the vault", made)
	}
	if made := tree(t, c.config); len(made) > 0 {
		t.Errorf("reading made %v in the configuration directory", made)
	}
}

// The vault gains this computer's one file and nothing else, and the ledger holds
// the same lines.
func TestAMarkIsKeptInTheVaultAndInTheLedger(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.add(thought(1, "first"))
	c.add(thought(2, "second"))
	c.says("first, again")
	c.wantShown("first, again", "second")

	file, err := filepath.Rel(c.root, c.file())
	if err != nil {
		t.Fatal(err)
	}
	inVault, want := tree(t, c.root), []string{"reader-notes/", "reader-notes/.yomihon/", "reader-notes/.yomihon/marks/", filepath.ToSlash(file)}
	if got := slices.Sorted(maps.Keys(inVault)); !slices.Equal(got, want) {
		t.Errorf("the vault holds %q, want %q", got, want)
	}
	if ledger := contents(t, filepath.Join(c.dir(), "ledger.jsonl")); ledger != inVault[filepath.ToSlash(file)] || strings.Count(ledger, "\n") != 2 {
		t.Errorf("the ledger holds\n%s\nand the vault\n%s\nwant the same two lines", ledger, inVault[filepath.ToSlash(file)])
	}
	c.wantAside()
}

// A yomihon that stopped between its two writes, a checkout that put an earlier
// file in the place of uncommitted lines, and a folder that was removed whole all
// leave the ledger ahead of the vault: nothing is lost, and a page that reads the
// marks puts the lines back as they were.
func TestLinesTheVaultLacksAreShownAndPutBack(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(c *computer, committed string){
		"stopped before the vault was written": func(c *computer, committed string) { writeFile(c.t, c.file(), committed) },
		"the file was removed": func(c *computer, _ string) {
			if err := os.RemoveAll(filepath.Join(c.root, "reader-notes")); err != nil {
				c.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newComputer(t)
			c.add(thought(1, "committed"))
			c.add(thought(2, "deleted since"))
			committed := contents(t, c.file())
			c.says("changed since")
			c.change(2, func(m *machinemarks.Mark) { m.Deleted = true })
			c.add(thought(3, "added since"))
			whole := contents(t, c.file())

			spoil(c, committed)
			c.wantShown("changed since", "added since")
			marks := c.marks()
			marks.Mend()
			if got := contents(t, c.file()); got != whole {
				t.Errorf("after a mend the file holds\n%s\nwant\n%s", got, whole)
			}
			if !strings.Contains(c.log.String(), "put back") {
				t.Errorf("the log does not say that lines were put back: %s", c.log)
			}
			// It looks again only some seconds later, however often pages are read.
			spoil(c, committed)
			spoiled := contents(t, c.file())
			marks.Mend()
			if contents(t, c.file()) != spoiled {
				t.Error("a second mend came at once")
			}
		})
	}
}

// The id is made again by the first write after its file is gone, a mend among
// them, and every line goes with it.
func TestAMachineWithoutItsIDIsGivenAnother(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.add(thought(1, "first"))
	committed, was := contents(t, c.file()), c.file()
	c.add(thought(2, "second"))
	writeFile(t, was, committed)
	if err := os.Remove(filepath.Join(c.dir(), "machine-id")); err != nil {
		t.Fatal(err)
	}
	c.marks().Mend()
	if got := contents(t, c.file()); c.file() == was || strings.Count(got, "\n") != 2 {
		t.Errorf("after a mend the file %s holds\n%s\nwant both lines under a new id", c.file(), got)
	}
	c.wantShown("first", "second")
}

// A vault that cannot be written to costs the reader nothing: the change is kept
// and is put in the vault when it can be.
func TestAChangeTheVaultRefusesIsKept(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("here a folder's permission bits do not refuse a write")
	}
	c := newComputer(t)
	c.add(thought(1, "before"))
	before := contents(t, c.file())
	chmod(t, c.marksFolder(), 0o500)
	if c.marks().Writable() == nil {
		t.Error("Writable says a folder that is read only can be written to")
	}
	c.says("after")
	c.wantShown("after")
	if contents(t, c.file()) != before {
		t.Fatal("the test did not reach the case: the vault took the change")
	}
	marks := c.marks()
	marks.Mend()
	if !strings.Contains(c.log.String(), "permission denied") {
		t.Errorf("the log is not told why: %s", c.log)
	}
	chmod(t, c.marksFolder(), 0o700)
	c.marks().Mend()
	if !strings.Contains(contents(t, c.file()), "after") {
		t.Error("the change was not put in the vault once it could be")
	}
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // so that the directory can be removed
		if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- a directory needs its execute bit
			t.Error(err)
		}
	})
}

// Two computers changed one mark, each without having read the other: both show
// the newest, and the other value stays in the file of the computer it is from.
func TestTheNewestOfTwoComputersIsShownAndBothAreKept(t *testing.T) {
	t.Parallel()
	a, b := newComputer(t), newComputer(t)
	a.add(thought(1, "first"))
	b.pull(a)
	b.says("said on B")
	a.says("said on A")
	theirs := contents(t, b.file())
	a.pull(b)
	b.pull(a)
	for _, c := range []*computer{a, b} {
		c.wantShown("said on A")
		if values := c.values(1); len(values) != 2 || values[1].Body != "said on B" {
			t.Errorf("the values are %+v, want the one said on B under the other", values)
		}
	}
	a.says("said on A, after reading B")
	if got := contents(t, filepath.Join(a.marksFolder(), filepath.Base(b.file()))); got != theirs {
		t.Error("a computer wrote in the file of another")
	}
	a.wantAside()
}

// The other computer's clock is a year ahead: what is said here after reading it
// counts all the same, here and there.
func TestAChangeCountsOverWhatItWasMadeOnWhateverTheClocksSay(t *testing.T) {
	t.Parallel()
	a, b := newComputer(t), newComputer(t)
	b.add(thought(1, "placeholder"))
	ahead := time.Now().AddDate(1, 0, 0)
	m := thought(1, "from next year")
	line, err := machinemarks.NewLine(&m, ahead, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, b.file(), string(line.Raw)+"\n")
	a.pull(b)
	a.says("after reading it")
	a.wantShown("after reading it")
	b.pull(a)
	b.wantShown("after reading it")
}

// A value of this computer's own that another computer's hid is replaced by a
// change made on the other: it is set aside first, and once.
func TestAHiddenValueIsSetAsideBeforeItIsReplaced(t *testing.T) {
	t.Parallel()
	a, b := newComputer(t), newComputer(t)
	a.add(thought(1, "first"))
	b.pull(a)
	a.says("said on A")
	b.says("said on B")
	a.pull(b)
	a.says("after reading B")
	a.wantAside("said on A")
	a.says("and again")
	a.wantAside("said on A")
}

// The configuration directory was copied to a second computer, so both write one
// file, and git brings each the other's: every mark of both is shown, and of a
// mark both changed the older value is set aside.
func TestOneFileWrittenByTwoComputersKeepsWhatBothSaid(t *testing.T) {
	t.Parallel()
	a := newComputer(t)
	a.add(thought(1, "first"))
	b := &computer{t: t, root: a.root, config: t.TempDir(), log: &logged{}}
	if err := os.CopyFS(b.config, os.DirFS(a.config)); err != nil {
		t.Fatal(err)
	}
	b.says("said on B")
	b.add(thought(2, "new on B"))
	theirs := contents(t, a.file())
	// A's own file, as it was on A, with what B left as the other side of a conflict.
	writeFile(t, a.file(), contents(t, filepath.Join(a.dir(), "ledger.jsonl")))
	a.says("said on A")
	writeFile(t, a.file(), "<<<<<<< HEAD\n"+contents(t, a.file())+"=======\n"+theirs+">>>>>>> theirs\n")

	a.wantShown("said on A", "new on B")
	a.add(thought(3, "new on A"))
	a.wantShown("said on A", "new on B", "new on A")
	a.wantAside("said on B")
	if got := contents(t, a.file()); strings.Contains(got, "<<<<") || strings.Count(got, "\n") != 3 {
		t.Errorf("the file was not made whole:\n%s", got)
	}
}

// An older copy of a file, this computer's or another's, does not bring a deleted
// mark back, and undo brings it back with its words.
func TestADeletionStaysThroughAnOldCopyAndIsUndoneWithItsWords(t *testing.T) {
	t.Parallel()
	a, b := newComputer(t), newComputer(t)
	a.add(thought(1, "words worth keeping"))
	b.pull(a)
	old := contents(t, a.file())
	b.change(1, func(m *machinemarks.Mark) { m.Deleted = true })
	a.pull(b)
	a.wantShown()
	a.change(1, func(m *machinemarks.Mark) { m.Resolved = day }) // so that A has a line of its own that is deleted
	writeFile(t, a.file(), old)
	writeFile(t, filepath.Join(b.marksFolder(), filepath.Base(a.file())), old)
	a.wantShown()
	b.wantShown()
	a.marks().Mend()
	a.wantShown()
	a.change(1, func(m *machinemarks.Mark) { m.Deleted = false })
	a.wantShown("words worth keeping")
}

// What the page says its change was made on decides it.
func TestAChangeIsTakenOnlyOnWhatThePageShowed(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	line := c.add(thought(1, "first"))
	first := line.Seen()
	send := func(seen, sitting string, seq uint64, body string) (machinemarks.Line, error) {
		var edit *machinemarks.Edit
		if sitting != "" {
			edit = &machinemarks.Edit{ID: sitting, Seq: seq}
		}
		return c.marks().Change(markID(1), mark.Base{Seen: seen, Edit: edit}, func(m machinemarks.Mark) (machinemarks.Mark, error) {
			m.Body = body
			return m, nil
		})
	}
	// The page closes while its second send is on its way: the third, which was
	// also made on the first value, comes behind it, and then before it.
	if _, err := send(first, "sitting", 2, "half a wo"); err != nil {
		t.Fatal(err)
	}
	last, err := send(first, "sitting", 3, "half a word")
	if err != nil {
		t.Errorf("the last send of an edit was refused: %v", err)
	}
	if _, err = send(first, "sitting", 1, "ha"); !errors.Is(err, mark.ErrSuperseded) {
		t.Errorf("a send that came late: %v, want ErrSuperseded", err)
	}
	c.wantShown("half a word")

	if _, err = send("", "", 0, "x"); !errors.Is(err, mark.ErrNoBase) {
		t.Errorf("a change that names no value: %v, want ErrNoBase", err)
	}
	_, err = send(first, "", 0, "another page's")
	if stale, ok := errors.AsType[*mark.StaleError](err); !ok || stale.Seen != last.Seen() {
		t.Errorf("a change on an old value: %v, want a StaleError that names what is there", err)
	}
	c.change(1, func(m *machinemarks.Mark) { m.Deleted = true })
	if _, err = send(last.Seen(), "", 0, "x"); !errors.Is(err, mark.ErrGone) {
		t.Errorf("a change of a mark deleted since: %v, want ErrGone", err)
	}
	if _, err = c.marks().Change(markID(9), mark.Base{Seen: first}, nil); !errors.Is(err, mark.ErrNoMark) {
		t.Errorf("a change of no mark: %v, want ErrNoMark", err)
	}
}

func TestTheSameActTwiceIsOneMarkAndAThoughtIsAlwaysNew(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	ask := machinemarks.Mark{ID: markID(1), Kind: machinemarks.Question, Path: aNote, Anchor: "section-one", At: day}
	first := c.add(ask)
	again := ask
	again.ID = markID(2)
	if line, added, err := c.marks().Add(&again, nil); err != nil || added || line.Seen() != first.Seen() {
		t.Errorf("a question asked twice: %q, added %t, %v; want the first", line.ID, added, err)
	}
	c.change(1, func(m *machinemarks.Mark) { m.Resolved = day })
	c.add(again)
	c.add(thought(3, "the same words"))
	c.add(thought(4, "the same words"))
	if open, err := c.marks().Questions(); err != nil || len(open) != 1 || open[0].ID != again.ID {
		t.Errorf("the open questions are %+v, %v; want the one asked again", open, err)
	}
	if here, err := c.marks().Live(aNote); err != nil || len(here) != 4 {
		t.Errorf("%d marks are on the note, %v; want 4", len(here), err)
	}
}

// Two yomihon on one vault, each a process, and a command beside them: every mark
// of each is kept.
func TestProcessesDoNotLoseEachOthersMarks(t *testing.T) {
	const each = 12
	if first := os.Getenv("MARK_TEST_FIRST"); first != "" {
		n, err := strconv.Atoi(first)
		if err != nil {
			t.Fatal(err)
		}
		c := &computer{t: t, root: os.Getenv("MARK_TEST_ROOT"), config: os.Getenv("MARK_TEST_CONFIG"), log: &logged{}}
		for i := range each {
			c.add(thought(n+i, strconv.Itoa(n+i)))
		}
		return
	}
	t.Parallel()
	c := newComputer(t)
	var running []*exec.Cmd
	for _, first := range []string{"100", "200", "300"} {
		child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestProcessesDoNotLoseEachOthersMarks$") // #nosec G204 G702 -- this test's own binary
		child.Env = append(os.Environ(), "MARK_TEST_FIRST="+first, "MARK_TEST_ROOT="+c.root, "MARK_TEST_CONFIG="+c.config)
		child.Stdout, child.Stderr = c.log, c.log
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		running = append(running, child)
	}
	for _, child := range running {
		if err := child.Wait(); err != nil {
			t.Fatalf("%v\n%s", err, c.log)
		}
	}
	if got := len(c.shown()); got != 3*each {
		t.Errorf("%d marks are kept, want %d", got, 3*each)
	}
	if got := strings.Count(contents(t, c.file()), "\n"); got != 3*each {
		t.Errorf("the vault holds %d lines, want %d", got, 3*each)
	}
}

// A line that is damaged costs itself. The log is told of it once, and one of
// this computer's own is set aside whole when the file is next written.
func TestADamagedLineCostsThatLineOnly(t *testing.T) {
	t.Parallel()
	a, b := newComputer(t), newComputer(t)
	a.add(thought(1, "on A"))
	b.add(thought(2, "on B"))
	b.add(thought(3, "also on B"))
	lines := strings.SplitAfter(contents(t, b.file()), "\n")
	writeFile(t, b.file(), lines[0][:40]+"\n"+lines[1])
	a.pull(b)
	const damaged = `{"v":1,"id":"words a hand spoiled`
	writeFile(t, a.file(), contents(t, a.file())+damaged)
	a.wantShown("on A", "also on B")
	for range 2 {
		view, err := a.marks().View()
		if err != nil || len(view.Problems) != 2 {
			t.Errorf("the view says of its files %q, %v; want one word on each", view.Problems, err)
		}
	}
	a.marks().Mend()
	if said := strings.Count(a.log.String(), "1 lines cannot be read"); said != 2 {
		t.Errorf("the log says it %d times, want once of each file: %s", said, a.log)
	}
	a.says("on A, again")
	if strings.Contains(contents(t, a.file()), "spoiled") || !strings.Contains(contents(t, filepath.Join(a.dir(), "set-aside.jsonl")), "\n"+damaged+"\n") {
		t.Error("the damaged line was not set aside whole")
	}
}

// Another computer's file of nothing but damage does not hold up a page: it is
// given up on, and what was read of it before that is kept. This computer's own
// is read to its end, since what it holds is about to be replaced.
func TestAFileOfDamageIsGivenUpOnUnlessItIsThisComputers(t *testing.T) {
	t.Parallel()
	a, b := newComputer(t), newComputer(t)
	a.add(thought(1, "on A"))
	b.add(thought(2, "on B"))
	b.add(thought(3, "after the damage"))
	lines := strings.SplitAfter(contents(t, b.file()), "\n")
	const many = 5000
	writeFile(t, b.file(), lines[0]+strings.Repeat("x\n", many)+lines[1])
	a.pull(b)
	a.wantShown("on A", "on B")
	if view, err := a.marks().View(); err != nil || len(view.Problems) != 1 || !strings.Contains(view.Problems[0], filepath.Base(b.file())[:8]) {
		t.Errorf("the view says %q, %v; want the one file named", view.Problems, err)
	}
	b.wantShown("on B", "after the damage")
}

// Another computer's file is not known to be what it says: one that is too long
// is not read, and the others are.
func TestAFileThatIsTooLongIsNotRead(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.add(thought(1, "here"))
	long := filepath.Join(c.marksFolder(), "ffffffff.jsonl")
	writeFile(t, long, "")
	if err := os.Truncate(long, 16<<20+1); err != nil {
		t.Fatal(err)
	}
	c.wantShown("here")
	if view, err := c.marks().View(); err != nil || len(view.Problems) != 1 {
		t.Errorf("the view says %q, %v; want the one file named", view.Problems, err)
	}
	// This computer's own is not replaced when it cannot be read: what is said is
	// kept in the ledger.
	if err := os.Rename(long, c.file()); err != nil {
		t.Fatal(err)
	}
	c.says("said beside it")
	c.wantShown("said beside it")
	if info, err := os.Stat(c.file()); err != nil || info.Size() != 16<<20+1 {
		t.Errorf("the file was written over: %v, %v", info, err)
	}
}

func TestAChangeIsRefusedWhereItWouldLoseWhatIsKept(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.add(thought(1, "kept"))
	ledger := filepath.Join(c.dir(), "ledger.jsonl")
	if err := os.Truncate(ledger, 16<<20+1); err != nil {
		t.Fatal(err)
	}
	c.wantShown("kept")
	m := thought(2, "new")
	if _, _, err := c.marks().Add(&m, nil); !errors.Is(err, mark.ErrUnreadable) {
		t.Errorf("with a ledger that cannot be read: %v, want ErrUnreadable", err)
	}

	// A file may hold so much: the next mark is refused and what is there stays.
	full := newComputer(t)
	full.add(thought(1, "first"))
	var data string
	for n := 10; ; n++ {
		big := thought(n, strings.Repeat("x", 32<<10))
		line, err := machinemarks.NewLine(&big, day, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(data)+len(line.Raw) >= 16<<20 {
			break
		}
		data += string(line.Raw) + "\n"
	}
	writeFile(t, filepath.Join(full.dir(), "ledger.jsonl"), data)
	m = thought(2, strings.Repeat("y", 32<<10))
	if _, _, err := full.marks().Add(&m, nil); !errors.Is(err, mark.ErrFull) {
		t.Errorf("past the most a file may hold: %v, want ErrFull", err)
	}
	if contents(t, filepath.Join(full.dir(), "ledger.jsonl")) != data {
		t.Error("a refused mark changed the ledger")
	}
}

// adoption is a vault that was marked at one path and then moved to another.
func adoption(t *testing.T) (c *computer, old string) {
	t.Helper()
	c = newComputer(t)
	c.add(thought(1, "committed"))
	store, _ := c.open()
	if _, _, err := store.MoveBookmark(aPlace(), nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SetFinished(aNote, true); err != nil {
		t.Fatal(err)
	}
	committed := contents(t, c.file())
	c.add(thought(2, "not committed"))
	writeFile(t, c.file(), committed)
	c.leave()
	old = c.root
	c.root = filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(old, c.root); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Dir(old))
	if err != nil {
		t.Fatal(err)
	}
	return c, filepath.Join(resolved, filepath.Base(old))
}

// The reader opened the moved folder, marked in it, and only then asked for what
// was kept: both are there, and asking again changes nothing.
func TestAdoptBringsWhatWasKeptForAFolderThatMoved(t *testing.T) {
	t.Parallel()
	c, old := adoption(t)
	c.wantShown("committed")
	c.add(thought(3, "after the move"))
	c.says("changed after the move")
	if err := c.marks().Adopt(old); err != nil {
		t.Fatal(err)
	}
	c.wantShown("changed after the move", "not committed", "after the move")
	store, _ := c.open()
	if held, found, err := store.Bookmark(); err != nil || !found || held != *aPlace() {
		t.Errorf("the bookmark is %+v, %t, %v; want the one kept before the move", held, found, err)
	}
	if finished, err := store.FinishedNotes(); err != nil || len(finished) != 1 || finished[0].RelPath != aNote {
		t.Errorf("the finished notes are %+v, %v; want the one from before the move", finished, err)
	}
	before := tree(t, c.config)
	if err := c.marks().Adopt(old); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(before, tree(t, c.config)); diff != "" {
		t.Errorf("adopting again changed (-before +after):\n%s", diff)
	}
}

// With no mark kept there is no file to know the folder by, so the bookmark and
// the finished notes are taken only where no other folder stands at the path. A
// link there that leads to the moved folder is no other.
func TestAdoptTakesABookmarkAloneOnlyFromAPathThatWasLeft(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	from := &computer{t: t, root: t.TempDir(), config: c.config, log: &logged{}}
	store, _ := from.open()
	if _, _, err := store.MoveBookmark(aPlace(), nil); err != nil {
		t.Fatal(err)
	}
	old, err := filepath.EvalSymlinks(from.root)
	if err != nil {
		t.Fatal(err)
	}
	before := tree(t, c.config)
	if err = c.marks().Adopt(old); !errors.Is(err, mark.ErrStillThere) {
		t.Errorf("Adopt of a folder that did not move = %v, want ErrStillThere", err)
	}
	if diff := cmp.Diff(before, tree(t, c.config)); diff != "" {
		t.Errorf("the refusal wrote (-before +after):\n%s", diff)
	}
	from.leave()
	if err = os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(c.root, old); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if err = c.marks().Adopt(old); err != nil {
		t.Fatal(err)
	}
	here, _ := c.open()
	if held, found, err := here.Bookmark(); err != nil || !found || held != *aPlace() {
		t.Errorf("the bookmark is %+v, %t, %v; want the one kept before the move", held, found, err)
	}
}

// Marks that cannot be brought leave the bookmark and the finished notes where
// they are too, so that nothing was adopted.
func TestAdoptBringsAllOrNothing(t *testing.T) {
	t.Parallel()
	c, old := adoption(t)
	writeFile(t, filepath.Join(c.dir(), "ledger.jsonl", "in the way"), "")
	if err := c.marks().Adopt(old); !errors.Is(err, mark.ErrUnreadable) {
		t.Errorf("Adopt = %v, want ErrUnreadable", err)
	}
	store, _ := c.open()
	if _, found, err := store.Bookmark(); err != nil || found || len(finishedNotes(t, store)) > 0 {
		t.Errorf("the bookmark was taken: %t, %v, or the finished notes %q", found, err, finishedNotes(t, store))
	}
}

// What is kept for another folder is not taken, and nothing is written.
func TestAdoptRefuses(t *testing.T) {
	t.Parallel()
	c, old := adoption(t)
	other := &computer{t: t, root: t.TempDir(), config: c.config, log: &logged{}}
	other.add(thought(5, "said of another folder"))
	name := func(c *computer) string {
		root, err := filepath.EvalSymlinks(c.root)
		if err != nil {
			t.Fatal(err)
		}
		return root
	}
	damaged := &computer{t: t, root: t.TempDir(), config: c.config, log: &logged{}}
	writeFile(t, filepath.Join(damaged.dir(), "progress.json"), "not a file this wrote")
	nameless := &computer{t: t, root: t.TempDir(), config: c.config, log: &logged{}}
	writeFile(t, filepath.Join(nameless.dir(), "machine-id", "a folder in its place"), "")
	before, inVault := tree(t, c.config), tree(t, c.root)
	for path, want := range map[string]error{
		"relative/path":             mark.ErrInvalid,
		name(c):                     mark.ErrOwnPath,
		name(other):                 mark.ErrOtherVault,
		name(damaged):               mark.ErrEarlierUnreadable,
		name(nameless):              mark.ErrEarlierUnreadable,
		filepath.Join(old, "never"): mark.ErrNothingKept,
	} {
		if err := c.marks().Adopt(path); !errors.Is(err, want) {
			t.Errorf("Adopt(%s) = %v, want %v", path, err, want)
		}
	}
	if diff := cmp.Diff(before, tree(t, c.config)); diff != "" {
		t.Errorf("a refusal wrote (-before +after):\n%s", diff)
	}
	if diff := cmp.Diff(inVault, tree(t, c.root)); diff != "" {
		t.Errorf("a refusal wrote in the vault (-before +after):\n%s", diff)
	}
}
