package lexical

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/koopa0/yomihon/internal/render"
)

const (
	// landingPrefixWords and landingPrefixRunes bound the run of words named
	// ahead of a match, in words and in characters the reader sees. The
	// budget is small deliberately: the run is written for a browser to find
	// again in rendered text, and every further word is another chance for
	// the two spellings of the same sentence to part.
	landingPrefixWords = 3
	landingPrefixRunes = 30
)

// landing places a result's link on its earliest body match: in prose where
// there is any, and otherwise in a code block. A match within one block is taken
// together with every match of any term that overlaps or touches it, which is
// the stretch the page marks as one.
func (e *entry) landing(tokens []string) Landing {
	foldStart, foldEnd := e.earliest(tokens)
	in, read := e.earliestRead(tokens)
	if foldStart < 0 {
		if in < 0 {
			return Landing{}
		}
		return e.besideReadings(in, read[0], read[1])
	}
	first, last := e.blockAtFold(foldStart), e.blockAtFold(foldEnd-1)
	start, end := e.source(first, foldStart, foldEnd)
	if in >= 0 && (e.blocks[first].Code || read[0] < start) {
		return e.besideReadings(in, read[0], read[1])
	}
	if first != last {
		_, end = e.source(last, e.blocks[last].foldStart, foldEnd)
	}
	if first == last {
		start, end = e.markedRunFrom(start, end, e.blocks[first].End, tokens)
		if len(e.blocks[first].readings) > 0 {
			return e.besideReadings(first, start, end)
		}
	}
	return e.landingAt(first, last, start, end)
}

// blockAtFold is the block that holds an offset of the folded text.
func (e *entry) blockAtFold(off int) int {
	i, exact := slices.BinarySearchFunc(e.blocks, off, func(b block, off int) int { return cmp.Compare(b.foldStart, off) })
	if !exact {
		i--
	}
	return max(i, 0)
}

// source maps the part of a folded stretch that block i holds back to the words.
func (e *entry) source(i, foldStart, foldEnd int) (start, end int) {
	b := &e.blocks[i]
	start, end = sourceSpan(e.plainText[b.Start:b.End], foldStart-b.foldStart, min(foldEnd, b.foldEnd)-b.foldStart)
	return b.Start + start, b.Start + end
}

// landingMarkReach is how many characters past the start of the earliest match
// the run of marks it opens is followed, which is further than any run of
// marks a reader reads as one.
const landingMarkReach = 160

// markedRunFrom is the first stretch MarkHits marks as one in the block that
// holds the earliest match [start, end): that match and every match of any token
// that overlaps or touches it, white space at its ends left out. Line breaks are
// read as spaces, so two matches a break parts are never joined into one run.
func (e *entry) markedRunFrom(start, end, blockEnd int, tokens []string) (markStart, markEnd int) {
	stop := max(end, min(blockEnd, runesAfter(e.plainText, start, landingMarkReach)))
	at := start
	for _, run := range MarkHits(strings.ReplaceAll(e.plainText[start:stop], "\n", " "), tokens) {
		if text := strings.TrimSpace(run.Text); run.Hit && text != "" {
			markStart = at + strings.Index(run.Text, text)
			return markStart, markStart + len(text)
		}
		at += len(run.Text)
	}
	return start, end
}

// landingAt is the landing on the match [start, end), which begins in block
// first and ends in block last.
//
// The run of words ahead of the match is cut at the start of its own block. It
// is not named in code, whose lines the page breaks: it would match nothing there.
// A stretch is grown to whole words, inside its own block, wherever no run stands
// beside it to release that edge.
func (e *entry) landingAt(first, last, start, end int) Landing {
	last, end = e.unbroken(first, last, start, end)
	b := &e.blocks[first]
	if first == last && b.Level > 0 {
		if at := e.headingLanding(first); at.Start != "" {
			return at
		}
	}
	shown := min(end, b.End)
	wordStart, stop := wordEdges(e.plainText, start, shown, e.runBefore(b, start, true), e.runAfter(b, shown, true))
	whole := collapseFields(e.plainText[wordStart:stop])
	at := Landing{Start: whole}
	if b.written() {
		at.Prefix = landingPrefix(e.plainText[e.runBefore(b, start, false):start])
	}
	if at.Prefix != "" {
		at.Start = collapseFields(e.plainText[start:stop])
	}
	if first != last {
		// The far end is grown inside its own block, since a word cannot be
		// assembled out of two blocks the page draws apart.
		b = &e.blocks[last]
		_, stop = wordEdges(e.plainText, b.Start, end, b.Start, e.runAfter(b, end, true))
		at.End = collapseFields(e.plainText[b.Start:stop])
	}
	closing, _ := utf8.DecodeLastRuneInString(e.plainText[:stop])
	if i := slices.IndexFunc(e.cuts, func(c render.Cut) bool { return c.At == stop && c.Joins }); i >= 0 && joinsAWord(closing) {
		// What stands right after a word makes it another word: a footnote's
		// number is named with it, and otherwise the word alone may still stand
		// elsewhere.
		number := e.cuts[i].Number
		switch {
		case number == "":
			return Landing{Start: whole, End: at.End}
		case at.End != "":
			at.End += number
		default:
			at.Start += number
		}
		return at
	}
	if b.written() {
		// Measured from the last stretch named, wherever growth left its end.
		at.Suffix = landingSuffix(e.plainText, stop, e.runAfter(b, stop, false))
	}
	return at
}

