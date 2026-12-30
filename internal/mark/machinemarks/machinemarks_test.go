package machinemarks

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/sealedline"
)

func TestAReadMakesNothing(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	vaultBefore, confBefore := tree(t, a.root), tree(t, a.conf)
	v := a.view()
	if len(v.Entries(open)) != 0 || v.MachineID() != "" || v.Missing() != 0 {
		t.Fatalf("a vault nobody marked reads as %d marks, id %q, %d missing", len(v.Entries(open)), v.MachineID(), v.Missing())
	}
	if diff := changedPaths(vaultBefore, tree(t, a.root)) + changedPaths(confBefore, tree(t, a.conf)); diff != "" {
		t.Errorf("a read changed %s", diff)
	}
}

func TestAReadIsNotHeldBehindAChangeThatWaitsForTheLedger(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "first")
	other, err := confdir.Acquire(t.Context(), a.dir, "ledger.lock", 0)
	if err != nil {
		t.Fatal(err)
	}
	changed := make(chan error, 1)
	next, base := thought(1, "second"), a.entry(mid(1)).Seen
	go func() {
		_, putErr := a.m.Put(t.Context(), &next, base, nil)
		changed <- putErr
	}()
	for range 5 {
		time.Sleep(20 * time.Millisecond) // long enough for the change to be waiting
		if got := a.words(1); got != "first" {
			t.Errorf("a read while the change waits says %q, want what is there", got)
		}
	}
	select {
	case err = <-changed:
		t.Fatalf("the change did not wait: %v", err)
	default:
	}
	if err = other.Release(); err != nil {
		t.Fatal(err)
	}
	if err = <-changed; err != nil || a.words(1) != "second" {
		t.Errorf("once the lock came free the change = %v and the mark reads %q", err, a.words(1))
	}
}

