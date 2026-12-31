package egress

import (
	"net/url"
	"regexp"
	"strings"
)

// plainTargets is every name or path the links of a piece of text address, read
// as plain text rather than as Markdown: a title is written out as it stands, so
// a code span or a backslash that keeps a page from rendering a link keeps
// nothing out of the list. It reads each [[…]] and ![[…]]; the destination of
// each inline link and image ](…); each reference definition; each autolink; and
// each href and src. A link written across lines is not one, as no renderer
// reads it as one.
func plainTargets(text string) []string {
	targets := inlineTargets(wikilinkTargets(nil, text), text)
	for _, match := range referenceDefinition.FindAllStringSubmatch(text, -1) {
		targets = append(targets, destinationTargets(linkDestination(match[1]))...)
	}
	for _, match := range autolink.FindAllStringSubmatch(text, -1) {
		targets = append(targets, destinationTargets(match[1])...)
	}
	for _, match := range htmlLinkAttribute.FindAllStringSubmatch(text, -1) {
		targets = append(targets, destinationTargets(match[1]+match[2]+match[3])...)
	}
	return targets
}

func wikilinkTargets(targets []string, text string) []string {
	for from := 0; ; {
		at := strings.Index(text[from:], "[[")
		if at < 0 {
			return targets
		}
		open := from + at + len("[[")
		end := lineEnd(text, open)
		closeAt := strings.Index(text[open:end], "]]")
		if closeAt < 0 {
			// No "]]" on the rest of the line closes this "[[" or any after it.
			from = end
			continue
		}
		name := text[open : open+closeAt]
		if last := strings.LastIndex(name, "[["); last >= 0 {
			// The link opens at the last "[[" before the "]]".
			name = name[last+len("[["):]
		}
		// A table cell writes the pipe as \|, and the backslash is not part of the name.
		name, _, _ = strings.Cut(name, "|")
		name = strings.TrimRight(name, `\`)
		name, _, _ = strings.Cut(name, "#")
		name, _, _ = strings.Cut(name, "^")
		targets = append(targets, strings.TrimSpace(name))
		from = open + closeAt + len("]]")
	}
}

// inlineTargets reads each ](…).
func inlineTargets(targets []string, text string) []string {
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == '\\':
			i++
		case strings.HasPrefix(text[i:], "]("):
			targets = append(targets, destinationTargets(linkDestination(text[i+len("]("):]))...)
		}
	}
	return targets
}

// referenceDefinition is a line [label]: destination, up to three spaces in.
var referenceDefinition = regexp.MustCompile(`(?m)^ {0,3}\[[^\]\n]+\]:[ \t]*(.*)$`)

// autolink is a URI in angle brackets.
var autolink = regexp.MustCompile(`<([A-Za-z][A-Za-z0-9+.\-]{1,31}:[^\s<>]*)>`)

// htmlLinkAttribute is an href or src attribute's value, double-, single- or
// unquoted.
var htmlLinkAttribute = regexp.MustCompile(`(?i)\b(?:href|src)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)

// destinationTargets is each name or path a link destination can be taken as: as
// written, without its fragment or query, and percent-decoded. One that climbs
// out of its folder needs no resolving here: NameWithin's gate refuses any path
// that climbs.
func destinationTargets(destination string) []string {
	destination, _, _ = strings.Cut(destination, "#")
	destination, _, _ = strings.Cut(destination, "?")
	targets := []string{destination}
	if decoded, err := url.PathUnescape(destination); err == nil {
		targets = append(targets, decoded)
	}
	return targets
}

// lineEnd is the offset of the end of the line that from is on.
func lineEnd(text string, from int) int {
	if at := strings.IndexByte(text[from:], '\n'); at >= 0 {
		return from + at
	}
	return len(text)
}

// linkDestination is the link destination that starts text, by CommonMark's
// rule: after any leading space, a destination opened by < runs to the > that
// closes it, spaces included; any other runs to the first space or control
// character, or to a ) that closes no ( it opened. A backslash escapes the
// character after it.
func linkDestination(text string) string {
	text = strings.TrimLeft(text, " \t\n")
	text, angled := strings.CutPrefix(text, "<")
	var b strings.Builder
	depth := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '\\' && i+1 < len(text):
			i++
			c = text[i]
		case angled:
			if c == '>' || c == '\n' {
				return b.String()
			}
		case c <= ' ' || c == 0x7f || c == ')' && depth == 0:
			return b.String()
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		b.WriteByte(c)
	}
	return b.String()
}
