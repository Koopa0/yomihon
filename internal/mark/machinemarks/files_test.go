package machinemarks

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinefile"
	"github.com/koopa0/yomihon/internal/mark/sealedline"
)

func TestAnUnreadableMachineFileHidesNoOtherMark(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(path string) error{
		"too long": func(path string) error {
			return os.WriteFile(path, bytes.Repeat([]byte("x"), machinefile.MaxFileBytes+1), 0o600)
		},
		"a folder": func(path string) error { return os.Mkdir(path, 0o750) },
		"a link":   func(path string) error { return os.Symlink("../../../courses/pg/vacuum.md", path) },
	} {
		a, b := newClone(t, "A"), newClone(t, "B")
		a.say(1, "from A")
		b.say(2, "from B")
		pull(b, a)
		if err := spoil(a.file("deadbeef")); err != nil {
			t.Logf("%s cannot be made here: %v", name, err)
			continue
		}
		a.say(3, "written beside it")
		if v := a.view(); v.Unreadable() != 1 || a.words(1) != "from A" || a.words(2) != "from B" || a.words(3) != "written beside it" {
			t.Errorf("%s: %d unreadable, reads %q, %q and %q", name, v.Unreadable(), a.words(1), a.words(2), a.words(3))
		}
	}
}

func TestThisMachinesOwnFileThatCannotBeReadIsNotWrittenOver(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "kept")
	own := a.file(a.id())
	if err := errors.Join(os.Remove(own), os.Mkdir(own, 0o750)); err != nil {
		t.Fatal(err)
	}
	before, ledger := tree(t, a.root), string(a.ledgerBytes())
	if v := a.view(); !v.OwnUnreadable() || v.Unreadable() != 0 || a.words(1) != "kept" {
		t.Errorf("own unreadable = %t, others = %d, and the mark reads %q; want the own file counted by itself and the mark read from the ledger", v.OwnUnreadable(), v.Unreadable(), a.words(1))
	}
	if _, err := a.m.Put(t.Context(), new(thought(2, "refused")), nil, nil); !errors.Is(err, ErrOwnFileUnreadable) {
		t.Errorf("Put = %v, want ErrOwnFileUnreadable", err)
	}
	if diff := changedPaths(before, tree(t, a.root)); diff != "" || string(a.ledgerBytes()) != ledger {
		t.Errorf("a refused write changed %q or the ledger", diff)
	}
}

func TestALineOfAnotherMachineThatIsNotWholeIsCountedAndNotRead(t *testing.T) {
	t.Parallel()
	outside := thought(2, "leaves the vault")
	outside.Path = "../outside.md"
	misshapen, err := (&markLine{Fmt: lineFormat, M: "22222222", Rev: 1, T: 1, Mark: outside}).encode()
	if err != nil {
		t.Fatal(err)
	}
	b := newClone(t, "B")
	b.say(2, "B's words")
	changed := bytes.Replace(readFile(t, b.file(b.id())), []byte("B's words"), []byte("B's edited"), 1)
	for name, line := range map[string][]byte{"changed since it was written": changed, "a mark out of shape": append(misshapen, '\n')} {
		a := newClone(t, "A")
		a.receive("22222222", line)
		if v := a.view(); v.Damaged() != 1 || a.words(2) != "(none)" {
			t.Errorf("%s: %d damaged, reads %q", name, v.Damaged(), a.words(2))
		}
	}
}