func TestALedgerThatCannotBeReadFailsTheReadAndTheWrite(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "first")
	before := tree(t, a.root)
	if err := os.Remove(a.dir.Join("ledger.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(a.dir.Join("ledger.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := a.m.View(); !errors.Is(err, ErrLedgerUnreadable) {
		t.Errorf("View = %v, want ErrLedgerUnreadable", err)
	}
	if _, err := a.m.Put(t.Context(), new(thought(2, "second")), nil, nil); !errors.Is(err, ErrLedgerUnreadable) {
		t.Errorf("Put = %v, want ErrLedgerUnreadable", err)
	}
	if diff := changedPaths(before, tree(t, a.root)); diff != "" {
		t.Errorf("a refused write changed %s", diff)
	}
}

// The next tests are two computers that share a vault through git: a value one
// of them wrote without having read the other's stands beside it, and nothing
// is dropped but what a later value was written on.

func TestTwoMachinesEditOneMarkAtOnce(t *testing.T) {
	t.Parallel()
	a, b := apart(t)
	for _, c := range []*clone{a, b} {
		if got := c.words(1); got != "B's words | A's words" {
			t.Fatalf("%s reads %q, want both, the later first", c.name, got)
		}
	}
	a.say(1, "settled")
	a.say(1, "settled again")
	pull(a, b)
	for _, c := range []*clone{a, b} {
		if got := c.words(1); got != "settled again" {
			t.Errorf("%s reads %q after the choice was written and written over, want one value", c.name, got)
		}
	}
}

func TestAConflictShowsTheNewestValueStillAlive(t *testing.T) {
	t.Parallel()
	for name, last := range map[string]string{"the edit last": "edit", "the deletion last": "delete", "both deleted": "both"} {
		a, b := newClone(t, "A"), newClone(t, "B")
		a.say(1, "first")
		pull(a, b)
		want := "A's words | deleted:first"
		switch last {
		case "edit":
			b.delete(1)
			a.say(1, "A's words")
		case "delete":
			a.say(1, "A's words")
			b.delete(1)
		case "both":
			a.delete(1)
			b.delete(1)
			want = "deleted:first | deleted:first"
		}
		pull(a, b)
		pull(b, a)
		for _, c := range []*clone{a, b} {
			if got := c.words(1); got != want {
				t.Errorf("%s: %s reads %q, want %q", name, c.name, got, want)
			}
		}
	}
}

// TestAnOwnValueNobodyWasShownIsSetAside: A writes on what its page showed, B's
// newer words, so A's own file no longer holds the words A wrote before. The
// ledger keeps them, through compactions.
func TestAnOwnValueNobodyWasShownIsSetAside(t *testing.T) {
	t.Parallel()
	a, _ := apart(t)
	a.say(1, "B's words, changed by A")
	for round := range 3 {
		if strings.Contains(string(readFile(t, a.file(a.id()))), "A's words") || strings.Contains(a.words(1), "A's words") {
			t.Fatalf("round %d: the mark still has the value in the vault, so nothing was set aside", round)
		}
		var aside []string
		for i := range a.entry(mid(1)).Aside {
			aside = append(aside, a.entry(mid(1)).Aside[i].Mark.Body)
		}
		if !slices.Equal(aside, []string{"A's words"}) {
			t.Fatalf("round %d: set aside = %q, want A's words", round, aside)
		}
		if _, ok := a.view().Entry(mid(1), func(m *Mark) bool { return m.Body != "A's words" }); ok {
			t.Error("a mark was given whose value set aside the gate refuses")
		}
		if err := a.m.ledger.Compact(t.Context()); err != nil {
			t.Fatal(err)
		}
		a.say(1, "words after a compaction")
		a.restart()
	}
}

// TestTheGateHoldsBackAMarkForAnyOfItsValues asks for a mark only the ledger
// holds, and for a conflict whose first or whose second value is refused.
func TestTheGateHoldsBackAMarkForAnyOfItsValues(t *testing.T) {
	t.Parallel()
	notReserved := func(m *Mark) bool { return !strings.HasPrefix(m.Path, "agent/") }
	for _, tt := range []struct {
		name    string
		arrange func(a, b *clone, secret Mark)
		values  int
	}{
		{"in the ledger alone", func(a, _ *clone, secret Mark) {
			a.put(secret, nil)
			if err := os.Remove(a.file(a.id())); err != nil {
				a.t.Fatal(err)
			}
		}, 1},
		{"the newer side", func(a, b *clone, secret Mark) {
			b.say(1, "first")
			pull(b, a)
			a.say(1, "A's side")
			b.put(secret, b.entry(mid(1)).Seen)
			pull(b, a)
		}, 2},
		{"the older side", func(a, b *clone, secret Mark) {
			b.say(1, "first")
			pull(b, a)
			b.put(secret, b.entry(mid(1)).Seen)
			a.say(1, "A's side")
			pull(b, a)
		}, 2},
	} {
		a, b := newClone(t, "A"), newClone(t, "B")
		secret := thought(1, "a note an agent holds")
		secret.Path = "agent/secret.md"
		a.say(2, "an ordinary note")
		tt.arrange(a, b, secret)
		if got := len(a.entry(mid(1)).Values); got != tt.values {
			t.Fatalf("%s: the mark has %d values, want %d", tt.name, got, tt.values)
		}
		if _, ok := a.view().Entry(mid(1), notReserved); ok {
			t.Errorf("%s: Entry gave a mark the gate refuses", tt.name)
		}
		if got := a.view().Entries(notReserved); len(got) != 1 || got[0].Mark().ID != mid(2) {
			t.Errorf("%s: Entries gave %d marks, want only the ordinary one", tt.name, len(got))
		}
	}
}

func TestWhatGitTookAwayIsStillReadAndComesBack(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "kept before the reset")
	a.say(2, "never committed")
	file := a.file(a.id())
	whole := readFile(t, file)
	for _, back := range []string{"Restore", "a change"} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		before := tree(t, a.root)
		if v := a.view(); v.Missing() != 2 || a.words(1) != "kept before the reset" || a.words(2) != "never committed" {
			t.Fatalf("after the file was taken away: %d missing, reads %q and %q", v.Missing(), a.words(1), a.words(2))
		}
		if diff := changedPaths(before, tree(t, a.root)); diff != "" {
			t.Fatalf("reading wrote %s", diff)
		}
		if back == "a change" {
			a.say(1, "edited after the reset")
			if got := len(sealedline.Lines(readFile(t, file))); got != 2 {
				t.Fatalf("a change after the reset left %d lines in the file, want both marks", got)
			}
			continue
		}
		for range 2 { // the second finds nothing to restore
			if _, err := a.m.Restore(t.Context()); err != nil {
				t.Fatal(err)
			}
			if a.view().Missing() != 0 || !bytes.Equal(readFile(t, file), whole) {
				t.Fatalf("after Restore %d are missing and the file is %q", a.view().Missing(), readFile(t, file))
			}
		}
	}
}

