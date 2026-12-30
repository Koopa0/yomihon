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
		destination, _ := linkDestination(match[1])
		targets = append(targets, destinationTargets(destination)...)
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

// inlineTargets reads each ](…). What a link's destination and title take is not
// read again for brackets of its own.
func inlineTargets(targets []string, text string) []string {
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == '\\':
			i++
		case strings.HasPrefix(text[i:], "]("):
			destination, end := inlineLink(text, i+len("]("))
			targets = append(targets, destinationTargets(destination)...)
			i = end - 1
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

// inlineLink is the destination of the inline link whose "(" has just been read,
// at from, and where the link ends: past the ")" that closes it when it has one
// on its line, after an optional title, else at the end of the destination.
func inlineLink(text string, from int) (destination string, end int) {
	destination, used := linkDestination(text[from:])
	end = from + used
	i := skipBlanks(text, end)
	if i < len(text) {
		var closer byte
		switch text[i] {
		case '"', '\'':
			closer = text[i]
		case '(':
			closer = ')'
		}
		if closer != 0 {
			window := text[i+1 : lineEnd(text, i+1)]
			if at := strings.IndexByte(window, closer); at >= 0 {
				i = skipBlanks(text, i+1+at+1)
			}
		}
	}
	if i < len(text) && text[i] == ')' {
		return destination, i + 1
	}
	return destination, end
}

func skipBlanks(text string, from int) int {
	for from < len(text) && (text[from] == ' ' || text[from] == '\t') {
		from++
	}
	return from
}

// lineEnd is the offset of the end of the line that from is on.
func lineEnd(text string, from int) int {
	if at := strings.IndexByte(text[from:], '\n'); at >= 0 {
		return from + at
	}
	return len(text)
}

// linkDestination is the link destination that starts text, by CommonMark's
// rule: after any leading space, a destination opened by < runs to the >
// that closes it, spaces included; any other runs to the first space or
// control character, or to a ) that closes no ( it opened. A backslash escapes
// the character after it. used is how much of text the destination and the
// space before it take.
func linkDestination(text string) (destination string, used int) {
	trimmed := strings.TrimLeft(text, " \t\n")
	lead := len(text) - len(trimmed)
	var b strings.Builder
	if rest, angled := strings.CutPrefix(trimmed, "<"); angled {
		for i := 0; i < len(rest); i++ {
			switch c := rest[i]; {
			case c == '\\' && i+1 < len(rest):
				i++
				b.WriteByte(rest[i])
			case c == '>':
				return b.String(), lead + 1 + i + 1
			case c == '\n':
				return b.String(), lead + 1 + i
			default:
				b.WriteByte(c)
			}
		}
		return b.String(), len(text)
	}
	depth := 0
	for i := 0; i < len(trimmed); i++ {
		switch c := trimmed[i]; {
		case c == '\\' && i+1 < len(trimmed):
			i++
			b.WriteByte(trimmed[i])
		case c <= ' ' || c == 0x7f:
			return b.String(), lead + i
		case c == '(':
			depth++
			b.WriteByte(c)
		case c == ')':
			if depth == 0 {
				return b.String(), lead + i
			}
			depth--
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), len(text)
}
