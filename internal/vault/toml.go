package vault

import (
	"bytes"
	"regexp"
)

// skipTOMLFrontmatter steps over the block Hugo writes a page's fields in: a
// "+++" line, TOML, and the next "+++" line. The block is the author's fields
// and not their prose, so it leaves the body; nothing here reads TOML, so it is
// no frontmatter either. The line after the opening has to look like TOML,
// because a passage somebody set between two rows of plus signs must stay on
// the page. startLine is the line the body then begins on.
func skipTOMLFrontmatter(body []byte) (rest []byte, startLine int, found bool) {
	opening, rest, _ := bytes.Cut(body, []byte("\n"))
	if string(bytes.TrimRight(opening, " \t\r")) != "+++" {
		return body, 1, false
	}
	line, fields := 1, false
	for len(rest) > 0 {
		var raw []byte
		raw, rest, _ = bytes.Cut(rest, []byte("\n"))
		line++
		text := bytes.TrimSpace(raw)
		switch {
		case string(text) == "+++":
			return rest, line + 1, true
		case len(text) == 0:
		case !fields && !tomlLine.Match(text):
			return body, 1, false
		default:
			fields = true
		}
	}
	return body, 1, false
}

// tomlLine matches a line TOML can begin with: a comment, a table's name or a
// key and its value.
var tomlLine = regexp.MustCompile(`^(?:#|\[|[\w."'-]+[ \t]*=)`)