// TestAMachineThatLostItsLastWritesReplacesNoLineOfAnother takes the ledger and
// the machine file of A back to an earlier day, so that A counts from an earlier
// rev than B has read. Without the process in a line's name, A's next line would
// look like one B had read.
func TestAMachineThatLostItsLastWritesReplacesNoLineOfAnother(t *testing.T) {
	t.Parallel()
	for _, restarted := range []bool{true, false} {
		a, b := newClone(t, "A"), newClone(t, "B")
		a.say(1, "one")
		oldFile, oldLedger := readFile(t, a.file(a.id())), a.ledgerBytes()
		a.say(1, "two")
		a.say(1, "three")
		pull(a, b)
		b.say(1, "B's edit")
		if err := os.WriteFile(a.dir.Join("ledger.jsonl"), oldLedger, 0o600); err != nil {
			t.Fatal(err)
		}
		a.receive(a.id(), oldFile)
		if restarted {
			a.restart()
		}
		a.say(1, "A after all that")
		pull(a, b)
		pull(b, a)
		for _, c := range []*clone{a, b} {
			if got := c.words(1); !strings.Contains(got, "A after all that") || !strings.Contains(got, "B's edit") {
				t.Errorf("restarted %t: %s reads %q: one machine's edit was taken as replaced", restarted, c.name, got)
			}
		}
	}
}

func TestTheCounterDoesNotDependOnTheClock(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	last := a.say(1, "one").Rev
	a.clock.ms -= 3_600_000
	a.restart()
	if err := a.m.ledger.Compact(t.Context()); err != nil {
		t.Fatal(err)
	}
	if rev := a.say(1, "after the clock went back").Rev; rev <= last || a.words(1) != "after the clock went back" {
		t.Errorf("rev %d after %d, and the mark reads %q", rev, last, a.words(1))
	}
}

// TestTheCounterStaysAboveWhatWasLost takes away every line A wrote, from the
// ledger and the vault, and leaves one trace of how far A had counted.
func TestTheCounterStaysAboveWhatWasLost(t *testing.T) {
	t.Parallel()
	forget := func(a *clone) {
		var kept []byte
		for _, l := range sealedline.Lines(a.ledgerBytes()) {
			if !bytes.Contains(l, []byte(`"kind":"mark"`)) {
				kept = append(append(kept, l...), '\n')
			}
		}
		if err := errors.Join(os.WriteFile(a.dir.Join("ledger.jsonl"), kept, 0o600), os.Remove(a.file(a.id()))); err != nil {
			t.Fatal(err)
		}
		a.restart()
	}

	a, b := newClone(t, "A"), newClone(t, "B")
	a.say(1, "one")
	last := a.say(1, "two").Rev
	pull(a, b)
	b.say(1, "B read two")
	forget(a)
	pull(b, a)
	if got := a.say(1, "A again").Rev; got <= last || a.words(1) != "A again" {
		t.Errorf("rev %d after B read rev %d, and the mark reads %q; want A's new words alone", got, last, a.words(1))
	}

	c := newClone(t, "C")
	c.say(1, "one")
	c.receive(c.id(), append(readFile(t, c.file(c.id())), "an agent's note\n"...))
	last = c.say(2, "two").Rev // records the agent's line first
	forget(c)
	if got := c.say(1, "again").Rev; got <= last {
		t.Errorf("rev %d is not above %d, though the ledger still has an event of that number", got, last)
	}
}

func TestADeletionAfterARestartCoversTheLineOfTheProcessBefore(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "written by the first process")
	old := readFile(t, a.file(a.id()))
	a.restart()
	a.say(1, "written by the second process")
	a.delete(1)
	a.receive(a.id(), old)
	a.restart()
	if got := a.words(1); got != "deleted:written by the second process" {
		t.Errorf("after the old file came back the mark reads %q, want it deleted and no conflict", got)
	}
}

