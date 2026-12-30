package ledger

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/childtest"
	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// The tests here start this test binary again as another process that writes to
// the ledger in the directory childDirVar names, under the name in childNameVar.
const (
	childDirVar  = "YOMIHON_TEST_LEDGER_DIR"
	childNameVar = "YOMIHON_TEST_LEDGER_NAME"
)

// togetherLines is how many lines a process writes that is not to be killed.
const togetherLines = 150

func TestMain(m *testing.M) {
	if name := os.Getenv(childNameVar); name != "" {
		if err := runChild(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func childDir(config string) (confdir.Dir, error) {
	return confdir.VaultDir(confdir.At(config), "/vaults/notes")
}

func runChild(name string) error {
	dir, err := childDir(os.Getenv(childDirVar))
	if err != nil {
		return err
	}
	l := open(dir)
	l.compactAt = 64 << 10
	for i := 0; name == "killed" || i < togetherLines; i++ {
		fmt.Println("begin", i) //nolint:forbidigo // what the parent process reads
		seq, err := recordCrowded(l, childLine(name, i))
		if err != nil {
			return err
		}
		fmt.Println("done", seq, i) //nolint:forbidigo // what the parent process reads
	}
	return nil
}

// childLine is the i-th line of a process: 6 KiB, all the way through of i,
// about three marks of its own in turn, so that every eleventh or so runs a
// compaction.
func childLine(name string, i int) *Event {
	return markEvent(name, fmt.Sprintf("%s-%d", name, i%3), strings.Repeat(fmt.Sprintf("%08d", i), 6<<10/8))
}

func child(t *testing.T, config, name string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") // #nosec G204 G702 -- this test binary, run again as a writer
	cmd.Env = append(os.Environ(), childDirVar+"="+config, childNameVar+"="+name)
	cmd.Stderr = os.Stderr
	return cmd
}

// newest is the last line of each mark in the ledger, which must read whole.
func newest(t *testing.T, dir confdir.Dir) (latest map[string]Event, lines int) {
	t.Helper()
	events, changed, err := open(dir).Events()
	if err != nil || changed != 0 {
		t.Fatalf("the ledger says %d lines were changed, %v", changed, err)
	}
	latest = map[string]Event{}
	for i := range events {
		if i > 0 && events[i].Seq == events[i-1].Seq {
			t.Fatalf("seq %d is on two lines", events[i].Seq)
		}
		latest[events[i].Mark] = events[i]
	}
	return latest, len(events)
}

func TestTwoProcessesRecordAtOnceAndLoseNothing(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	dir, err := childDir(config)
	if err != nil {
		t.Fatal(err)
	}
	one, two := child(t, config, "one"), child(t, config, "two")
	if err = errors.Join(one.Start(), two.Start()); err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(one.Wait(), two.Wait()); err != nil {
		t.Fatalf("a writer failed: %v", err)
	}
	latest, lines := newest(t, dir)
	if lines >= 2*togetherLines {
		t.Errorf("the ledger holds all %d lines, so no compaction ran among the writers", lines)
	}
	for _, name := range []string{"one", "two"} {
		for i := togetherLines - 3; i < togetherLines; i++ {
			if want := childLine(name, i); !bytes.Equal(latest[want.Mark].Content, want.Content) {
				t.Errorf("the newest line of %s is %.16q, want line %d", want.Mark, latest[want.Mark].Content, i)
			}
		}
	}
}

// TestAWriterKilledWhileItCompactsLosesNoLiveLine kills a process at moments left
// to chance until one has fallen between a compaction's new file and its rename.
func TestAWriterKilledWhileItCompactsLosesNoLiveLine(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	dir, err := childDir(config)
	if err != nil {
		t.Fatal(err)
	}
	leftovers := func() int {
		names, globErr := filepath.Glob(dir.Join(".ledger-*.jsonl"))
		if globErr != nil {
			t.Fatal(globErr)
		}
		return len(names)
	}
	caught := false
	for kill := 1; kill <= 300 && (kill <= 12 || !caught); kill++ {
		cmd := child(t, config, "killed")
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		c := childtest.Watch(out, func() error {
			killErr := cmd.Process.Kill()
			_ = cmd.Wait() //nolint:errcheck // a killed process answers that it was killed
			return killErr
		})
		answered := c.KillAfter(t, 1+rand.IntN(16), nil, rand.N(20*time.Millisecond)) // #nosec G404 -- the moment of a kill, not a secret
		caught = caught || leftovers() > 0

		latest, _ := newest(t, dir)
		for _, words := range answered {
			seq, line, _ := strings.Cut(words, " ")
			s, err1 := strconv.ParseUint(seq, 10, 64)
			i, err2 := strconv.Atoi(line)
			if err1 != nil || err2 != nil {
				t.Fatalf("the child said done %q", words)
			}
			want := childLine("killed", i)
			if got := latest[want.Mark]; got.Seq < s || got.Seq == s && !bytes.Equal(got.Content, want.Content) {
				t.Fatalf("after kill %d the newest line of %s is seq %d, and %d was answered for", kill, want.Mark, got.Seq, s)
			}
		}
		seq := record(t, open(dir), markEvent("test", "after", "the kill"))
		for mark, e := range latest {
			if seq <= e.Seq {
				t.Fatalf("after kill %d the next line took seq %d, and %s has %d", kill, seq, mark, e.Seq)
			}
		}
		if n := leftovers(); n != 0 {
			t.Fatalf("after kill %d the next process's first Record left %d files of a compaction", kill, n)
		}
	}
	if !caught {
		t.Error("no kill fell between a compaction's new file and its rename")
	}
}
