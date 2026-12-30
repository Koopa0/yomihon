package machinemarks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/childtest"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/sealedline"
	"github.com/koopa0/yomihon/internal/vault"
)

// The tests here start this test binary again as another process on the same
// vault, which these variables tell what to write.
const (
	childModeVar   = "YOMIHON_TEST_MACHINEMARKS_MODE"
	childRootVar   = "YOMIHON_TEST_MACHINEMARKS_ROOT"
	childConfigVar = "YOMIHON_TEST_MACHINEMARKS_CONFIG"
	childFirstVar  = "YOMIHON_TEST_MACHINEMARKS_FIRST"
)

const (
	togetherMarks = 60
	killMarks     = 120
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(childModeVar); mode != "" {
		if err := runChild(mode); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runChild(mode string) error {
	first, err := strconv.Atoi(os.Getenv(childFirstVar))
	if err != nil {
		return err
	}
	r, err := vault.Open(os.Getenv(childRootVar))
	if err != nil {
		return err
	}
	dir, err := confdir.VaultDir(confdir.At(os.Getenv(childConfigVar)), os.Getenv(childRootVar))
	if err != nil {
		return err
	}
	m, err := Open(r, dir, slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	if mode == "together" {
		return errors.Join(together(m, first), m.Close())
	}
	for i := first; ; i++ { // until it is killed
		fmt.Println("begin", i) //nolint:forbidigo // what the parent process reads
		if err := writeOver(m, killMark(i)); err != nil {
			return err
		}
		fmt.Println("done", i) //nolint:forbidigo // what the parent process reads
	}
}

// writeOver puts a mark on what the vault now says of it, however often another
// process comes between.
func writeOver(m *Marks, mark Mark) error { //nolint:gocritic // hugeParam: a test helper; the call sites read better with a value
	for {
		view, err := m.View()
		if err != nil {
			return err
		}
		e, _ := view.Entry(mark.ID, open)
		_, err = crowded(func() (Result, error) { return m.Put(context.Background(), &mark, e.Seen, nil) })
		if !errors.Is(err, ErrStale) && !errors.Is(err, ErrNoBase) {
			return err
		}
	}
}

// together writes marks of the process's own, from first on, and now and then
// edits mark 1, which both processes share.
func together(m *Marks, first int) error {
	for i := first; i < first+togetherMarks; i++ {
		if err := writeOver(m, thought(i, strconv.Itoa(i))); err != nil {
			return err
		}
		if i%5 == 0 {
			if err := writeOver(m, thought(1, "edit "+strconv.Itoa(i))); err != nil {
				return err
			}
		}
	}
	return nil
}

// killMark is the i-th write of a process that is to be killed: 8 KiB that
// begin with i, over killMarks marks in turn.
func killMark(i int) Mark {
	return thought(100+i%killMarks, fmt.Sprintf("%09d", i)+strings.Repeat("x", 8<<10-9))
}

func child(a *clone, mode string, first int) *exec.Cmd {
	cmd := exec.CommandContext(a.t.Context(), os.Args[0], "-test.run=^$") // #nosec G204 G702 -- this test binary, run again as a writer
	cmd.Env = append(os.Environ(), childModeVar+"="+mode, childRootVar+"="+a.root, childConfigVar+"="+a.conf, childFirstVar+"="+strconv.Itoa(first))
	cmd.Stderr = os.Stderr
	return cmd
}

func TestTwoProcessesWriteAtOnceAndLoseNothing(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "the shared mark")
	one, two := child(a, "together", 1000), child(a, "together", 2000)
	if err := errors.Join(one.Start(), two.Start()); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(one.Wait(), two.Wait()); err != nil {
		t.Fatalf("a writer failed: %v", err)
	}
	a.restart()
	if v := a.view(); v.Damaged() != 0 || v.DamagedOwn() != 0 || v.Missing() != 0 {
		t.Errorf("%d damaged, %d own damaged, %d missing", v.Damaged(), v.DamagedOwn(), v.Missing())
	}
	if bytes.Contains(a.ledgerBytes(), []byte(`"kind":"retire"`)) {
		t.Error("a process of this machine was taken for another machine")
	}
	for i := range togetherMarks {
		for _, n := range []int{1000 + i, 2000 + i} {
			if got := a.words(n); got != strconv.Itoa(n) {
				t.Fatalf("mark %d reads %q", n, got)
			}
		}
	}
	if n := len(a.entry(mid(1)).Values); n != 1 {
		t.Errorf("the shared mark is a conflict of %d values after writers that each read the last", n)
	}
	if n := len(sealedline.Lines(readFile(t, a.file(a.id())))); n != 1+2*togetherMarks {
		t.Errorf("the file holds %d lines, want %d: one a mark", n, 1+2*togetherMarks)
	}
}

// killAWriter lets another process write to a from the first-th write on, kills
// it, and holds what must be true whatever the moment was: each mark in answered,
// and each the process said was done, reads that write or a later one, and the
// next write leaves the file whole.
func killAWriter(a *clone, first, begins int, until func() bool, wait time.Duration, answered map[int]int) {
	a.t.Helper()
	cmd := child(a, "kill", first)
	out, err := cmd.StdoutPipe()
	if err != nil {
		a.t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		a.t.Fatal(err)
	}
	c := childtest.Watch(out, func() error {
		killErr := cmd.Process.Kill()
		_ = cmd.Wait() //nolint:errcheck // a killed process answers that it was killed
		return killErr
	})
	for _, words := range c.KillAfter(a.t, begins, until, wait) {
		i, convErr := strconv.Atoi(words)
		if convErr != nil {
			a.t.Fatal(convErr)
		}
		answered[100+i%killMarks] = i
	}

	a.restart()
	v := a.view()
	id := v.MachineID()
	if v.DamagedOwn() != 0 || v.LedgerChanged() != 0 {
		a.t.Fatalf("after a kill %d own lines are damaged and %d ledger lines changed", v.DamagedOwn(), v.LedgerChanged())
	}
	for n, want := range answered {
		if got, convErr := strconv.Atoi(a.words(n)[:min(9, len(a.words(n)))]); convErr != nil || got < want {
			a.t.Fatalf("after a kill mark %d reads write %d, and write %d was answered for", n, got, want)
		}
	}
	a.say(1, "after the kill")
	v = a.view()
	if v.Missing() != 0 || v.DamagedOwn() != 0 || (id != "" && v.MachineID() != id) {
		a.t.Fatalf("after a kill and a write: %d missing, %d damaged, id %q (was %q)", v.Missing(), v.DamagedOwn(), v.MachineID(), id)
	}
	if got, want := len(sealedline.Lines(readFile(a.t, a.file(a.id())))), len(v.Entries(open)); got != want {
		a.t.Fatalf("after a kill and a write the file holds %d lines for %d marks", got, want)
	}
	if n := bytes.Count(a.ledgerBytes(), []byte(`"kind":"header"`)); n != 1 {
		a.t.Fatalf("after a kill the ledger holds %d headers", n)
	}
}

func upTo(d time.Duration) time.Duration {
	return rand.N(d) // #nosec G404 -- the moment of a kill, not a secret
}

func TestAWriterKilledAtAnyMomentLosesNothingItAnsweredFor(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	answered := map[int]int{}
	for i := range killMarks { // the file the child rewrites is long from the start
		a.put(killMark(i), nil)
	}
	for kill := 1; kill <= 12; kill++ {
		wait := upTo(60 * time.Millisecond)
		var recorded func() bool
		if kill%2 == 0 { // soon after the line is in the ledger, before the file is installed
			size := len(a.ledgerBytes())
			recorded = func() bool { return len(a.ledgerBytes()) > size }
			wait = upTo(3 * time.Millisecond)
		}
		killAWriter(a, kill*killMarks*1000, 1+kill%3, recorded, wait, answered)
	}
}

func TestAWriterKilledDuringItsFirstWritesLeavesAVaultThatWrites(t *testing.T) {
	t.Parallel()
	for range 25 {
		killAWriter(newClone(t, "A"), 1, 1, nil, upTo(12*time.Millisecond), map[int]int{})
	}
}

// TestAChangeRecordedAndNotInstalledIsReadAndPutBack is the moment between the
// two, which a kill meets only by luck, made by a folder that takes no file.
func TestAChangeRecordedAndNotInstalledIsReadAndPutBack(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder's mode does not stop the owner on this system")
	}
	for _, firstWrite := range []bool{true, false} {
		a := newClone(t, "A")
		folder := a.root
		if !firstWrite {
			a.say(1, "the words before")
			folder = a.marksDir()
		}
		if err := os.Chmod(folder, 0o500); err != nil { // #nosec G302 -- a test makes its own folder read only
			t.Fatal(err)
		}
		e, _ := a.view().Entry(mid(1), open)
		_, err := a.m.Put(t.Context(), new(thought(1, "recorded and not installed")), e.Seen, nil)
		if chmodErr := os.Chmod(folder, 0o700); chmodErr != nil { // #nosec G302 -- the test's own folder, given back its mode
			t.Fatal(chmodErr)
		}
		if !errors.Is(err, ErrNotInVault) {
			t.Fatalf("Put while the folder refuses the file = %v, want ErrNotInVault", err)
		}
		a.restart()
		id := a.id()
		if v := a.view(); v.Missing() == 0 || a.words(1) != "recorded and not installed" {
			t.Fatalf("the next process reads %q with %d missing; want the change, counted missing", a.words(1), v.Missing())
		}
		a.say(2, "the next write")
		if v := a.view(); v.Missing() != 0 || v.DamagedOwn() != 0 || v.MachineID() != id || !bytes.Contains(readFile(t, a.file(id)), []byte("recorded and not installed")) {
			t.Fatalf("the next write did not put the change in the file: %d missing, %d damaged, id %q (was %q)", v.Missing(), v.DamagedOwn(), v.MachineID(), id)
		}
	}
}