func TestAChangeIsRefusedForAStalePageAndOnlyThen(t *testing.T) {
	t.Parallel()
	a, b := newClone(t, "A"), newClone(t, "B")
	page := a.say(1, "one").Seen
	pull(a, b)
	a.say(1, "two")
	b.say(1, "B's words")
	pull(b, a)
	m := thought(1, "from the old page")
	if _, err := a.m.Put(t.Context(), &m, nil, nil); !errors.Is(err, ErrNoBase) {
		t.Fatalf("Put of a mark that exists with no base = %v, want ErrNoBase", err)
	}
	_, err := a.m.Put(t.Context(), &m, page, nil)
	stale, isStale := errors.AsType[*StaleError](err)
	if !errors.Is(err, ErrStale) || !isStale {
		t.Fatalf("Put on an old page = %v, want a StaleError", err)
	}
	if got := a.words(1); got != "B's words | two" {
		t.Fatalf("a refused change wrote: the mark reads %q", got)
	}
	// The answer covers A's own lines and not B's, which the page never showed.
	if _, err = a.m.Put(t.Context(), &m, stale.Seen, nil); err != nil {
		t.Fatalf("Put on what the StaleError said = %v", err)
	}
	if got := a.words(1); !strings.Contains(got, "from the old page") || !strings.Contains(got, "B's words") {
		t.Errorf("the mark reads %q, want B's words kept beside", got)
	}
}

func TestTheSendsOfOneEdit(t *testing.T) {
	t.Parallel()
	a, b := newClone(t, "A"), newClone(t, "B")
	base := a.say(1, "start").Seen
	pull(a, b)
	b.say(1, "B's words")
	pull(b, a) // a pull brings it in while the page is open
	for _, send := range []struct {
		body, page string
		seq        uint64
		want       error
	}{
		{"first send", "page 1", 1, nil},
		{"second send", "page 1", 2, nil},
		{"first send", "page 1", 1, ErrSuperseded},
		{"another page", "page 2", 1, ErrStale},
	} {
		a.clock.tick()
		if _, err := a.m.Put(t.Context(), new(thought(1, send.body)), base, &Edit{ID: send.page, Seq: send.seq}); !errors.Is(err, send.want) {
			t.Fatalf("%s, send %d = %v, want %v", send.page, send.seq, err, send.want)
		}
	}
	if got := a.words(1); got != "second send | B's words" {
		t.Errorf("the mark reads %q, want the last send, and B's words the page had not read", got)
	}
}

func TestAPageCannotClaimToHaveReadALineThatIsNotThereYet(t *testing.T) {
	t.Parallel()
	a, b := newClone(t, "A"), newClone(t, "B")
	a.say(1, "first")
	pull(a, b)
	forged := b.entry(mid(1)).Seen
	for w := range forged {
		forged[w] += 1000
	}
	b.put(thought(1, "B's words"), forged)
	a.say(1, "A's later words")
	pull(a, b)
	pull(b, a)
	for _, c := range []*clone{a, b} {
		if got := c.words(1); got != "A's later words | B's words" {
			t.Errorf("%s reads %q: a claim to have read the future replaced a line", c.name, got)
		}
	}
}

func TestAddKeepsOneMarkOfOnePlace(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	var wg sync.WaitGroup
	for n := 1; n <= 8; n++ {
		wg.Go(func() {
			m := highlight(n, "same passage")
			if _, err := crowded(func() (Outcome, error) { return a.m.Add(t.Context(), &m, open) }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	kept := a.view().Entries(open)
	if len(kept) != 1 {
		t.Fatalf("%d marks after 8 Adds of one place, want 1", len(kept))
	}
	before, ledger := tree(t, a.root), string(a.ledgerBytes())
	m := highlight(9, "same passage")
	if out, err := a.m.Add(t.Context(), &m, open); err != nil || out.Written || out.Mark.ID != kept[0].Mark().ID {
		t.Errorf("Add of a mark that is there = %+v, %v; want it and no write", out, err)
	}
	if diff := changedPaths(before, tree(t, a.root)); diff != "" || string(a.ledgerBytes()) != ledger {
		t.Errorf("an Add that found the mark wrote %q or the ledger", diff)
	}
}
