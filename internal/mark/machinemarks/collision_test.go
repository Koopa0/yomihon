package machinemarks

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/ledger"
)

// copyConfig copies a configuration directory, as moving to a new computer or
// restoring a backup does: two computers then write under one machine id.
func copyConfig(t *testing.T, from, to *clone) {
	t.Helper()
	entries, err := os.ReadDir(from.dir.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(to.dir.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "machine-file.lock" {
			continue
		}
		if err = os.WriteFile(to.dir.Join(e.Name()), readFile(t, from.dir.Join(e.Name())), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pull(from, to)
	to.restart()
	from.restart() // a new process, which the copied ledger has never heard of
}

// collided is a machine that wrote mark 2 under the id it shares with another
// and then pulled the file the other wrote mark 3 to under it.
func collided(t *testing.T) (b *clone, idA string) {
	t.Helper()
	a := newClone(t, "A")
	b = newClone(t, "B")
	a.say(1, "before the copy")
	copyConfig(t, a, b)
	b.say(2, "B under the shared id")
	if b.id() != a.id() || strings.Contains(string(b.ledgerBytes()), `"kind":"retire"`) {
		t.Fatal("the copy left the id before any other computer wrote under it")
	}
	a.say(3, "A under the shared id")
	b.receive(a.id(), readFile(t, a.file(a.id())))
	return b, a.id()
}

func assertReads(t *testing.T, c *clone, want ...string) {
	t.Helper()
	for i, words := range want {
		if got := c.words(i + 1); got != words {
			t.Errorf("%s reads mark %d as %q, want %q", c.name, i+1, got, words)
		}
	}
	if n := c.view().Missing(); n != 0 {
		t.Errorf("%s counts %d missing, want none", c.name, n)
	}
}

func TestACopiedConfigurationDirectoryIsTwoMachines(t *testing.T) {
	t.Parallel()
	b, idA := collided(t)
	foreign, err := (&markLine{Fmt: lineFormat, M: idA, Rev: 900, T: 1, Mark: thought(9, "no process of B wrote this")}).encode()
	if err != nil {
		t.Fatal(err)
	}
	shared := append(readFile(t, b.file(idA)), append(foreign, '\n')...)
	b.receive(idA, shared)
	if b.view().IDRetired() {
		t.Fatal("B left its id before it wrote")
	}
	b.say(4, "B leaves")
	left := b.id()
	if left == idA || !b.view().IDRetired() {
		t.Fatal("B went on under A's id after it found A's lines under it")
	}
	all := []string{"before the copy", "B under the shared id", "A under the shared id", "B leaves"}
	assertReads(t, b, all...)
	if !bytes.Equal(readFile(t, b.file(idA)), shared) {
		t.Error("B rewrote the file of the id it left")
	}
	own := string(readFile(t, b.file(left)))
	if !strings.Contains(own, "B under the shared id") || strings.Contains(own, "no process of B") {
		t.Errorf("the file of B's new id does not hold the lines B wrote before, and no other: %s", own)
	}

	if err = os.Remove(b.file(left)); err != nil {
		t.Fatal(err)
	}
	if b.view().Missing() == 0 {
		t.Error("nothing is missing after B's file was taken away")
	}
	if _, err = b.m.Restore(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertReads(t, b, all...)

	b.restart()
	b.say(2, "changed under the new id")
	if b.id() != left {
		t.Errorf("B changed its id again: %q after %q", b.id(), left)
	}
	all[1] = "changed under the new id"
	assertReads(t, b, all...)
	before, err := os.Stat(b.file(left))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.m.Restore(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after, statErr := os.Stat(b.file(left)); statErr != nil || !os.SameFile(before, after) {
		t.Errorf("Restore replaced a file that held everything, %v", statErr)
	}
}

func TestALeaveStoppedHalfWayIsFinished(t *testing.T) {
	t.Parallel()
	b, idA := collided(t)
	if _, err := b.m.ledger.Record(t.Context(), &ledger.Event{Kind: kindRetire, ID: idA}); err != nil {
		t.Fatal(err)
	}
	b.restart()
	b.say(4, "B after the crash")
	if b.id() == idA {
		t.Error("B went on under the id it had left")
	}
	assertReads(t, b, "before the copy", "B under the shared id", "A under the shared id", "B after the crash")
}
