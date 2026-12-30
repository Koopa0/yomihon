package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/sealedline"
)

func vaultDir(t *testing.T) confdir.Dir {
	t.Helper()
	dir, err := confdir.VaultDir(confdir.At(t.TempDir()), "/vaults/notes")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func open(dir confdir.Dir) *Ledger { return Open(dir, slog.New(slog.DiscardHandler)) }

func markEvent(process, id, body string) *Event {
	return &Event{Kind: KindMark, Machine: "aaaaaaaa", Process: process, Mark: id, Content: []byte(body)}
}

func record(t *testing.T, l *Ledger, events ...*Event) uint64 {
	t.Helper()
	seq, err := l.Record(t.Context(), events...)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	return seq
}

func compact(t *testing.T, l *Ledger) {
	t.Helper()
	if err := l.Compact(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// wantReads holds what l reads: its lines, each as its seq, its mark and its
// words, and how many it says were changed.
func wantReads(t *testing.T, l *Ledger, changed int, want ...string) {
	t.Helper()
	events, gotChanged, err := l.Events()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := range events {
		got = append(got, fmt.Sprintf("%d %s %s", events[i].Seq, events[i].Mark, events[i].Content))
	}
	if diff := cmp.Diff(want, got); diff != "" || gotChanged != changed {
		t.Errorf("the ledger says %d lines were changed, want %d, and reads (-want +got):\n%s", gotChanged, changed, diff)
	}
}

func fileOf(t *testing.T, dir confdir.Dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(dir.Join(name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, dir confdir.Dir, name string, data []byte) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(dir.Path(), 0o700), os.WriteFile(dir.Join(name), data, 0o600)); err != nil {
		t.Fatal(err)
	}
}

// change replaces old with now in the ledger's file, as a hand would.
func change(t *testing.T, dir confdir.Dir, old, now string) {
	t.Helper()
	data := fileOf(t, dir, fileName)
	if !bytes.Contains(data, []byte(old)) {
		t.Fatalf("the ledger does not hold %q", old)
	}
	writeFile(t, dir, fileName, bytes.Replace(data, []byte(old), []byte(now), 1))
}

// TestALineTakesASeqNoLineEverSaid: a rev is made of it, and a rev used twice
// would hide a line of marks.
func TestALineTakesASeqNoLineEverSaid(t *testing.T) {
	t.Parallel()
	dir := vaultDir(t)
	l := open(dir)
	if seq := record(t, l, markEvent("s", "m1", "one"), markEvent("s", "m2", "two")); seq != 2 {
		t.Fatalf("two lines took a last seq of %d, want 2", seq)
	}
	for want, before := range []func(){
		3: func() {},
		4: func() { l = open(dir) },
		5: func() { compact(t, l) },
		6: func() { change(t, dir, "edit 5", "EDIT 5") },
		7: func() { change(t, dir, "edit 6", "EDIT 6"); compact(t, l); l = open(dir) },
	} {
		if before == nil {
			continue
		}
		before()
		if seq := record(t, l, markEvent("s", "m1", fmt.Sprintf("edit %d", want))); seq != uint64(want) { // #nosec G115 -- a small index
			t.Fatalf("the line took seq %d, want %d", seq, want)
		}
	}
	wantReads(t, l, 2, "2 m2 two", "4 m1 edit 4", "7 m1 edit 7")

	top := vaultDir(t)
	writeFile(t, top, fileName, []byte(`{"seq":18446744073709551615,"t":0,"kind":"x","h":"0000000000000000"}`+"\n"))
	if seq := record(t, open(top), markEvent("s", "m1", "x")); seq == 0 {
		t.Error("after a changed line that says the last seq there is, the next took none")
	}
}

func TestALineCutShortIsReadPastAndTheNextBeginsOnItsOwn(t *testing.T) {
	t.Parallel()
	third := encode(&Event{Seq: 3, Kind: KindMark, Mark: "m3", Content: []byte("three")})
	for _, tt := range []struct {
		at   int
		next uint64
	}{{8, 3}, {9, 4}, {len(third) - 1, 4}, {len(third), 4}} {
		dir := vaultDir(t)
		l := open(dir)
		record(t, l, markEvent("s", "m1", "one"), markEvent("s", "m2", "two"))
		writeFile(t, dir, fileName, append(fileOf(t, dir, fileName), third[:tt.at]...))
		want := []string{"1 m1 one", "2 m2 two"}
		if tt.at == len(third) { // it lost only its newline
			want = append(want, "3 m3 three")
		}
		wantReads(t, l, 0, want...)
		if seq := record(t, l, markEvent("s", "m4", "four")); seq != tt.next {
			t.Errorf("the line after one cut at %d took seq %d, want %d", tt.at, seq, tt.next)
		}
		want = append(want, fmt.Sprintf("%d m4 four", tt.next))
		wantReads(t, open(dir), 0, want...)
		compact(t, l)
		if lines := sealedline.Lines(fileOf(t, dir, fileName)); len(lines) != 4 || !bytes.Equal(lines[2], third[:tt.at]) {
			t.Errorf("cut at %d: a compaction did not keep the cut line where it was: %q", tt.at, lines)
		}
		wantReads(t, l, 0, want...)
	}
}

func TestAChangedLineIsCountedOnceNeverReadAndMovedOut(t *testing.T) {
	t.Parallel()
	dir := vaultDir(t)
	l := open(dir)
	record(t, l, markEvent("s", "m1", "one"), markEvent("s", "m2", "the reader's words"), markEvent("s", "m3", "three"))
	change(t, dir, "the reader's", "THE reader's")
	line := append(bytes.Clone(sealedline.Lines(fileOf(t, dir, fileName))[1]), '\n')
	wantReads(t, l, 1, "1 m1 one", "3 m3 three")
	// A crash may stop the move after a part of the line, or before the ledger is
	// written without it.
	for _, moved := range [][]byte{line[:len(line)/2], line} {
		writeFile(t, dir, damagedName, moved)
		wantReads(t, l, 1, "1 m1 one", "3 m3 three")
	}
	for range 2 {
		compact(t, l)
		if bytes.Contains(fileOf(t, dir, fileName), line) || !bytes.Equal(fileOf(t, dir, damagedName), line) {
			t.Error("the changed line was not moved out of the ledger, once and byte for byte")
		}
		wantReads(t, l, 1, "1 m1 one", "3 m3 three")
	}
}

func TestCompactionKeepsEveryLiveLine(t *testing.T) {
	t.Parallel()
	dir := vaultDir(t)
	l := open(dir)
	other := markEvent("s9", "m1", "of another id of this machine")
	other.Machine = "bbbbbbbb"
	record(t, l,
		&Event{Kind: "header", ID: "aaaaaaaa", Process: "s1"},
		markEvent("s1", "m1", "one"),
		markEvent("s2", "m1", "two"), // the one line of s2
		other,
		&Event{Kind: "marks-replaced", Content: []byte{0xc3, 0x28, 'x'}},
		markEvent("s1", "m1", "three"),
	)
	later, err := sealedline.Seal(map[string]any{"seq": 7, "kind": "of a later version", "later": []int{1}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, fileName, append(fileOf(t, dir, fileName), append(later, '\n')...))
	before := sealedline.Lines(fileOf(t, dir, fileName))
	for range 2 { // a second finds nothing to drop
		compact(t, l)
		after := sealedline.Lines(fileOf(t, dir, fileName))
		if len(after) != 6 {
			t.Fatalf("the compaction kept %d lines, want 6: %q", len(after), after)
		}
		if e, v := decode(after[1]); v != whole || e.Kind != KindProcess || e.Seq != 3 || e.ID != "aaaaaaaa" || e.Process != "s2" {
			t.Errorf("in the place of s2's only line stands %+v, want that s2 was a process of this machine", e)
		}
		if want := slices.Delete(slices.Clone(before), 1, 3); !slices.EqualFunc(slices.Delete(after, 1, 2), want, bytes.Equal) {
			t.Errorf("the compaction kept\n%q\nwant byte for byte\n%q", after, want)
		}
	}
}

func TestCompactionRunsOnlyWhenItLeavesHalf(t *testing.T) {
	t.Parallel()
	const compactAt = 4 << 10
	for _, edits := range []int{1, 200} {
		dir := vaultDir(t)
		record(t, open(dir), markEvent("s", "m0", "first"))
		first, err := os.Stat(dir.Join(fileName))
		if err != nil {
			t.Fatal(err)
		}
		for i := range 200 {
			l := open(dir) // a process for each, as the command line is
			l.compactAt = compactAt
			record(t, l, markEvent("s", fmt.Sprintf("m%d", i/edits), strings.Repeat("x", 200)))
		}
		last, err := os.Stat(dir.Join(fileName))
		if err != nil {
			t.Fatal(err)
		}
		if edits == 1 && !os.SameFile(first, last) {
			t.Error("a ledger whose every line is live was rewritten")
		}
		// The size alone says this one was: a file system gives a new file the
		// identity of one just replaced.
		if edits > 1 && last.Size() > 2*compactAt {
			t.Errorf("200 lines of one mark take %d bytes in the end, want at most %d", last.Size(), 2*compactAt)
		}
	}
}

func TestACompactionThatCannotRunDoesNotFailTheRecord(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a directory's mode does not stop this user")
	}
	dir := vaultDir(t)
	var log bytes.Buffer
	l := Open(dir, slog.New(slog.NewTextHandler(&log, nil)))
	l.compactAt = 2 << 10
	record(t, l, markEvent("s", "m0", "first"))
	if err := os.Chmod(dir.Path(), 0o500); err != nil { // #nosec G302 -- the test's own temporary directory
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir.Path(), 0o700); err != nil { // #nosec G302 -- so that it can be removed
			t.Error(err)
		}
	})
	for range 40 {
		record(t, l, markEvent("s", "m1", strings.Repeat("z", 200)))
	}
	if n := strings.Count(log.String(), `msg="compact the ledger"`); n < 2 || n > 3 {
		t.Errorf("40 records warned %d times, want two or three: tried again only once the ledger doubled", n)
	}
	if events, _, err := l.Events(); err != nil || len(events) != 41 {
		t.Errorf("the ledger holds %d lines, %v; want all 41", len(events), err)
	}
}

func TestALedgerSeesWhatAnotherWriterDid(t *testing.T) {
	t.Parallel()
	dir := vaultDir(t)
	mine, theirs := open(dir), open(dir)
	record(t, mine, markEvent("s", "m1", "mine"))
	record(t, mine, markEvent("s", "m1", "mine again"))
	record(t, theirs, markEvent("t", "m2", "theirs"))
	wantReads(t, mine, 0, "1 m1 mine", "2 m1 mine again", "3 m2 theirs")
	compact(t, theirs)
	wantReads(t, mine, 0, "2 m1 mine again", "3 m2 theirs")
	change(t, dir, "theirs", "THEIRS") // in place: the same file, as long as before
	wantReads(t, mine, 1, "2 m1 mine again")
}

func TestCarryBringsTheEarlierLedgerOnlyIntoOneThatHasNone(t *testing.T) {
	t.Parallel()
	from, to, own := vaultDir(t), vaultDir(t), vaultDir(t)
	earlier := open(from)
	record(t, earlier, markEvent("s", "m1", "kept there"), markEvent("s", "m2", "changed there"))
	change(t, from, "changed there", "CHANGED there")
	compact(t, earlier)
	record(t, earlier, markEvent("s", "m3", "after"))
	ledger, damaged := fileOf(t, from, fileName), fileOf(t, from, damagedName)

	writeFile(t, to, damagedName, damaged) // as a carry that was stopped leaves it
	l := open(to)
	for _, want := range []bool{true, false} {
		if carried, err := l.Carry(t.Context(), from); err != nil || carried != want {
			t.Fatalf("Carry = %t, %v; want %t", carried, err, want)
		}
		if !bytes.Equal(fileOf(t, to, fileName), ledger) || !bytes.Equal(fileOf(t, to, damagedName), damaged) {
			t.Error("the carried ledger is not the earlier one byte for byte")
		}
	}
	if seq := record(t, l, markEvent("s2", "m1", "here")); seq != 4 {
		t.Errorf("the first line after the carry took seq %d, want 4", seq)
	}
	if !bytes.Equal(fileOf(t, from, fileName), ledger) || !bytes.Equal(fileOf(t, from, damagedName), damaged) {
		t.Error("Carry changed the earlier ledger")
	}

	o := open(own)
	record(t, o, markEvent("s", "m1", "mine"))
	for _, earlier := range []confdir.Dir{from, vaultDir(t)} {
		if carried, err := o.Carry(t.Context(), earlier); err != nil || carried {
			t.Errorf("Carry into a ledger with lines of its own, or from none = %t, %v; want false, nil", carried, err)
		}
	}
	wantReads(t, o, 0, "1 m1 mine")
}

func TestALineThatCouldNotBeReadBackIsRefused(t *testing.T) {
	t.Parallel()
	dir := vaultDir(t)
	l := open(dir)
	for name, bad := range map[string]*Event{
		"no kind":           {},
		"a mark of no mark": {Kind: KindMark},
		"not UTF-8":         {Kind: KindMark, Mark: "m1", Machine: "a\xff"},
		"too long":          {Kind: "marks-replaced", Content: bytes.Repeat([]byte("x"), maxLineBytes)},
	} {
		if _, err := l.Record(t.Context(), markEvent("s", "m1", "fine"), bad); err == nil {
			t.Errorf("%s: Record = nil, want an error", name)
		}
	}
	wantReads(t, l, 0)
}

// recordCrowded records e however long another holds the ledger's lock: past
// confdir.LockWait Record says so and has written nothing.
func recordCrowded(l *Ledger, e *Event) (uint64, error) {
	for {
		seq, err := l.Record(context.Background(), e)
		if !errors.Is(err, confdir.ErrLocked) {
			return seq, err
		}
	}
}
