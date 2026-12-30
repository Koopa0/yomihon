package lexical

import "strings"

// Landing is where a result's link arrives in a note, as the parts of a browser
// text directive with white space collapsed. It is zero for a result with
// nothing in the body to point at.
type Landing struct {
	// Prefix is a few words the match follows in its block, so that a browser,
	// which walks the whole page in order, does not answer a common word with an
	// earlier copy.
	Prefix string
	// Start is the match in its first block. A browser takes it wherever Prefix
	// leaves off, and with no Prefix only where a word begins, so it is grown to
	// whole words then. It is empty for a match that opens in the gap after a
	// block.
	Start string
	// End is the stretch in the last block of a match that spans several, grown
	// to whole words.
	End string
	// Suffix is the run after the last stretch, up to a boundary every segmenter
	// agrees on, which lets that stretch end inside a word.
	Suffix string
	// Read is the same place with its readings written after the words they are
	// for, and nil where there are none.
	Read *Landing
}

// Fragment is the landing written as the end of an address, or "". Of two
// directives a browser goes to the first it finds.
func (l Landing) Fragment() string {
	bare := l.directive()
	if bare == "" {
		return ""
	}
	if l.Read != nil {
		if read := l.Read.directive(); read != "" {
			return "#:~:" + read + "&" + bare
		}
	}
	return "#:~:" + bare
}

func (l Landing) directive() string {
	if l.Start == "" {
		// A prefix is read only beside a stretch from the same block.
		l.Prefix, l.Start, l.End = "", l.End, ""
	}
	if l.Start == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("text=")
	// The hyphens that mark a prefix and a suffix stand outside the escaping,
	// which spends that character on the author's own words.
	if l.Prefix != "" {
		b.WriteString(escapeTextDirective(l.Prefix) + "-,")
	}
	b.WriteString(escapeTextDirective(l.Start))
	if l.End != "" {
		b.WriteString("," + escapeTextDirective(l.End))
	}
	if l.Suffix != "" {
		b.WriteString(",-" + escapeTextDirective(l.Suffix))
	}
	return b.String()
}

// escapeTextDirective percent-encodes one term of a text directive. Everything
// outside the unreserved set is encoded, and "-" joins it rather than being
// left alone: the grammar spends that character on the marks that introduce a
// prefix and a suffix, so a hyphen among the reader's own words would be read
// as one of those and the rest of the term thrown away.
func escapeTextDirective(term string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(term))
	for i := range len(term) {
		switch c := term[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}
