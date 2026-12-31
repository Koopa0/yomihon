package mark

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
)

// Status is where a mark stands in a note as the note is now.
type Status int

// The standings a mark can have. A mark that is Changed is still the reader's:
// it is kept and shown as such, never dropped, because it is the note that no
// longer says where the words it was about are, not the mark that is at fault.
const (
	// Found means the words the reader chose are in the note, at one place.
	Found Status = iota + 1
	// SectionOnly means the mark names a section or the note as a whole, not a
	// span of text, and the section is there.
	SectionOnly
	// Changed means the passage cannot be placed with confidence or the
	// section a mark names is gone.
	Changed
)

// Placement is the answer Locate gives.
type Placement struct {
	Status Status
	// Start and End are byte offsets into the text Locate was given, of the
	// words the mark is now on. They are set only when Status is Found and the
	// mark is of a span of text.
	Start, End int
	// Exact is true when the words themselves were found. It is false when
	// only what stood on either side of them was, so the span between is what
	// the author has put there since.
	Exact bool
}

// contextSteps are how much of the context on each side is asked for, nearest
// the words first, longest first: the whole of what a mark keeps, then less. An
// author who edits a sentence that stood a paragraph away leaves the sentences
// beside the words as they were.
var contextSteps = [...]int{512, 96, 32}

// Locate says where a mark is in text, the note's words as a reader sees them,
// and sections, the anchor ids the note has now. It takes plain text from the
// caller, so what it knows of a note is only what the caller hands it.
//
// A mark of a whole section has no words, so it stands where its section does.
// A mark of a span is found by its words first. Where they occur more than once
// the one with the most of the same words around it wins. Where several have as
// much, nothing tells them apart and the answer is Changed, with no place
// chosen among them. A copy that belonged to the words around the passage
// cannot stand in for it. Where the words do not occur, the span between the words
// that stood before and after them is found instead, when exactly one such span
// is near enough to be an edit of them: a wrong place is worse than none, so an
// unclear answer is Changed. Runs of white space are one space throughout,
// because a selection and the page it came from break lines differently.
func Locate(text string, sections []string, m *machinemarks.Mark) Placement {
	quote := squeezed(m.Quote)
	if quote == "" {
		if m.Anchor == "" || slices.Contains(sections, m.Anchor) {
			return Placement{Status: SectionOnly}
		}
		return Placement{Status: Changed}
	}
	v := newView(text)
	before, after := squeezed(m.Before), squeezed(m.After)
	if start, end, found, alone := v.exact(quote, before, after); found {
		if !alone || v.inContext(start, end, before, after) {
			return Placement{Status: Changed}
		}
		// A UTF-8 character may have been dropped at the byte limit.
		// A copy outside that window is invisible to inContext, so
		// require the nearest words on at least one side to agree.
		if max(len(m.Before), len(m.After)) > contextSteps[0]-utf8.UTFMax &&
			!v.nearby(start, end, before, after) {
			return Placement{Status: Changed}
		}
		return v.placed(start, end, true)
	}
	if start, end, ok := v.between(quote, before, after); ok {
		return v.placed(start, end, false)
	}
	return Placement{Status: Changed}
}

// view is a note's text with every run of white space made one space, and where
// each byte of that came from in the text the caller gave.
type view struct {
	text string
	// from[i] is the offset in the caller's text of byte i of text, and the last
	// entry is the length of the caller's text.
	from []int
}

func newView(text string) *view {
	var b strings.Builder
	b.Grow(len(text))
	from := make([]int, 0, len(text)+1)
	space := false
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if unicode.IsSpace(r) {
			if !space {
				b.WriteByte(' ')
				from = append(from, i)
				space = true
			}
			i += size
			continue
		}
		space = false
		b.WriteString(text[i : i+size])
		for k := range size {
			from = append(from, i+k)
		}
		i += size
	}
	return &view{text: b.String(), from: append(from, len(text))}
}

// squeezed is s with every run of white space made one space and none at either
// end, which is how a view is searched.
func squeezed(s string) string {
	return strings.TrimSpace(newView(s).text)
}

func (v *view) placed(start, end int, exact bool) Placement {
	return Placement{Status: Found, Start: v.from[start], End: v.from[end], Exact: exact}
}