// unbroken cuts the match [start, end) at the first place the page interrupts
// it, and says which block it ends in then.
func (e *entry) unbroken(first, last, start, end int) (block, stop int) {
	i := slices.IndexFunc(e.cuts, func(c render.Cut) bool { return start < c.At && c.At < end })
	if i < 0 {
		return last, end
	}
	end = e.cuts[i].At
	for last > first && e.blocks[last].Start >= end {
		last--
	}
	return last, min(end, e.blocks[last].End)
}

// runBefore is where the words the page shows up to end as one run begin,
// within block b. What stands at a joining cut may be one word with what is
// beside it: grown to whole words, a run passes over such a cut, and otherwise
// it begins at the nearest certain boundary after one.
func (e *entry) runBefore(b *block, end int, whole bool) int {
	start, joins := b.Start, false
	for _, c := range e.cuts {
		if b.Start <= c.At && c.At <= end && (!whole || !c.Joins) {
			start, joins = c.At, c.Joins
		}
	}
	runes := []rune(e.plainText[start:end])
	for i := 0; joins && i < len(runes) && !isCertainBoundary(runes, i); i++ {
		start += utf8.RuneLen(runes[i])
	}
	return start
}

// runAfter is where the words the page shows from start as one run end, within
// block b, the way runBefore is where they begin.
func (e *entry) runAfter(b *block, start int, whole bool) int {
	end, joins := b.End, false
	for _, c := range slices.Backward(e.cuts) {
		if start <= c.At && c.At <= b.End && (!whole || !c.Joins) {
			end, joins = c.At, c.Joins
		}
	}
	runes := []rune(e.plainText[start:end])
	for i := len(runes) - 1; joins && i >= 0 && !isCertainBoundary(runes, i); i-- {
		end -= utf8.RuneLen(runes[i])
	}
	return end
}

// headingLanding names a heading whole beside a run from outside it, so that the
// body's copy of the heading answers and the contents list's copy does not. The
// list repeats the heading's own words, and on a narrow page it stands above the
// prose, so any run taken from inside the heading is answered there first.
//
// The first words of the next block are preferred: the list's copy is followed
// by the next entry's name, or its last entry is followed by reading aids and
// then the body's first block. The last words of the previous block serve where
// a known preceding contents entry cannot answer them. Zero means a hit in the
// heading lands the way a hit in any other block does.
func (e *entry) headingLanding(i int) Landing {
	b := &e.blocks[i]
	if e.interrupted(b) {
		return Landing{}
	}
	heading := collapseFields(e.plainText[b.Start:b.End])
	if i+1 < len(e.blocks) && e.blocks[i+1].prose() {
		next := &e.blocks[i+1]
		if opening := landingOpening(e.plainText[next.Start:e.runAfter(next, next.Start, false)]); opening != "" && !e.opensAnotherBlock(opening, i+1) {
			return Landing{Start: heading, Suffix: opening}
		}
	}
	if i > 0 && e.blocks[i-1].prose() {
		prev := &e.blocks[i-1]
		if closing := landingPrefix(e.plainText[e.runBefore(prev, prev.End, false):prev.End]); closing != "" && e.closingFollowsAnEntry(closing, i-1) {
			return Landing{Prefix: closing, Start: heading}
		}
	}
	return Landing{}
}

// interrupted reports a block with a cut in it or at its edge.
func (e *entry) interrupted(b *block) bool {
	return slices.ContainsFunc(e.cuts, func(c render.Cut) bool { return b.Start <= c.At && c.At <= b.End })
}

