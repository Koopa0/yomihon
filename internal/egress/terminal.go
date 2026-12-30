package egress

import (
	"fmt"
	"strings"

	"github.com/koopa0/yomihon/internal/vault"
)

// ActsOnTerminal reports whether a terminal does something with r other than
// draw it: a C0 or C1 control, DELETE, a Unicode line or paragraph separator, a
// direction mark, or a direction embedding, override or isolate.
func ActsOnTerminal(r rune) bool {
	return vault.EndsALine(r) || r == 0x200e || r == 0x200f || r == 0x061c ||
		(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// Line is text as one line a terminal shows as written. A name, a title and a
// heading are the vault's words, so they must not forge a line or send an escape
// sequence: whatever acts on a terminal becomes a visible escape, \n, \r and \t
// by name and any other as \u and four hex digits, as JSON writes them.
func Line(text string) string {
	return visible(text, "")
}

// Text is Line for text of several lines, whose line feeds and tabs are its own
// layout and stay.
func Text(text string) string {
	return visible(text, "\n\t")
}

func visible(text, layout string) string {
	// A stray byte is no character, and a terminal may read it as a control.
	text = strings.ToValidUTF8(text, "\ufffd")
	if !strings.ContainsFunc(text, ActsOnTerminal) {
		return text
	}
	var b strings.Builder
	for _, r := range text {
		switch {
		case strings.ContainsRune(layout, r) || !ActsOnTerminal(r):
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}
