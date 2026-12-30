package machinemarks_test

import (
	"bytes"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
)

var day = time.Date(2026, 3, 1, 9, 0, 0, 1, time.UTC)

func thought(change func(*machinemarks.Mark)) *machinemarks.Mark {
	m := &machinemarks.Mark{
		ID: strings.Repeat("a", 32), Kind: machinemarks.Thought, Path: "Notes/A.md", Anchor: "first",
		Quote: "some words", Before: "before ", After: " after", Body: "what I think <b>&\n二行", At: day,
	}
	if change != nil {
		change(m)
	}
	return m
}

func line(t *testing.T, m *machinemarks.Mark, at time.Time, machine string) machinemarks.Line {
	t.Helper()
	l, err := machinemarks.NewLine(m, at, &machinemarks.Edit{ID: "sitting", Seq: 3}, machine)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// The line is what stays on disk for good, so its bytes are written out here.
func TestALineIsReadBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	written := line(t, thought(nil), day.Add(time.Hour), "0000000a")
	const want = `{"v":1,"at":"2026-03-01T10:00:00.000000001Z","id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","kind":"thought","path":"Notes/A.md","anchor":"first",` +
		`"quote":"some words","before":"before ","after":" after","body":"what I think <b>&\n二行","made":"2026-03-01T09:00:00.000000001Z","edit":{"id":"sitting","seq":3}}`
	if string(written.Raw) != want {
		t.Errorf("the line is\n%s\nwant\n%s", written.Raw, want)
	}
	read, err := machinemarks.Decode(written.Raw, "0000000a")
	if err != nil || read.Mark != written.Mark || *read.Edit != *written.Edit || read.Seen() != written.Seen() {
		t.Errorf("Decode = %+v, %v; want %+v", read, err, written)
	}
}

func TestWhatALineMayNotHoldIsRefusedWrittenAndRead(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*machinemarks.Mark){
		"no id":                    func(m *machinemarks.Mark) { m.ID = "" },
		"an id in capitals":        func(m *machinemarks.Mark) { m.ID = strings.Repeat("A", 32) },
		"an unknown kind":          func(m *machinemarks.Mark) { m.Kind = "scribble" },
		"a path out of the vault":  func(m *machinemarks.Mark) { m.Path = "../a.md" },
		"an anchor with a space":   func(m *machinemarks.Mark) { m.Anchor = "a b" },
		"an anchor that is long":   func(m *machinemarks.Mark) { m.Anchor = strings.Repeat("a", 257) },
		"words around nothing":     func(m *machinemarks.Mark) { m.Quote = "" },
		"a quote that is long":     func(m *machinemarks.Mark) { m.Quote = strings.Repeat("a", 8<<10+1) },
		"words after that is long": func(m *machinemarks.Mark) { m.After = strings.Repeat("a", 513) },
		"a body that is long":      func(m *machinemarks.Mark) { m.Body = strings.Repeat("a", 32<<10+1) },
		"a body with a zero byte":  func(m *machinemarks.Mark) { m.Body = "a\x00" },
		"a thought of nothing":     func(m *machinemarks.Mark) { m.Body = "" },
		"a highlight with words":   func(m *machinemarks.Mark) { m.Kind = machinemarks.Highlight },
		"an identity that is not":  func(m *machinemarks.Mark) { m.Identity = "abc" },
		"made at no time":          func(m *machinemarks.Mark) { m.At = time.Time{} },
	} {
		if _, err := machinemarks.NewLine(thought(change), day, nil, "0000000a"); !errors.Is(err, machinemarks.ErrInvalid) {
			t.Errorf("a mark with %s: %v, want ErrInvalid", name, err)
		}
	}
	if _, err := machinemarks.NewLine(thought(func(m *machinemarks.Mark) { m.Body, m.Deleted = "", true }), day, nil, ""); err != nil {
		t.Errorf("a deleted thought of no words: %v, want it kept", err)
	}
	whole := string(line(t, thought(nil), day, "").Raw)
	for name, raw := range map[string]string{
		"cut short":              whole[:len(whole)-9],
		"a later format":         strings.Replace(whole, `"v":1`, `"v":2`, 1),
		"no time":                strings.Replace(whole, `"at":"2026-03-01T09:00:00.000000001Z"`, `"at":""`, 1),
		"a time at the end":      strings.Replace(whole, `"at":"2026`, `"at":"9999`, 1),
		"an edit with no id":     strings.Replace(whole, `"edit":{"id":"sitting"`, `"edit":{"id":""`, 1),
		"a path out of the page": strings.Replace(whole, "Notes/A.md", "/etc/passwd", 1),
	} {
		if raw == whole {
			t.Fatalf("%s: the line was not changed", name)
		}
		if _, err := machinemarks.Decode([]byte(raw), ""); err == nil {
			t.Errorf("a line with %s was read", name)
		}
	}
}

