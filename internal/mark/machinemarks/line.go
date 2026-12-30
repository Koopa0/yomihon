// Package machinemarks is the format of the reader's marks in the vault: one
// file of JSON lines for each computer, each line one mark. It reads and writes
// no file; package mark does that.
//
// The time a line was written, at, decides which of several lines of one mark
// counts: the newest. On a tie a mark that is there counts before a deleted one,
// and then the line in the file whose name is larger. A new line is always
// written later than the newest known one (see Next), so a change made after
// reading another counts over it whatever the clocks say.
package machinemarks

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"iter"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// format is the version of the line, which each line says. A line that says
// another is not read.
const format = 1

// timeLayout is how at is written: in UTC and always to the nanosecond, so that
// the time a page sends back is the very one it was sent.
const timeLayout = "2006-01-02T15:04:05.000000000Z"

// lastYear is the last year a line may say it was written in. A line from the
// end of time would leave no later moment for the change after it.
const lastYear = 9000

// Edit names one sitting of the reader's in the field of a mark, and which send
// of it a line holds, so that the last words a page sends as it closes are told
// from another page's change when an earlier send of them is still on its way.
type Edit struct {
	ID  string `json:"id"`
	Seq uint64 `json:"seq"`
}

// Before says e is an earlier send of the same edit as later. Either may be nil.
func (e *Edit) Before(later *Edit) bool {
	return e != nil && later != nil && e.ID == later.ID && e.Seq < later.Seq
}

// Line is one line of a machine file: a mark as the reader left it at one time.
type Line struct {
	Mark

	// Written is when the reader gave the mark this value.
	Written time.Time
	// Edit is the sitting it came from, nil where there was none.
	Edit *Edit
	// Machine is the id of the computer whose file the line is in.
	Machine string
	// Raw is the line's bytes without a newline. A line that is kept is written
	// back as it was read.
	Raw []byte
}

// document is a line as its JSON, in the order it is written.
type document struct {
	Version int    `json:"v"`
	Written string `json:"at"`
	Mark           //nolint:embeddedstructfieldcheck // the version and the time come first in a line

	Edit *Edit `json:"edit,omitempty"`
}

// NewLine is the line of m written at at in the file of machine. What is not a
// shape a machine file holds is refused with ErrInvalid.
func NewLine(m *Mark, at time.Time, edit *Edit, machine string) (Line, error) {
	line := Line{Mark: *m, Written: at.UTC().Round(0), Edit: edit, Machine: machine}
	if err := line.validate(); err != nil {
		return Line{}, err
	}
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document{Version: format, Written: line.Written.Format(timeLayout), Mark: *m, Edit: edit}); err != nil {
		return Line{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	line.Raw = bytes.TrimSuffix(raw.Bytes(), []byte("\n"))
	return line, nil
}

// Decode reads one line of the file of machine.
func Decode(raw []byte, machine string) (Line, error) {
	var d document
	if err := json.Unmarshal(raw, &d); err != nil {
		return Line{}, err
	}
	if d.Version != format {
		return Line{}, fmt.Errorf("the line is of format %d, not %d", d.Version, format)
	}
	at, err := time.Parse(timeLayout, d.Written)
	if err != nil {
		return Line{}, err
	}
	line := Line{Mark: d.Mark, Written: at, Edit: d.Edit, Machine: machine, Raw: raw}
	err = line.validate()
	return line, err
}

func (l *Line) validate() error {
	switch {
	case l.Written.IsZero() || l.Written.Year() > lastYear:
		return fmt.Errorf("%w: written at no usable time", ErrInvalid)
	case l.Edit != nil && (l.Edit.ID == "" || len(l.Edit.ID) > maxEditBytes || !utf8.ValidString(l.Edit.ID)):
		return fmt.Errorf("%w: the edit has no usable id", ErrInvalid)
	}
	return l.Validate()
}

// conflictMarker is a line git leaves between the two sides of a conflict. The
// lines around it are read as any are.
var conflictMarker = regexp.MustCompile(`^(<{7,}|>{7,}|\|{7,})( .*)?$|^={7,}$`)

// Lines are the lines of a file with their numbers, without the empty ones and
// git's conflict markers. A checkout on Windows may have ended them with a
// carriage return.
func Lines(data []byte) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		number := 0
		for raw := range bytes.SplitSeq(data, []byte("\n")) {
			number++
			raw = bytes.TrimSuffix(raw, []byte("\r"))
			if len(raw) > 0 && !conflictMarker.Match(raw) && !yield(number, raw) {
				return
			}
		}
	}
}

// Encode is the whole file that holds lines, the first mark made first.
func Encode(lines iter.Seq[Line]) []byte {
	sorted := slices.SortedFunc(lines, func(a, b Line) int {
		return cmp.Or(a.At.Compare(b.At), strings.Compare(a.ID, b.ID))
	})
	var out bytes.Buffer
	for i := range sorted {
		out.Write(sorted[i].Raw)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// Compare orders two lines of one mark: it is positive where a counts over b.
func Compare(a, b *Line) int {
	if byTime := a.Written.Compare(b.Written); byTime != 0 {
		return byTime
	}
	if a.Deleted != b.Deleted {
		if a.Deleted {
			return -1
		}
		return 1
	}
	return strings.Compare(a.Machine, b.Machine)
}

// Next is the time a new line is written at: now, or the moment after newest
// where the clock is not past it.
func Next(now, newest time.Time) time.Time {
	if now.After(newest) {
		return now
	}
	return newest.Add(1)
}

// Seen names the line, for a page to say which value of the mark it shows.
func (l *Line) Seen() string { return l.Written.Format(timeLayout) + "/" + l.Machine }