// written reports a block whose words the page shows side by side between its
// cuts, as code is not.
func (b *block) written() bool { return !b.Code }

// prose is a written block that is no heading.
func (b *block) prose() bool { return b.written() && b.Level == 0 }

// opensAnotherBlock reports that the text from the start of some block other
// than block own reads, the way a browser compares (white space as one space,
// letters in either case), as opening. The next entry's name starts a block,
// and so does the body's first block, which the last entry's copy is
// followed by once the page's other reading aids have been passed; an
// opening that also starts a block could be answered beside the list's copy.
// What those aids say is the page's, not the note's, so it is not asked.
func (e *entry) opensAnotherBlock(opening string, own int) bool {
	words := strings.Fields(opening)
	for i := range e.blocks {
		if i != own && readsAs(e.plainText[e.blocks[i].Start:], words) {
			return true
		}
	}
	return false
}

// readsAs reports that text opens with words, white space between them read
// as one space and case ignored. The last word need only open a word of
// text, which only ever counts more texts as a match.
func readsAs(text string, words []string) bool {
	for i, w := range words {
		text = strings.TrimLeftFunc(text, unicode.IsSpace)
		if len(text) < len(w) || !strings.EqualFold(text[:len(w)], w) {
			return false
		}
		text = text[len(w):]
		if i < len(words)-1 {
			if r, _ := utf8.DecodeRuneInString(text); text == "" || !unicode.IsSpace(r) {
				return false
			}
		}
	}
	return true
}

// closingFollowsAnEntry reports that a contents entry the closing words of
// block prev cannot end is known to stand before the heading's own entry: the
// heading that names the section prev sits in, whose words the list writes ahead
// of the heading's copy. Reaching the note's start leaves that entry unknown.
func (e *entry) closingFollowsAnEntry(closing string, prev int) bool {
	for i := prev - 1; i >= 0; i-- {
		b := &e.blocks[i]
		if b.Level > 0 {
			name := strings.ToLower(collapseFields(e.plainText[b.Start:b.End]))
			lower := strings.ToLower(closing)
			return !e.interrupted(b) && !strings.HasSuffix(lower, name) && !strings.HasSuffix(name, lower)
		}
	}
	return false
}

// landingOpening is the first few words of a block, within the word and
// character budget a preceding run keeps. A first word over that budget is cut
// at its first certain boundary instead, the way a following run is.
func landingOpening(block string) string {
	block = strings.TrimSpace(block)
	words := strings.Fields(block)
	if len(words) > landingPrefixWords {
		words = words[:landingPrefixWords]
	}
	for len(words) > 0 && utf8.RuneCountInString(strings.Join(words, " ")) > landingPrefixRunes {
		words = words[:len(words)-1]
	}
	if len(words) > 0 {
		return strings.Join(words, " ")
	}
	return landingSuffix(block, 0, len(block))
}

// wordEdges grows [start, end) out to the edges of the words it lies inside,
// never leaving [low, high). Only an end whose own character is one a word
// joins can be inside a word at all; every other end already stands on a
// boundary and is left alone. Each end is asked separately. That one condition
// is what keeps a stretch of white space from drawing in the word beside it,
// and what leaves an end resting inside a script that parts no words with
// spaces exactly where it was — the edges there are a segmentation this vault
// has no way to find, and the sentence around the match is not them.
func wordEdges(s string, start, end, low, high int) (grownStart, grownEnd int) {
	grownStart, grownEnd = start, end
	if opening, _ := utf8.DecodeRuneInString(s[start:end]); joinsAWord(opening) {
		for grownStart > low {
			r, size := utf8.DecodeLastRuneInString(s[low:grownStart])
			if !joinsAWord(r) {
				break
			}
			grownStart -= size
		}
	}
	if closing, _ := utf8.DecodeLastRuneInString(s[:end]); joinsAWord(closing) {
		for grownEnd < high {
			r, size := utf8.DecodeRuneInString(s[grownEnd:high])
			if !joinsAWord(r) {
				break
			}
			grownEnd += size
		}
	}
	return grownStart, grownEnd
}

// joinsAWord reports whether r is joined to the character beside it into one
// word, the way Unicode text segmentation (UAX #29) joins them: a letter or a
// digit, in a script that parts its words with spaces. Neither wordRun, which
// only white space ends, nor isWordByte, which keeps a hyphen, answers that.
func joinsAWord(r rune) bool {
	return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !writesWithoutSpaces(r)
}