// TestWhatWasPutInThisMachinesFileIsKeptBeforeItIsReplaced: the next write puts
// the file back as the ledger has it, and what stood there first goes into the
// ledger, so that nothing is lost.
func TestWhatWasPutInThisMachinesFileIsKeptBeforeItIsReplaced(t *testing.T) {
	t.Parallel()
	a := newClone(t, "A")
	a.say(1, "first words")
	a.say(2, "second words")
	own := a.file(a.id())
	data := readFile(t, own)
	lines := sealedline.Lines(data)
	newer := []byte(`{"fmt":2,"m":"` + a.id() + `","something":"a later version wrote this"}`)
	put := bytes.Join([][]byte{
		lines[0], []byte("<<<<<<< HEAD"), lines[1], []byte("======="), bytes.Replace(lines[1], []byte("second"), []byte("SECOND"), 1), []byte(">>>>>>> agent"), newer, nil,
	}, []byte("\r\n"))
	a.receive(a.id(), put)
	if v := a.view(); v.DamagedOwn() != 1 || v.Missing() != 0 || v.Newer() != 1 || a.words(1) != "first words" || a.words(2) != "second words" {
		t.Fatalf("%d damaged, %d missing, %d newer, reads %q and %q", v.DamagedOwn(), v.Missing(), v.Newer(), a.words(1), a.words(2))
	}
	a.say(3, "a write over it")
	if kept := a.ledgerBytes(); !bytes.Contains(kept, []byte("SECOND words")) || !bytes.Contains(kept, []byte("<<<<<<<")) {
		t.Error("what was put in the file was not kept in the ledger")
	}
	now := readFile(t, own)
	for _, want := range [][]byte{lines[0], lines[1], newer} {
		if !bytes.Contains(now, append(want, '\n')) {
			t.Errorf("the file lost the line %s", want)
		}
	}
	if v := a.view(); bytes.ContainsAny(now, "<\r") || bytes.Contains(now, []byte("SECOND")) || v.DamagedOwn() != 0 || v.Missing() != 0 {
		t.Errorf("the file was not put back as it was: %s", now)
	}
	size := len(a.ledgerBytes())
	a.say(4, "a write over a file that was just written")
	if grew := len(a.ledgerBytes()) - size; grew > 2*len(data) {
		t.Errorf("the ledger grew by %d bytes for one mark: the file was kept again", grew)
	}
}

func TestConflictMarkersAreGitsLinesAndNoOthers(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]bool{
		"<<<<<<< HEAD": true, "||||||| base": true, "=======": true, ">>>>>>> theirs": true, "<<<<<<<<<<": true,
		`{"b":"<<<<<<< x"}`: false, "<<<<<< six": false, "<<<<<<<x": false, "======= text": false, "<<<<<<=": false, "": false,
	} {
		if got := conflictMarker([]byte(line)); got != want {
			t.Errorf("conflictMarker(%q) = %t, want %t", line, got, want)
		}
	}
}

func TestAWriteTheFileCannotHoldIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	outside := thought(1, "x")
	outside.Path = "../outside.md"
	for _, tt := range []struct {
		m    Mark
		want error
	}{{outside, ErrInvalidMark}, {thought(1, strings.Repeat(`"`, maxBodyBytes)), ErrLimit}} {
		a := newClone(t, "A")
		if _, err := a.m.Put(t.Context(), &tt.m, nil, nil); !errors.Is(err, tt.want) {
			t.Errorf("Put = %v, want %v", err, tt.want)
		}
		if _, err := os.Stat(filepath.Join(a.root, "reader-notes")); err == nil || bytes.Contains(a.ledgerBytes(), []byte(`"kind":"mark"`)) {
			t.Error("a refused write made the folders or a line of the ledger")
		}
	}
}

