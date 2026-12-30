package lexical

import "unicode"

// leadRuns writes the words from start to end as runs, white space as one
// space, with an ellipsis where the passage is cut from a longer block, which is b.
func (e *entry) leadRuns(b *block, start, end int, tokens []string, cutBefore, cutAfter bool) []Run {
	var runs []Run
	add := func(text string, hit, deleted bool) {
		if n := len(runs); n > 0 && runs[n-1].Hit == hit && runs[n-1].Deleted == deleted {
			runs[n-1].Text += text
			return
		}
		runs = append(runs, Run{Text: text, Hit: hit, Deleted: deleted})
	}
	if cutBefore {
		add("…", false, false)
	}
	text := e.plainText[start:end]
	hits, read := hitBytes(text, tokens), e.readHits(b, tokens)
	opened, spaced, spaceHit, spaceDeleted := false, false, false, true
	for at, r := range text {
		hit, deleted := at < len(hits) && hits[at] || within(read, start+at), within(e.deleted, start+at)
		if unicode.IsSpace(r) {
			spaced, spaceHit, spaceDeleted = true, spaceHit || hit, spaceDeleted && deleted
			continue
		}
		if spaced && opened {
			add(" ", spaceHit, spaceDeleted)
		}
		opened, spaced, spaceHit, spaceDeleted = true, false, false, true
		add(string(r), hit, deleted)
	}
	if cutAfter {
		add("…", false, false)
	}
	return runs
}

func within(spans [][2]int, at int) bool {
	for _, span := range spans {
		if span[0] <= at && at < span[1] {
			return true
		}
	}
	return false
}
