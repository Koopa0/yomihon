package graph

import (
	"regexp"
	"strings"
)

// A block address is the "^name" an author writes at the end of a line to give
// that block a name a link can reach, and Obsidian scrolls such a link to it. The
// anchor goes on the address itself rather than on the element around it: the
// excerpt scan finds a marker by reading lines, so every line it matches is a line
// this pass sees. The id keeps the caret, which no heading anchor can collide with.

// blockMarkerTail is the token grammar read only by BlockAddress.
var blockMarkerTail = regexp.MustCompile(`\A[ \t]?\^[A-Za-z0-9-]+\z`)

// lineTail is what may follow an address: spaces and tabs, and the carriage
// return that belongs to the line end of a CRLF file.
const lineTail = " \t\r"

// headingOpening is what can stand before the text of an ATX heading: its
// indentation, any quote marks around it and its hashes.
var headingOpening = regexp.MustCompile(`\A[ \t>]*#{1,6}[ \t]*\z`)

// BlockAddress returns the authored caret and nonempty ASCII letter, digit,
// or hyphen token at the end of line, preserving its case. The caret starts
// the line or follows an ASCII space or tab; only spaces, tabs and a CRLF
// file's carriage return may follow the token. It returns an empty string when
// no supported address is present. A heading line whose whole text is the token
// has nothing to address, so the token is its words and not an address. Code
// zones and other structural exclusions belong to the caller.
func BlockAddress(line string) string {
	address, start := addressToken(line)
	if address == "" || headingOpening.MatchString(strings.TrimRight(line, lineTail)[:start]) {
		return ""
	}
	return address
}

// addressToken is the token grammar alone: the address that ends text and where
// it starts in the text with its lineTail cut off.
func addressToken(text string) (address string, start int) {
	trimmed := strings.TrimRight(text, lineTail)
	start = strings.LastIndexByte(trimmed, '^')
	// Only the end of a line can be an address, and lines are long.
	if start < 0 || !blockMarkerTail.MatchString(trimmed[max(0, start-1):]) {
		return "", 0
	}
	return trimmed[start:], start
}

// WithoutBlockAddress returns line without the address that ends it and the
// space or tab that set it apart, or line itself when it ends in none.
func WithoutBlockAddress(line string) string {
	address := BlockAddress(line)
	if address == "" {
		return line
	}
	trimmed := strings.TrimRight(line, lineTail)
	return strings.TrimRight(trimmed[:len(trimmed)-len(address)], lineTail)
}

// WithoutBlockAddresses is WithoutBlockAddress for each line of the words of a
// heading, which is how a heading written over several lines carries one. The
// words stand without their heading marks, so a line that opens with hashes is
// words and not a heading. A heading that would be left with no words keeps
// them: a heading is an address only when words come before it.
func WithoutBlockAddresses(text string) string {
	if !strings.Contains(text, "^") {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		address, start := addressToken(line)
		if address != "" {
			lines[i] = strings.TrimRight(strings.TrimRight(line, lineTail)[:start], lineTail)
		}
	}
	stripped := strings.Join(lines, "\n")
	if strings.TrimSpace(stripped) == "" {
		return text
	}
	return stripped
}