func TestTheCountsAreBoundsOfAWriteAndNotOfARead(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"marks", "lines"} {
		a := newClone(t, "A")
		for n := 1; n <= 3; n++ {
			a.say(n, "mark")
		}
		if name == "marks" {
			a.m.maxLive = 3
		} else {
			a.m.maxLines = 3
		}
		fourth := thought(4, "one too many")
		if _, err := a.m.Put(t.Context(), &fourth, nil, nil); !errors.Is(err, ErrLimit) || errors.Is(err, ErrTooMany) != (name == "marks") {
			t.Errorf("%s: the fourth mark = %v, want ErrLimit, and ErrTooMany for the marks", name, err)
		}
		if got := len(a.view().Entries(open)); got != 3 {
			t.Errorf("%s: reads %d marks, want 3", name, got)
		}
		a.say(1, "edited")
		a.delete(3)
		// A deletion makes room for a mark, and its line still takes one.
		if _, err := a.m.Put(t.Context(), &fourth, nil, nil); (err == nil) != (name == "marks") {
			t.Errorf("%s: a mark in the place of a deleted one = %v", name, err)
		}
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	for name, shape := range map[string]func(*Mark){
		"a thought":                               func(*Mark) {},
		"a question that says nothing":            func(m *Mark) { m.Kind, m.Body = Question, "" },
		"a highlight":                             func(m *Mark) { m.Kind, m.Body, m.Quote = Highlight, "", "q" },
		"a deleted highlight of nothing":          func(m *Mark) { m.Kind, m.Body, m.Deleted = Highlight, "", true },
		"a thought that keeps its resolution":     func(m *Mark) { m.Resolved = m.At },
		"an identity":                             func(m *Mark) { m.Identity = strings.Repeat("ab", 32) },
		"a path with an ideographic space":        func(m *Mark) { m.Path = "Notes/日本\u3000語.md" },
		"no anchor":                               func(m *Mark) { m.Anchor = "" },
		"an anchor with an ampersand and a caret": func(m *Mark) { m.Anchor = "^a&b" },
		"an anchor of the most bytes, in kanji":   func(m *Mark) { m.Anchor = strings.Repeat("漢", 85) + "a" },
	} {
		m := thought(1, "x")
		shape(&m)
		if err := m.Validate(); err != nil {
			t.Errorf("%s: Validate = %v, want nil", name, err)
		}
	}
	for name, shape := range map[string]func(*Mark){
		"an id in capitals":                 func(m *Mark) { m.ID = strings.Repeat("A", 32) },
		"a kind that is none":               func(m *Mark) { m.Kind = "idea" },
		"no time":                           func(m *Mark) { m.At = time.Time{} },
		"a highlight of nothing":            func(m *Mark) { m.Kind, m.Body = Highlight, "" },
		"a highlight with words of its own": func(m *Mark) { m.Kind, m.Quote = Highlight, "q" },
		"a thought that says nothing":       func(m *Mark) { m.Body = "" },
		"words around nothing":              func(m *Mark) { m.Before = "before" },
		"words that are not text":           func(m *Mark) { m.Body = "a\xffb" },
		"words with a NUL":                  func(m *Mark) { m.Body = "a\x00b" },
		"a quote too long":                  func(m *Mark) { m.Quote = strings.Repeat("q", 8<<10+1) },
		"words before too long":             func(m *Mark) { m.Quote, m.Before = "q", strings.Repeat("b", 513) },
		"words after too long":              func(m *Mark) { m.Quote, m.After = "q", strings.Repeat("b", 513) },
		"a body too long":                   func(m *Mark) { m.Body = strings.Repeat("b", 32<<10+1) },
		"an identity in capitals":           func(m *Mark) { m.Identity = strings.Repeat("AB", 32) },
		"no note":                           func(m *Mark) { m.Path = "" },
		"a path too long":                   func(m *Mark) { m.Path = strings.Repeat("a", 1025) },
		"a path that leaves the vault":      func(m *Mark) { m.Path = "../outside.md" },
		"a rooted path":                     func(m *Mark) { m.Path = "/etc/passwd" },
		"a path with a dot dot inside":      func(m *Mark) { m.Path = "a/../b.md" },
		"a path with an escape":             func(m *Mark) { m.Path = "a\x1b[2J.md" },
		"a path with a line separator":      func(m *Mark) { m.Path = "a\u2028b.md" },
		"a path that is not NFC":            func(m *Mark) { m.Path = "Cafe\u0301/notes.md" },
		"an anchor too long, in kanji":      func(m *Mark) { m.Anchor = strings.Repeat("漢", 86) },
		"an anchor that is not text":        func(m *Mark) { m.Anchor = "\xff" },
		"an anchor with DEL":                func(m *Mark) { m.Anchor = "a\x7fb" },
	} {
		m := thought(1, "x")
		shape(&m)
		if err := m.Validate(); !errors.Is(err, ErrInvalidMark) {
			t.Errorf("%s: Validate = %v, want ErrInvalidMark", name, err)
		}
	}
	for _, r := range "#?/\\\"'<> \t\n\x00\x1f" {
		if err := CheckAnchor("a" + string(r) + "b"); err == nil {
			t.Errorf("CheckAnchor accepted %U", r)
		}
	}
}
