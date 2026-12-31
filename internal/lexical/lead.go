package lexical

import (
	"strings"
	"unicode/utf8"
)

// Lead is the excerpt a result carries under its title: one passage of prose
// that opens at the sentence holding the first hit, as a reader would start
// reading it. It is a different question from the snippet the landing is cut
// from, which is why it has its own fields.
type Lead struct {
	// Runs open at the sentence's start, with a leading ellipsis when that is
	// not the paragraph's start. The page clamps them to the lines it has.
	Runs []Run
	// Near is the same passage cut for a single line: it opens at the nearest
	// word boundary before the hit when the hit would fall beyond the first
	// line. It is empty when it would read as Runs does.
	Near []Run
	// Code says the hit lives only in a code block, so the passage is the line
	// of code that holds it and not a sentence.
	Code bool
}

const (
	// leadReach is how far a lead runs on from where it opens: two lines of
	// the wide result page, with room for a line that wraps short.
	leadReach = 240
	// leadFirstLine is how far into a sentence a hit may sit before a single
	// line would show none of it.
	leadFirstLine = 22
	// leadNearBefore is how much a narrow lead keeps before the hit when it
	// has to cut the sentence short.
	leadNearBefore = 8
	// leadNearReach is how far a narrow lead runs on from where it opens.
	leadNearReach = 90
	// leadSentenceBudget is the longest stretch searched back for a sentence
	// opening. A hit buried in a run with no stop shows from a word boundary
	// near it instead.
	leadSentenceBudget = 120
)

// sentenceStops end a sentence in the scripts a vault is written in.
const sentenceStops = "。！？；!?;"

// lead builds a result's lead from the first block of prose that holds a hit.
// Where there is none it is the line of code that holds one, and then the
// heading.
//
// find is what the lead is looked up by and tokens what it marks. They differ
// where the landing is the whole query as one phrase: a heading holding that
// phrase is where the link lands, so any of the words will do from there on.
func (e *entry) lead(find, tokens []string) Lead {
	var code, heading Lead
	for i := range e.blocks {
		b := &e.blocks[i]
		text := e.plainText[b.Start:b.End]
		if strings.EqualFold(collapseFields(text), collapseFields(e.title)) {
			// The heading the page shows as the title is the title's words.
			continue
		}
		hitStart, hitEnd := e.firstHitIn(b, find)
		switch {
		case hitStart < 0:
		case b.Level > 0:
			find = tokens
			if len(heading.Runs) == 0 {
				heading = e.leadFrom(b, b.Start, text, 0, hitStart, hitEnd, tokens)
			}
		case !b.Code:
			return e.leadFrom(b, b.Start, text, sentenceOpening(text, hitStart), hitStart, hitEnd, tokens)
		case !code.Code:
			from := strings.LastIndexByte(text[:hitStart], '\n') + 1
			line, _, _ := strings.Cut(text[from:], "\n")
			open := wholeWordStart(line, runesBefore(line, hitStart-from, leadSentenceBudget))
			code = e.leadFrom(b, b.Start+from, line, open, hitStart-from, hitEnd-from, tokens)
			code.Code = true
		}
	}
	if code.Code {
		return code
	}
	return heading
}

// firstHitIn is the earliest place any token occurs in a block, as written or as
// read, as offsets into its text, or -1 when none does.
func (e *entry) firstHitIn(b *block, tokens []string) (start, end int) {
	folded := e.plainFold[b.foldStart:b.foldEnd]
	foldStart, foldEnd := -1, 0
	for _, t := range tokens {
		if i, stop := phraseIndex(folded, t, 0); i >= 0 && (foldStart < 0 || i < foldStart) {
			foldStart, foldEnd = i, stop
		}
	}
	start, end = -1, -1
	if foldStart >= 0 {
		start, end = sourceSpan(e.plainText[b.Start:b.End], foldStart, foldEnd)
	}
	if read := e.readHits(b, tokens); len(read) > 0 && (start < 0 || read[0][0]-b.Start < start) {
		start, end = read[0][0]-b.Start, read[0][1]-b.Start
	}
	return start, end
}

// leadFrom cuts the lead of a block or of one line of it: text, which begins at
// from in the note's words and holds the hit at [hitStart, hitEnd). It opens at
// open.
func (e *entry) leadFrom(b *block, from int, text string, open, hitStart, hitEnd int, tokens []string) Lead {
	end := min(len(text), max(hitEnd, wholeWordEnd(text, runesAfter(text, open, leadReach))))
	lead := Lead{Runs: e.leadRuns(b, from+open, from+end, tokens, open > 0, end < len(text))}
	if utf8.RuneCountInString(text[open:hitStart]) <= leadFirstLine {
		return lead
	}
	nearOpen := min(hitStart, wholeWordStart(text, runesBefore(text, hitStart, leadNearBefore)))
	nearEnd := min(len(text), max(hitEnd, wholeWordEnd(text, runesAfter(text, nearOpen, leadNearReach))))
	lead.Near = e.leadRuns(b, from+nearOpen, from+nearEnd, tokens, nearOpen > 0, nearEnd < len(text))
	return lead
}

// sentenceOpening is where the sentence holding off begins, in text: after the
// last stop before it, with the space that follows the stop skipped. A hit
// further into a sentence than a reader can be asked to look back shows from a
// word boundary near it, and a hit in the first sentence shows from the block's
// start.
func sentenceOpening(text string, off int) int {
	from := runesBefore(text, off, leadSentenceBudget)
	before := text[from:off]
	at := strings.LastIndexAny(before, sentenceStops)
	stopSize := 0
	if at >= 0 {
		_, stopSize = utf8.DecodeRuneInString(before[at:])
	}
	if dot := strings.LastIndex(before, ". "); dot >= 0 && dot+1 > at+stopSize {
		at, stopSize = dot, 1
	}
	if at < 0 {
		if from == 0 {
			return 0
		}
		return min(off, wholeWordStart(text, from))
	}
	open := from + at + stopSize
	for open < off && (text[open] == ' ' || text[open] == '\t' || text[open] == '\n') {
		open++
	}
	return open
}
