package machinemarks

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/ledger"
)

func everywhere(string) bool { return true }

// adopt is an adoption by c of what is kept for earlier, which stands for this
// computer's directory of the path the vault had before.
func (c *clone) adopt(earlier *clone, admit func(string) bool) error {
	c.t.Helper()
	events, _, err := ledger.Open(earlier.dir, slog.New(slog.DiscardHandler)).Events()
	if err != nil {
		c.t.Fatal(err)
	}
	return c.m.Adopt(c.t.Context(), earlier.dir, events, admit)
}

// An adoption brings the marks of the earlier ledger that no machine has: one
// that is here and deleted stays deleted, one deleted there does not come, a
// mark in the same place as the reader's own is not taken for a second, the same
// words marked at another place of the section and another thought about it are
// marks of their own, and adopting again writes nothing.
func TestAdoptBringsOnlyWhatIsNew(t *testing.T) {
	t.Parallel()
	old, a := newClone(t, "old"), newClone(t, "A")
	old.say(1, "first")
	old.say(4, "arrived with an adoption")
	old.say(7, "deleted there")
	old.delete(7)
	old.put(highlight(6, "dead tuples"), nil)
	elsewhere := highlight(8, "dead tuples")
	elsewhere.Before, elsewhere.After = "Later, ", " are said again"
	old.put(elsewhere, nil)
	a.say(1, "first")
	a.say(9, "a thought about the same section")
	a.delete(1)
	a.put(highlight(5, "dead tuples"), nil)

	if err := a.adopt(old, everywhere); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]string{1: "deleted:first", 4: "arrived with an adoption", 6: "(none)", 7: "(none)", 8: ""} {
		if got := a.words(n); got != want {
			t.Errorf("mark %d reads %q after an adoption, want %q", n, got, want)
		}
	}
	if v := a.view(); v.Missing() != 0 {
		t.Errorf("%d marks are in the ledger and not in the vault", v.Missing())
	}
	ledgerBefore, vaultBefore := string(a.ledgerBytes()), tree(t, a.root)
	if err := a.adopt(old, everywhere); err != nil {
		t.Fatal(err)
	}
	if string(a.ledgerBytes()) != ledgerBefore || changedPaths(vaultBefore, tree(t, a.root)) != "" {
		t.Error("an adoption with nothing new wrote something")
	}
}

// Marks that would pass the limit are refused together, and nothing is recorded
// of them: a ledger that held them would put them in the vault at the next write.
func TestAdoptOfMoreThanTheLimitBringsNone(t *testing.T) {
	t.Parallel()
	old, a := newClone(t, "old"), newClone(t, "A")
	old.say(1, "one")
	old.say(2, "two")
	a.say(3, "here")
	a.m.maxLive = 2
	before := string(a.ledgerBytes())
	if err := a.adopt(old, everywhere); !errors.Is(err, ErrLimit) {
		t.Fatalf("Adopt = %v, want ErrLimit", err)
	}
	if string(a.ledgerBytes()) != before || a.words(1) != "(none)" {
		t.Errorf("a refused adoption recorded something: mark 1 reads %q", a.words(1))
	}
}

// A mark that was brought is this machine's own from then on: a change of it is
// made on top of what the page read, and the vault is written with the change.
func TestAMarkThatWasAdoptedIsChangedLikeAnyOther(t *testing.T) {
	t.Parallel()
	old, a := newClone(t, "old"), newClone(t, "A")
	old.say(1, "as it was there")
	if err := a.adopt(old, everywhere); err != nil {
		t.Fatal(err)
	}
	a.restart()
	a.say(1, "changed here")
	if v := a.view(); a.words(1) != "changed here" || v.Missing() != 0 {
		t.Errorf("mark 1 reads %q with %d missing, want the change alone and none missing", a.words(1), v.Missing())
	}
	if n := strings.Count(string(old.ledgerBytes()), "changed here"); n != 0 {
		t.Error("the change was written to the earlier ledger")
	}
}