// landingPrefix cuts a block's run of words before a match down to what one
// term of a directive can carry. Only whole words come off the front, and a
// last word still over the budget comes off with them.
//
// A browser finds a leading run only where it begins at a word boundary, and
// the boundaries this index can be certain of are the ones every segmenter
// agrees on: white space, punctuation, and the start of the block. A cut made
// anywhere else in a script that parts no words with spaces divides them by
// dictionary, which nothing here has a model of, so it falls inside a word
// almost every time — and a run that begins inside a word is not merely
// weaker: it is found nowhere, and the browser abandons the whole directive.
//
// Where the last word is over the budget and is written in such a script, the
// run therefore begins after the earliest certain boundary that leaves it
// inside the budget, and where there is none, after the nearest one before
// it. A last word in any other script is dropped instead: the term that
// follows it is grown to the edges of its own word, so it stands alone
// without one.
func landingPrefix(run string) string {
	words := strings.Fields(run)
	if len(words) > landingPrefixWords {
		words = words[len(words)-landingPrefixWords:]
	}
	for len(words) > 0 && utf8.RuneCountInString(strings.Join(words, " ")) > landingPrefixRunes {
		words = words[1:]
	}
	if len(words) > 0 {
		return strings.Join(words, " ")
	}
	return unspacedPrefix(run)
}

// unspacedPrefix is the run a directive names ahead of a match whose last word
// is over the budget, or empty where that word is not written without spaces.
func unspacedPrefix(run string) string {
	runes := []rune(collapseFields(run))
	if len(runes) == 0 {
		return ""
	}
	lastWord := runes
	for i, r := range slices.Backward(runes) {
		if r == ' ' {
			lastWord = runes[i+1:]
			break
		}
	}
	if !slices.ContainsFunc(lastWord, writesWithoutSpaces) {
		return ""
	}
	last := len(runes) - 1
	if isCertainBoundary(runes, last) {
		return ""
	}
	for i := max(1, len(runes)-landingPrefixRunes); i <= last; i++ {
		if isCertainBoundary(runes, i-1) {
			return string(runes[i:])
		}
	}
	for i := last - 1; i >= 0; i-- {
		if isCertainBoundary(runes, i) {
			return string(runes[i+1:])
		}
	}
	return string(runes)
}

// landingSuffix cuts the block after a term, text[from:to], down to the
// nearest certain boundary, which is the run itself ending where the browser
// agrees a word ends. With none the rest of the run is taken, whose end is one.
// Empty where the term already stands against a boundary. The character
// before from is read too, because whether a mark joins a word depends on
// what stands on both sides of it.
func landingSuffix(text string, from, to int) string {
	runes := []rune(text[from:to])
	offset := 0
	if from > 0 {
		before, _ := utf8.DecodeLastRuneInString(text[:from])
		runes = append([]rune{before}, runes...)
		offset = 1
	}
	for i := offset; i < len(runes); i++ {
		if isCertainBoundary(runes, i) {
			return collapseFields(string(runes[offset:i]))
		}
	}
	return collapseFields(string(runes[offset:]))
}

// isCertainBoundary reports whether the character at i, being white space or
// punctuation, is one every text segmenter breaks a word at. A few marks only
// join: an apostrophe or a full stop inside a word, a comma inside a number.
// They are skipped where a letter or digit stands on both sides, and are
// boundaries otherwise, since beside characters of a script without spaces
// they join nothing. Two more join whatever stands beside them, katakana
// included, and are never a boundary.
func isCertainBoundary(runes []rune, i int) bool {
	r := runes[i]
	switch {
	case unicode.IsSpace(r):
		return true
	case !unicode.IsPunct(r), strings.ContainsRune(alwaysJoiningMarks, r):
		return false
	case !strings.ContainsRune(joiningMarks, r):
		return true
	}
	return i == 0 || i == len(runes)-1 || !joinsAWord(runes[i-1]) || !joinsAWord(runes[i+1])
}

// joiningMarks are the punctuation characters that, between two letters or two
// digits, are part of the word around them rather than a break in it.
const joiningMarks = "'\u2018\u2019.\u2024:,;\u00b7\u2027\uff07\uff0e\uff1a\uff0c\uff1b"

// alwaysJoiningMarks are the punctuation characters a word continues through
// on both sides: the katakana middle dot, which katakana words are written
// with, and the low line, which identifiers are.
const alwaysJoiningMarks = "\u30fb_\uff3f"

func collapseFields(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
