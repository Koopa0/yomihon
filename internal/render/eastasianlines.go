package render

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

// joinEastAsianLines takes out the line breaks that stand inside a Chinese or
// Japanese sentence. The source of a paragraph may run over several lines, and
// a browser draws each break as a space; between two of these characters, or
// beside their punctuation, there is none to draw. A break beside a word that
// takes spaces stays, Korean included. goldmark has an option for this, which
// also joins English lines that end in punctuation, so it is not used.
//
// The characters either side of a break may stand in different inline nodes, as
// where a bold run ends the line, so this follows the words through a block.
// marks is what the page's own markers stand for, nil where doc holds none. A
// heading is left as it is written, because its words are also its address.
func joinEastAsianLines(doc ast.Node, source []byte, marks *markers) {
	var line sourceLine
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck // the visitor never returns an error
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindText:
			if leaf, ok := n.(*ast.Text); ok {
				line.follow(leaf, marks.shownWords(leaf.Segment.Value(source)))
			}
		case ast.KindHeading, ast.KindCodeSpan, ast.KindImage, ast.KindAutoLink:
			line = sourceLine{}
			return ast.WalkSkipChildren, nil
		default:
			if n.Type() == ast.TypeBlock {
				line = sourceLine{}
			}
		}
		return ast.WalkContinue, nil
	})
}

// sourceLine is how far the walk has read: the last character shown, and the
// text that ended its line, while nothing has been shown since.
type sourceLine struct {
	last   rune
	broken *ast.Text
}

func (l *sourceLine) follow(leaf *ast.Text, words string) {
	if words != "" {
		next, _ := utf8.DecodeRuneInString(words)
		if l.broken != nil && breakIsNothing(l.last, next) {
			l.broken.SetSoftLineBreak(false)
		}
		l.broken = nil
		l.last, _ = utf8.DecodeLastRuneInString(words)
	}
	if leaf.SoftLineBreak() {
		l.broken = leaf
	}
}

var plantedMarker = regexp.MustCompile("[\ue000\ue002](\\d+)[\ue001\ue003]")

// shownWords is a stretch of text with each marker in it replaced by the words
// the markup it stands for shows a reader. Markup that shows none, such as a
// picture, keeps its marker, which is written in no script and joins nothing.
func (m *markers) shownWords(text []byte) string {
	if m == nil {
		return string(text)
	}
	return plantedMarker.ReplaceAllStringFunc(string(text), func(marker string) string {
		i, err := strconv.Atoi(plantedMarker.FindStringSubmatch(marker)[1])
		if err != nil || i >= len(m.inline) {
			return marker
		}
		words := strings.TrimSpace(TextContent(offscreenNote.ReplaceAllString(m.inline[i], "")))
		return cmp.Or(words, marker)
	})
}

// breakIsNothing reports whether a line break between these two characters is
// nothing rather than a space.
func breakIsNothing(before, after rune) bool {
	if before == 0 || unicode.Is(unicode.Hangul, before) || unicode.Is(unicode.Hangul, after) {
		return false
	}
	switch wideBefore, wideAfter := isWide(before), isWide(after); {
	case wideBefore && wideAfter:
		return true
	case wideBefore:
		return unicode.IsPunct(before) || isSharedPunct(after)
	case wideAfter:
		return unicode.IsPunct(after) || isSharedPunct(before)
	}
	return false
}

func isWide(r rune) bool {
	switch util.EastAsianWidth(r) {
	case "F", "W", "H":
		return true
	}
	return false
}

// isSharedPunct reports punctuation that Chinese and English both write, such
// as the dash and the ellipsis: it belongs to whichever stands beside it.
func isSharedPunct(r rune) bool {
	return unicode.IsPunct(r) && util.EastAsianWidth(r) == "A"
}
