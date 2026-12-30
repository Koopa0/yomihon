package machinemarks

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

// An Add of a mark that is there writes nothing and answers the one that is.
func TestAddOfAMarkThatIsThereWritesNothing(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	first := highlight(1, "dead tuples")
	out, err := a.m.Add(t.Context(), &first, open)
	if err != nil || !out.Written {
		t.Fatalf("first Add = %+v, %v", out, err)
	}
	before := tree(t, a.root)
	ledger := string(a.ledgerBytes())
	again := highlight(2, "dead tuples")
	out, err = a.m.Add(t.Context(), &again, open)
	if err != nil || out.Written || out.Mark.ID != mid(1) {
		t.Fatalf("second Add = %+v, %v; want the first mark and no write", out, err)
	}
	if diff := changedPaths(before, tree(t, a.root)); diff != "" || string(a.ledgerBytes()) != ledger {
		t.Fatalf("an Add that found the mark wrote %q", diff)
	}
	if got := len(a.view().Entries(open)); got != 1 {
		t.Fatalf("%d marks, want 1", got)
	}
}

// Two Adds of one highlight at once keep one: the look and the write are one
// step under the lock.
func TestAddsAtOnceKeepOne(t *testing.T) {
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
	if got := len(a.view().Entries(open)); got != 1 {
		t.Fatalf("%d marks after 8 Adds of one place, want 1", got)
	}
}

func TestAddRefusesAnIDThatIsTaken(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "words")
	m := highlight(1, "other")
	if _, err := a.m.Add(t.Context(), &m, open); !errors.Is(err, ErrInvalidMark) {
		t.Fatalf("Add with a taken id = %v, want ErrInvalidMark", err)
	}
}

// A page that is told it is stale is told what it may write on top of, and that
// is what it had read and this machine's own lines it had not: a line of another
// computer that came in since is not covered by it, so that writing the answer
// back does not hide words the page was never shown.
func TestStaleSeenDoesNotCoverALineOfAnotherComputerThePageNeverRead(t *testing.T) {
	t.Parallel()
	a, b := newClone(t, "A"), newClone(t, "B")
	a.say(1, "first")
	pull(a, b)
	page := a.entry(mid(1)).Seen // the page, drawn on A
	a.put(thought(1, "A edits in another tab"), page)
	b.say(1, "B's words, read A's first")
	pull(b, a)

	m := thought(1, "from the stale page")
	_, err := a.m.Put(t.Context(), &m, page, nil)
	stale, ok := errors.AsType[*StaleError](err)
	if !ok {
		t.Fatalf("Put on an old page = %v, want a StaleError", err)
	}
	for writer := range stale.Seen {
		if strings.HasPrefix(writer, b.id()+"/") {
			t.Fatalf("the stale answer covers B's line, which the page never read: %v", stale.Seen)
		}
	}
	if _, err = a.m.Put(t.Context(), &m, stale.Seen, nil); err != nil {
		t.Fatalf("writing on top of the stale answer: %v", err)
	}
	got := a.words(1)
	if !strings.Contains(got, "from the stale page") || !strings.Contains(got, "B's words, read A's first") || len(a.entry(mid(1)).Values) < 2 {
		t.Fatalf("after use my words the mark reads %q, want B's words kept beside as a conflict", got)
	}
}
