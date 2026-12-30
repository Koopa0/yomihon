package lexical

import (
	"slices"

	"github.com/koopa0/yomihon/internal/render"
)

// spelling is a block written with its readings, either in the place of the
// words they are for or after them, as the page writes them.
type spelling struct {
	text  string
	parts []part
}

// part is a run of a spelling: where it begins there, and the bytes of the
// note's words it stands for. A reading stands for all of its words at once.
type part struct {
	at, start, end int
	reading        bool
}

func (e *entry) spelt(b *block, keepWords bool) spelling {
	var s spelling
	add := func(text string, start, end int, reading bool) {
		if text != "" {
			s.parts = append(s.parts, part{at: len(s.text), start: start, end: end, reading: reading})
			s.text += text
		}
	}
	at := b.Start
	for _, r := range b.readings {
		upTo := r.Start
		if keepWords {
			upTo = r.End
		}
		add(e.plainText[at:upTo], at, upTo, false)
		add(r.Text, r.Start, r.End, true)
		at = r.End
	}
	add(e.plainText[at:b.End], at, b.End, false)
	return s
}

// source is the stretch of the note's words that [start, end) of the spelling
// stands for.
func (s *spelling) source(start, end int) [2]int {
	span := [2]int{-1, -1}
	for i, p := range s.parts {
		stop := len(s.text)
		if i+1 < len(s.parts) {
			stop = s.parts[i+1].at
		}
		if stop <= start || end <= p.at {
			continue
		}
		from, to := p.start, p.end
		if !p.reading {
			from, to = p.start+max(start-p.at, 0), p.start+min(end, stop)-p.at
		}
		if span[0] < 0 {
			span[0] = from
		}
		span[1] = to
	}
	return span
}

// readHits are the words of a block that a token matched by how they are read,
// in order.
func (e *entry) readHits(b *block, tokens []string) [][2]int {
	if len(b.readings) == 0 {
		return nil
	}
	read := e.spelt(b, false)
	var hits [][2]int
	for _, t := range tokens {
		for at := 0; t != ""; {
			i, stop := phraseIndex(b.readFold, t, at)
			if i < 0 {
				break
			}
			hits = append(hits, read.source(sourceSpan(read.text, i, stop)))
			at = stop
		}
	}
	slices.SortFunc(hits, func(a, b [2]int) int { return a[0] - b[0] })
	return hits
}

// earliestRead is the first of those in the note, and its block, or -1.
func (e *entry) earliestRead(tokens []string) (in int, hit [2]int) {
	for i := range e.blocks {
		if hits := e.readHits(&e.blocks[i], tokens); len(hits) > 0 {
			return i, hits[0]
		}
	}
	return -1, hit
}

// besideReadings is the landing on [start, end) of a block that carries
// readings. The page holds them right after the words they are for and a browser
// reads them there, except while they are switched off, so the place is named
// both ways.
func (e *entry) besideReadings(i, start, end int) Landing {
	b := &e.blocks[i]
	bare := e.alone(b, func(at int) int { return at - b.Start }, e.plainText[b.Start:b.End], start, end)
	read := e.alone(b, func(at int) int {
		moved := at - b.Start
		for _, r := range b.readings {
			if r.End <= at {
				moved += len(r.Text)
			}
		}
		return moved
	}, e.spelt(b, true).text, start, end)
	if bare != read {
		bare.Read = &read
	}
	return bare
}

// alone is the landing inside one block written as text, where at maps each
// offset of the note's words to its place.
func (e *entry) alone(b *block, at func(int) int, text string, start, end int) Landing {
	only := entry{plainText: text, blocks: []block{{Block: render.Block{End: len(text)}}}}
	for _, c := range e.cuts {
		if b.Start <= c.At && c.At <= b.End && !c.Reading {
			c.At = at(c.At)
			only.cuts = append(only.cuts, c)
		}
	}
	return only.landingAt(0, 0, at(start), at(end))
}