// exact is the place in the view where quote occurs with the most of before
// and after around it. found is false where quote does not occur, and alone is
// false where another place has as much around it, so that start and end are
// one of several the same.
func (v *view) exact(quote, before, after string) (start, end int, found, alone bool) {
	best := -1
	for from := 0; ; {
		at := strings.Index(v.text[from:], quote)
		if at < 0 {
			return start, end, found, alone
		}
		s := from + at
		e := s + len(quote)
		score := commonSuffix(strings.TrimRight(v.text[:s], " "), before) + commonPrefix(strings.TrimLeft(v.text[e:], " "), after)
		switch {
		case score > best:
			best, start, end, found, alone = score, s, e, true, true
		case score == best:
			alone = false
		}
		from = s + 1
	}
}

func (v *view) nearby(start, end int, before, after string) bool {
	step := contextSteps[len(contextSteps)-1]
	// A short side must still reach the edge. Punctuation alone could
	// just as easily end another copy after the marked one is deleted.
	useful := func(side string) bool {
		return len(side) >= step || strings.ContainsFunc(side, func(r rune) bool {
			return r != ' ' && !unicode.IsPunct(r)
		})
	}
	left, right := strings.TrimSpace(v.text[:start]), strings.TrimSpace(v.text[end:])
	return useful(before) && tail(left, step) == tail(before, step) ||
		useful(after) && head(right, step) == head(after, step)
}

// A second copy can survive even when the marked section is deleted.
// Check the match in reverse: do its neighbours fit a copy in the saved
// context as well as the passage that was marked? A side still present in
// full beside the match already accounts for its copies.
func (v *view) inContext(start, end int, before, after string) bool {
	quote := v.text[start:end]
	left := strings.TrimRight(v.text[:start], " ")
	right := strings.TrimLeft(v.text[end:], " ")
	score := commonSuffix(left, before) + commonPrefix(right, after)
	rival := func(side string) bool {
		for from := 0; ; {
			at := strings.Index(side[from:], quote)
			if at < 0 {
				return false
			}
			at += from
			b := strings.TrimRight(side[:at], " ")
			a := strings.TrimLeft(side[at+len(quote):], " ")
			match := commonSuffix(left, b) + commonPrefix(right, a)
			// Even a short side can survive intact, including a bare
			// repetition with no words between the two copies.
			if match >= score || match == len(b)+len(a) {
				return true
			}
			from = at + 1
		}
	}
	return !strings.HasSuffix(left, before) && rival(before) ||
		!strings.HasPrefix(right, after) && rival(after)
}

// between is the span the words stood in when what stood on both sides of them
// is still in the view with a little between, and false when that is not so
// for exactly one place. It tries the whole of the context, then less of it.
func (v *view) between(quote, before, after string) (start, end int, ok bool) {
	if before == "" || after == "" {
		return 0, 0, false
	}
	reach := 3*len(quote) + 128
	for _, step := range contextSteps {
		b, a := tail(before, step), head(after, step)
		if start, end, ok = v.span(b, a, reach); ok {
			for v.text[start] == ' ' {
				start++
			}
			for v.text[end-1] == ' ' {
				end--
			}
			return start, end, true
		}
	}
	return 0, 0, false
}

// span is the one place a stands after b with at least a byte of words and at
// most reach bytes between them, and false when there is none or more than one:
// two copies of what stood around the words are two guesses.
func (v *view) span(b, a string, reach int) (start, end int, ok bool) {
	if b == "" || a == "" {
		return 0, 0, false
	}
	for from := 0; ; {
		at := strings.Index(v.text[from:], b)
		if at < 0 {
			return start, end, ok
		}
		s := from + at + len(b)
		from += at + 1
		gap := strings.Index(v.text[s:min(len(v.text), s+reach+len(a)+1)], a)
		if gap < 1 || gap > reach || strings.TrimSpace(v.text[s:s+gap]) == "" {
			continue
		}
		if ok {
			return 0, 0, false
		}
		start, end, ok = s, s+gap, true
	}
}

// commonSuffix is how many bytes a and b end in the same way.
func commonSuffix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

// commonPrefix is how many bytes a and b begin in the same way.
func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// tail is the last n bytes of s, begun at a character.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for s != "" && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return strings.TrimLeft(s, " ")
}

// head is the first n bytes of s, ended at a character.
func head(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for s != "" && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return strings.TrimRight(s, " ")
}
