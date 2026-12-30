package machinemarks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The gate is asked of every value of every mark, ledger lines included, and a
// mark with one value the gate refuses is not given, nor said to be held.
func TestTheGateHoldsBackWhatTheLedgerHoldsToo(t *testing.T) {
	t.Parallel()
	a, b := newClone(t, "A"), newClone(t, "B")
	secret := thought(1, "an agent's note")
	secret.Path = "agent/secret.md"
	a.put(secret, nil)
	a.say(2, "an ordinary note")
	// git takes A's file away: both marks are now the ledger's alone.
	if err := os.Remove(filepath.Join(a.marksDir(), a.id()+".jsonl")); err != nil {
		t.Fatal(err)
	}
	notReserved := func(m *Mark) bool { return !strings.HasPrefix(m.Path, "agent/") }
	v := a.view()
	if v.Missing() != 2 {
		t.Fatalf("%d missing, want 2", v.Missing())
	}
	if got := v.Entries(notReserved); len(got) != 1 || got[0].Mark().ID != mid(2) {
		t.Fatalf("the gate let %d marks through, want only the ordinary one", len(got))
	}
	if _, ok := v.Entry(mid(1), notReserved); ok {
		t.Fatal("Entry gave a mark the gate refuses, from the ledger")
	}
	// A conflict of which one side is reserved is held back whole.
	b.say(3, "first")
	pull(b, a)
	a.say(3, "A's side")
	reserved := a.entry(mid(3)).Mark()
	reserved.Path, reserved.Body = "agent/x.md", "B's side, in a note an agent holds"
	b.clock.tick()
	if _, err := b.m.Put(t.Context(), &reserved, b.entry(mid(3)).Seen, nil); err != nil {
		t.Fatal(err)
	}
	pull(b, a)
	if len(a.entry(mid(3)).Values) < 2 {
		t.Fatal("no conflict was made")
	}
	if _, ok := a.view().Entry(mid(3), notReserved); ok {
		t.Fatal("a conflict with a value the gate refuses was given")
	}
	for _, e := range a.view().Entries(notReserved) {
		if e.Mark().ID == mid(3) {
			t.Fatal("Entries gave a conflict with a value the gate refuses")
		}
	}
	// The same with the refused value the older one, shown after the first: the
	// gate is asked of every value, not of the one that counts.
	b.say(4, "first")
	pull(b, a)
	a.view()
	older := b.entry(mid(4)).Mark()
	older.Path, older.Body = "agent/y.md", "B's older side, in a note an agent holds"
	b.clock.tick()
	if _, err := b.m.Put(t.Context(), &older, b.entry(mid(4)).Seen, nil); err != nil {
		t.Fatal(err)
	}
	a.say(4, "A's newer side")
	pull(b, a)
	if e := a.entry(mid(4)); len(e.Values) < 2 || e.Mark().Body != "A's newer side" {
		t.Fatalf("mark 4 is %+v, want a conflict that shows A's newer side first", e.Values)
	}
	if _, ok := a.view().Entry(mid(4), notReserved); ok {
		t.Fatal("Entry gave a conflict whose second value the gate refuses")
	}
	for _, e := range a.view().Entries(notReserved) {
		if e.Mark().ID == mid(4) {
			t.Fatal("Entries gave a conflict whose second value the gate refuses")
		}
	}
	// No gate is a mistake, not everything.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("Entries(nil) did not refuse")
			}
		}()
		v.Entries(nil)
	}()
}