func TestTheNewestLineCounts(t *testing.T) {
	t.Parallel()
	deleted := func(m *machinemarks.Mark) { m.Deleted = true }
	for name, tt := range map[string]struct{ counts, other machinemarks.Line }{
		"the later":                       {line(t, thought(nil), day.Add(1), "0000000a"), line(t, thought(nil), day, "0000000b")},
		"the later, though it deletes":    {line(t, thought(deleted), day.Add(1), "0000000a"), line(t, thought(nil), day, "0000000b")},
		"on a tie the one that is there":  {line(t, thought(nil), day, "0000000a"), line(t, thought(deleted), day, "0000000b")},
		"then the one of the larger name": {line(t, thought(nil), day, "0000000b"), line(t, thought(nil), day, "0000000a")},
	} {
		if machinemarks.Compare(&tt.counts, &tt.other) <= 0 || machinemarks.Compare(&tt.other, &tt.counts) >= 0 {
			t.Errorf("%s does not count over the other", name)
		}
	}
	if now := day.Add(time.Hour); !machinemarks.Next(now, day).Equal(now) || !machinemarks.Next(day, now).After(now) || !machinemarks.Next(day, day).After(day) {
		t.Error("Next is not later than the newest and as near to now as it can be")
	}
}

func TestLinesReadsPastWhatGitLeaves(t *testing.T) {
	t.Parallel()
	const file = "one\r\n<<<<<<< HEAD\ntwo\n||||||| base\n\n=======\nthree\n>>>>>>> other branch\nfour"
	var got []string
	for number, raw := range machinemarks.Lines([]byte(file)) {
		got = append(got, string(raw)+"@"+strconv.Itoa(number))
	}
	if want := []string{"one@1", "two@3", "three@7", "four@9"}; !slices.Equal(got, want) {
		t.Errorf("Lines = %q, want %q", got, want)
	}
}

// Whatever a line of another computer holds, reading it does no more than
// refuse it, and what is accepted is written back byte for byte.
func FuzzDecode(f *testing.F) {
	valid, err := machinemarks.NewLine(thought(nil), day, nil, "")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(valid.Raw)
	f.Add([]byte(`{"v":1,"at":"2026-03-01T09:00:00.000000001Z"}`))
	f.Add([]byte("<<<<<<< HEAD\n{\"v\":1}\n=======\r\n[]"))
	f.Fuzz(func(t *testing.T, data []byte) {
		kept := map[string]machinemarks.Line{}
		for _, raw := range machinemarks.Lines(data) {
			l, err := machinemarks.Decode(raw, "0000000a")
			if err != nil {
				continue
			}
			if l.Validate() != nil || !bytes.Equal(l.Raw, raw) {
				t.Fatalf("the line %q was read as %+v", raw, l)
			}
			if _, err := machinemarks.NewLine(&l.Mark, machinemarks.Next(day, l.Written), l.Edit, "0000000a"); err != nil {
				t.Fatalf("no line can be written after %q: %v", raw, err)
			}
			kept[l.ID] = l
		}
		read := 0
		for _, raw := range machinemarks.Lines(machinemarks.Encode(maps.Values(kept))) {
			if _, err := machinemarks.Decode(raw, "0000000a"); err != nil {
				t.Fatalf("a line that was written back is not read: %v", err)
			}
			read++
		}
		if read != len(kept) {
			t.Fatalf("%d lines were written back and %d are read", len(kept), read)
		}
	})
}
