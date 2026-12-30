package machinemarks

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/vault"
)

// crowded is put, asked again while another holds the vault's lock: several
// writers of two processes poll one lock while a slow runner stalls them, and
// past confdir.LockWait one of them is told the lock is held although nothing
// is wrong. The tests that crowd the lock ask whether anything is lost, not how
// fast the lock comes free, and ErrLocked writes nothing.
func crowded[T any](put func() (T, error)) (T, error) {
	for {
		res, err := put()
		if !errors.Is(err, confdir.ErrLocked) {
			return res, err
		}
	}
}

// open is every mark, whatever the privacy rules say: what a test wants to see.
func open(*Mark) bool { return true }

// clock is a time the test sets, in milliseconds since the epoch.
type clock struct{ ms int64 }

func (c *clock) now() time.Time { return time.UnixMilli(c.ms) }
func (c *clock) tick()          { c.ms += 1000 }

var clocks sync.Map

// clockOf is the clock of the machines of one test, which share it: a time is
// later on any machine than an earlier one on another.
func clockOf(t *testing.T) *clock {
	t.Helper()
	c, _ := clocks.LoadOrStore(t.Name(), &clock{ms: 1_700_000_000_000})
	ck, ok := c.(*clock)
	if !ok {
		t.Fatal("the clocks hold something that is not a clock")
	}
	return ck
}

// clone is one machine's working tree of a vault and its own configuration
// directory: what a computer has when the vault is shared through git.
type clone struct {
	t     *testing.T
	name  string
	root  string
	conf  string
	dir   confdir.Dir
	clock *clock
	m     *Marks
}

func newClone(t *testing.T, name string) *clone {
	t.Helper()
	c := &clone{t: t, name: name, root: t.TempDir(), conf: t.TempDir(), clock: clockOf(t)}
	if err := os.MkdirAll(filepath.Join(c.root, "courses", "pg"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.root, "courses", "pg", "vacuum.md"), []byte("# Vacuum\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, err := confdir.VaultDir(confdir.At(c.conf), c.root)
	if err != nil {
		t.Fatal(err)
	}
	c.dir = dir
	c.restart()
	return c
}

// restart is a new process over the same vault and configuration directory.
func (c *clone) restart() {
	c.t.Helper()
	r, err := vault.Open(c.root)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { _ = r.Close() }) //nolint:errcheck // the test is over
	m, err := Open(r, c.dir, slog.New(slog.DiscardHandler))
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { _ = m.Close() }) //nolint:errcheck // the test is over
	m.now = c.clock.now
	c.m = m
}

func (c *clone) marksDir() string { return filepath.Join(c.root, "reader-notes", ".yomihon", "marks") }

// file is the machine file of the machine with this id, in c's vault.
func (c *clone) file(id string) string { return filepath.Join(c.marksDir(), id+".jsonl") }

// receive puts data in c's vault as the machine file of the machine with this
// id, the way a git pull does.
func (c *clone) receive(id string, data []byte) {
	c.t.Helper()
	if err := os.MkdirAll(c.marksDir(), 0o750); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(c.file(id), data, 0o600); err != nil {
		c.t.Fatal(err)
	}
}

// id is this machine's id, which its first write makes.
func (c *clone) id() string {
	c.t.Helper()
	return c.view().MachineID()
}

func (c *clone) view() *View {
	c.t.Helper()
	v, err := c.m.View()
	if err != nil {
		c.t.Fatal(err)
	}
	return v
}

// entry is the mark as this machine reads it, and fails if there is none.
func (c *clone) entry(id string) Entry {
	c.t.Helper()
	e, ok := c.view().Entry(id, open)
	if !ok {
		c.t.Fatalf("%s reads no mark %s", c.name, id)
	}
	return e
}

func (c *clone) put(m Mark, base Seen) Result { //nolint:gocritic // hugeParam: a test helper; the call sites read better with a value
	c.t.Helper()
	c.clock.tick()
	res, err := c.m.Put(c.t.Context(), &m, base, nil)
	if err != nil {
		c.t.Fatalf("%s: Put: %v", c.name, err)
	}
	return res
}

// say writes a thought with these words as the whole value of mark n, on top of
// what this machine reads of it now.
func (c *clone) say(n int, words string) Result {
	c.t.Helper()
	var base Seen
	if e, ok := c.view().Entry(mid(n), open); ok {
		base = e.Seen
	}
	return c.put(thought(n, words), base)
}

func (c *clone) delete(n int) Result {
	c.t.Helper()
	c.clock.tick()
	res, err := c.m.Delete(c.t.Context(), mid(n), c.entry(mid(n)).Seen, nil)
	if err != nil {
		c.t.Fatalf("%s: Delete: %v", c.name, err)
	}
	return res
}

// words is what the entry of mark n says now, with each other value after it.
func (c *clone) words(n int) string {
	c.t.Helper()
	e, ok := c.view().Entry(mid(n), open)
	if !ok {
		return "(none)"
	}
	var parts []string
	for i := range e.Values {
		v := &e.Values[i]
		w := v.Mark.Body
		if v.Mark.Deleted {
			w = "deleted:" + w
		}
		parts = append(parts, w)
	}
	return strings.Join(parts, " | ")
}

// pull stands for git: the machine files are what is shared, each machine
// changes only its own, and a pull brings the other's own file over the copy
// this working tree has.
func pull(from, to *clone) {
	to.t.Helper()
	if from.id() != to.id() {
		to.receive(from.id(), readFile(to.t, from.file(from.id())))
	}
}

// mid is the id of mark n.
func mid(n int) string { return fmt.Sprintf("%032x", n) }

func thought(n int, body string) Mark {
	return Mark{
		ID: mid(n), Kind: Thought, Path: "courses/pg/vacuum.md", Anchor: "dead-tuples", Body: body,
		At: time.Date(2026, 11, 21, 9, 0, n, 0, time.UTC),
	}
}

func highlight(n int, quote string) Mark {
	m := thought(n, "")
	m.Kind, m.Quote = Highlight, quote
	return m
}

// readFile is a file of the vault.
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) // #nosec G304 -- a test's own path
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// tree is every file under dir with what it holds, to see that nothing changed.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p) //nolint:errcheck // p is under dir
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p) // #nosec G304 G122 -- a test's own path, not a link
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// ledgerBytes is the ledger file as it is.
func (c *clone) ledgerBytes() []byte {
	b, _ := os.ReadFile(c.dir.Join("ledger.jsonl")) //nolint:errcheck // none is the empty ledger
	return b
}

// changedPaths names what differs between two trees, or is empty.
func changedPaths(before, after map[string]string) string {
	var out []string
	for p, d := range after {
		if was, ok := before[p]; !ok || was != d {
			out = append(out, p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			out = append(out, p+" (gone)")
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// apart makes a mark both machines hold and each has since changed: B last.
func apart(t *testing.T) (a, b *clone) {
	t.Helper()
	a, b = newClone(t, "A"), newClone(t, "B")
	a.say(1, "first")
	pull(a, b)
	a.say(1, "A's words")
	b.say(1, "B's words")
	pull(a, b)
	pull(b, a)
	return a, b
}
