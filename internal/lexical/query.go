package lexical

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// Filter is one structured constraint: a fixed key and its value, folded except
// for a folder value, which is held as the reader wrote it because matching
// folds it one directory name at a time.
type Filter struct {
	Key   string
	Value string
}

// Query is a parsed search query: folded bare tokens and structured filters,
// each in input order. A repeated filter key is an AND at the match layer, not
// last-wins.
type Query struct {
	tokens  []string
	filters []Filter
}

// Tokens returns the folded bare terms in input order.
func (q *Query) Tokens() []string {
	return slices.Clone(q.tokens)
}

// Filters returns the structured constraints in input order.
func (q *Query) Filters() []Filter {
	return slices.Clone(q.filters)
}

// requiresMetadata reports whether evaluating the query needs frontmatter. The
// folder filter alone asks the path.
func (q *Query) requiresMetadata() bool {
	return slices.ContainsFunc(q.filters, func(f Filter) bool { return f.Key != filterFolder })
}

// The keys a filter may be written with. type and draft ask the fields the
// rules file names, so they are spelled where those fields are; folder asks the
// path, and is this grammar's own.
const (
	filterType   = schema.FieldType
	filterDraft  = schema.DraftField
	filterFolder = "folder"
)

// isFilterKey reports whether key is exactly one of the lowercase filter keys.
// The check is on the raw, pre-fold text: "Type:" has a key outside this set,
// so the whole token is a bare token instead.
func isFilterKey(key string) bool {
	return key == filterType || key == filterDraft || key == filterFolder
}

// Parse turns a raw query string into a Query. A token is a filter only if its
// pre-fold key is exactly one of the lowercase filter keys, split on the first
// colon; every other token is a folded bare token. A filter value is folded
// here, once, the way a token is; a "folder:" value instead drops a trailing
// slash and stays as written, because matching folds it a directory name at a
// time. A span in matched quotes — ASCII, curly or the corner brackets —
// is one bare token, whitespace and all, so its words match only where they sit
// together, and a run of whitespace in it matches any run in the note; an
// opening quote with no partner is dropped. Quoting a key asks for those
// characters as text, while quoting only the value leaves a filter standing.
func Parse(q string) *Query {
	var out Query
	for _, field := range quoteFields(q) {
		if key, value, ok := splitFilter(field.text, field.quotedFrom); ok {
			out.filters = append(out.filters, Filter{Key: key, Value: value})
			continue
		}
		out.tokens = append(out.tokens, Fold(field.text))
	}
	return &out
}

// queryField is one whitespace-delimited unit of a raw query. quotedFrom is where
// quoting first began, or -1, and it decides how the field reads: quoting the key
// or its colon makes the field text, quoting only the value leaves a filter.
type queryField struct {
	text       string
	quotedFrom int
}

// quotePairs maps each opening quote character to its closing partner. ASCII
// double quotes close themselves; the curly quotes a phone types and the corner
// brackets of Chinese and Japanese prose close with their distinct partners.
var quotePairs = map[rune]rune{'"': '"', '“': '”', '「': '」', '『': '』'}

// quoteFields splits q into fields the way strings.FieldsSeq does, except that a
// span in a matched quote pair keeps its whitespace inside one field and the
// quotes themselves are stripped; an empty field is not emitted. A quote groups
// only at the start of a field or straight after a recognised filter key and its
// colon, because stripping one wherever it stood spliced the spans it separated.
func quoteFields(q string) []queryField {
	var fields []queryField
	var b strings.Builder
	quotedFrom := -1
	flush := func() {
		if strings.TrimSpace(b.String()) != "" {
			fields = append(fields, queryField{text: b.String(), quotedFrom: quotedFrom})
		}
		b.Reset()
		quotedFrom = -1
	}
	for i := 0; i < len(q); {
		r, size := utf8.DecodeRuneInString(q[i:])
		if inner, next, ok := groupAt(q, i, b.String()); ok {
			if quotedFrom < 0 {
				quotedFrom = b.Len()
			}
			b.WriteString(inner)
			i = next
			continue
		}
		if unicode.IsSpace(r) {
			flush()
			i += size
			continue
		}
		if quotePairs[r] != 0 && b.Len() == 0 && wordRun(q, i+size) > 0 {
			// A phrase still being typed, or one never closed: its words are
			// what is asked for.
			quotedFrom = 0
			i += size
			continue
		}
		// The original bytes pass through untouched — folding is the token's
		// business, not the splitter's — so a byte that is not valid UTF-8
		// survives here exactly as strings.FieldsSeq would keep it.
		b.WriteString(q[i : i+size])
		i += size
	}
	flush()
	return fields
}

// groupAt reports the quoted span opening at i: the characters inside it, where
// scanning resumes after its closing partner, and whether there was one at all.
// A quote standing mid-field opens none, and neither does one whose partner
// never arrives at a field boundary.
func groupAt(q string, i int, fieldSoFar string) (inner string, next int, ok bool) {
	r, size := utf8.DecodeRuneInString(q[i:])
	closer, quoted := quotePairs[r]
	if !quoted || !quoteMayGroup(fieldSoFar) {
		return "", 0, false
	}
	j := groupCloser(q[i+size:], closer)
	if j < 0 {
		return "", 0, false
	}
	return q[i+size : i+size+j], i + size + j + utf8.RuneLen(closer), true
}

// quoteMayGroup reports whether a quote appearing after the field text so far
// opens a group rather than standing in the text. Nothing before it means the
// field starts here; a recognised filter key and its colon is the one other place.
func quoteMayGroup(fieldSoFar string) bool {
	if fieldSoFar == "" {
		return true
	}
	key, rest, found := strings.Cut(fieldSoFar, ":")
	if !found || rest != "" {
		return false
	}
	return isFilterKey(key)
}

// groupCloser returns the byte offset in rest of the closer that ends a group —
// the first at a field boundary, meaning end of query or followed by whitespace —
// or -1. A closer with a word pressed against it is punctuation in a sentence.
func groupCloser(rest string, closer rune) int {
	for at := 0; at < len(rest); {
		j := strings.IndexRune(rest[at:], closer)
		if j < 0 {
			return -1
		}
		j += at
		after := j + utf8.RuneLen(closer)
		if after == len(rest) {
			return j
		}
		next, _ := utf8.DecodeRuneInString(rest[after:])
		if unicode.IsSpace(next) {
			return j
		}
		at = after
	}
	return -1
}

// splitFilter reads one raw token as a filter, split on the first colon: ok only
// when the key is one the grammar accepts, was written outside quotes,
// quotedFrom being where quoting began or -1, and carries a value that key can
// take. Any other token is text.
func splitFilter(raw string, quotedFrom int) (key, value string, ok bool) {
	key, rest, found := strings.Cut(raw, ":")
	if !found || !isFilterKey(key) || quotedFrom >= 0 && quotedFrom <= len(key) {
		return "", "", false
	}
	if key == filterFolder {
		return key, strings.TrimSuffix(vault.NormalizeNFC(rest), "/"), true
	}
	value = Fold(rest)
	// A draft is declared true or false and nothing else, so any other value
	// would quietly match nothing.
	if key == filterDraft && value != "true" && value != "false" {
		return "", "", false
	}
	return key, value, true
}
