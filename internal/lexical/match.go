package lexical

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Result is one search hit: the note's path, display title, whether it is a
// draft, the passage shown under it, and where its link lands. Draft is false
// when the hit is not metadata-capable.
type Result struct {
	RelPath string
	Title   string
	Draft   bool
	// NoteType is the type the note declares, as written, for a page that
	// names a result's kind. Empty for a note that declares none.
	NoteType string
	// Lead is the passage a result page shows under the title; see Lead.
	Lead Lead

	// Alias is the name that answered the query when it was not the title, in
	// the note's own spelling, and empty otherwise. The row shows a title, so
	// without it a reader who typed another name sees no reason for the hit.
	Alias string

	// Tag is the frontmatter tag that answered when stronger evidence did not,
	// in the author's spelling. Tag-only hits have no body excerpt or landing.
	Tag string

	// Landing is where the result's link arrives in the body.
	Landing Landing

	// Language is the note's own declared BCP 47 tag when the contract gave
	// the field authority and the frontmatter carried a valid value. Empty
	// otherwise, so a listing inherits the page language rather than guessing.
	Language string
}

// Answer is what one pass over the index found for a query: the results the
// caller asked to have built, and how many hits there truly were.
type Answer struct {
	Results []Result
	Total   int
}

// Search runs a parsed query against the index. Title hits come first, then
// body hits, tag hits and path-only hits, each kind in the vault's reading order
// but for an exact title and the knowledge layer; see compareHits.
//
// An empty query returns nothing and a pure-filter query lands every match among
// the title hits. A metadata filter excludes non-instance artifacts, and is
// refused with a MetadataUnavailableError when the artifact policy was declared
// and could not be honoured. At most limit results are returned, a negative limit
// all of them; Total counts every hit.
func (idx *Index) Search(q *Query, limit int) (Answer, error) {
	answer, err := idx.Hits(q)
	if limit >= 0 && len(answer.Results) > limit {
		answer.Results = answer.Results[:limit]
	}
	idx.Passages(q, answer.Results)
	return answer, err
}

// Hits is Search for every hit with no excerpt and no landing built. Those are
// the expensive half of a result, and a page that narrows and orders the whole
// answer shows only a few of it; it asks Passages for those.
func (idx *Index) Hits(q *Query) (Answer, error) {
	if len(q.tokens) == 0 && len(q.filters) == 0 {
		return Answer{}, nil
	}
	metadataAvailable := idx.policy.Trustworthy()
	requiresMetadata := q.requiresMetadata()
	if requiresMetadata && !metadataAvailable {
		return Answer{}, MetadataUnavailableError{Claim: idx.policy.Claim()}
	}
	whole := strings.Join(q.tokens, " ")
	var hits []hit
	for _, e := range idx.entries {
		if requiresMetadata && !e.metadataCapable || !e.matchesFilters(q.filters) {
			continue
		}
		if h, ok := e.answers(q.tokens); ok {
			h.exact = h.by == byTitle && e.titleFold == whole
			hits = append(hits, h)
		}
	}
	slices.SortStableFunc(hits, compareHits)
	answer := Answer{Total: len(hits), Results: make([]Result, len(hits))}
	for i, h := range hits {
		answer.Results[i] = h.result(metadataAvailable)
	}
	return answer, nil
}

// Passages writes the excerpt and the landing of each result, all of them hits
// of q in this index. A hit whose words are not in the body has neither.
func (idx *Index) Passages(q *Query, results []Result) {
	if len(q.tokens) == 0 || len(results) == 0 {
		return
	}
	at := make(map[string]int, len(results))
	for i := range results {
		at[results[i].RelPath] = i
	}
	for _, e := range idx.entries {
		if i, asked := at[e.relPath]; asked && e.holds(q.tokens) {
			e.passage(q.tokens, &results[i])
		}
	}
}

// hit is one matched entry before its Result is built.
type hit struct {
	entry *entry
	by    evidence
	// exact says the title is the query, under the fold matching uses.
	exact bool
	// alias is the name that answered the query when it was not the title, in
	// the note's own spelling, since the row itself shows a title.
	alias string
	tag   string
}

// evidence is what of an entry answered the query, strongest first.
type evidence uint8

const (
	byTitle evidence = iota
	byBody
	byTag
	byPath
)

// compareHits orders hits by their evidence. Within one kind an exact title leads
// a title that merely contains the words, and then a note in the knowledge layer
// leads one the contract placed outside it.
func compareHits(a, b hit) int {
	return cmp.Or(
		cmp.Compare(a.by, b.by),
		falseFirst(!a.exact, !b.exact),
		falseFirst(a.entry.outsideKnowledge, b.entry.outsideKnowledge),
	)
}

func falseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

// answers says what of an entry the tokens matched. An alias stands with the
// title: a link written to one resolves and a link written to a title does not.
func (e *entry) answers(tokens []string) (hit, bool) {
	if allContain(e.titleFold, tokens) {
		return hit{entry: e, by: byTitle}, true
	}
	if alias := aliasAnswering(e, tokens); alias != "" {
		return hit{entry: e, by: byTitle, alias: alias}, true
	}
	if e.holds(tokens) {
		return hit{entry: e, by: byBody}, true
	}
	if tag := tagAnswering(e, tokens); tag != "" {
		return hit{entry: e, by: byTag, tag: tag}, true
	}
	return hit{entry: e, by: byPath}, allContain(e.pathFold, tokens)
}

// tagTokens accepts one leading hash as tag shorthand without changing the
// literal query used by titles, aliases, bodies and paths.
func tagTokens(tokens []string) []string {
	out := make([]string, len(tokens))
	for i, token := range tokens {
		out[i] = strings.TrimPrefix(token, "#")
		if out[i] == "" {
			return nil
		}
	}
	return out
}

func tagAnswering(e *entry, tokens []string) string {
	terms := tagTokens(tokens)
	if len(terms) == 0 {
		return ""
	}
	for i, folded := range e.tagFolds {
		if allContain(folded, terms) {
			return e.tags[i]
		}
	}
	return ""
}

// MarkTagHits uses the same shorthand as tag matching, so a hash-prefixed
// query still marks the author's tag rather than hiding the reason for a hit.
func MarkTagHits(tag string, tokens []string) []Run {
	return MarkHits(tag, tagTokens(tokens))
}

// aliasAnswering returns the note's own spelling of the first alias that holds
// every token, or empty when none does. The first is taken because an author
// listing several puts the one they think of first at the front.
func aliasAnswering(e *entry, tokens []string) string {
	for i, folded := range e.aliasFolds {
		if allContain(folded, tokens) {
			return e.aliases[i]
		}
	}
	return ""
}

// holds reports whether every token is in the note's words, in those words as
// they are read, or in the names its links point at, which the page need not show.
func (e *entry) holds(tokens []string) bool {
	return !slices.ContainsFunc(tokens, func(t string) bool {
		token := []string{t}
		return !allContain(e.plainFold, token) && !allContain(e.namesFold, token) &&
			!slices.ContainsFunc(e.blocks, func(b block) bool { return allContain(b.readFold, token) })
	})
}

// allContain reports whether hay contains every token (AND). Tokens are folded
// and hay is a *Fold field, so this is a literal substring test with no wildcards,
// except that whitespace in a token matches any whitespace. Zero tokens is true.
func allContain(hay string, tokens []string) bool {
	for _, t := range tokens {
		if start, _ := phraseIndex(hay, t, 0); start < 0 {
			return false
		}
	}
	return true
}

// phraseIndex reports the byte range of the first occurrence of token in hay at or
// after from, treating every run of whitespace inside token as a match for any run
// of whitespace in hay; start is -1 when token does not occur. That flexibility is
// what lets a quoted phrase be answered at all, since this vault's prose is
// hard-wrapped and the indexed text keeps the breaks. Adjacency is still required,
// and one block is parted from the next by a break too, so a phrase can join them.
func phraseIndex(hay, token string, from int) (start, end int) {
	if from < 0 || from > len(hay) {
		return -1, -1
	}
	head := token[:wordRun(token, 0)]
	if len(head) == len(token) {
		i := strings.Index(hay[from:], token)
		if i < 0 {
			return -1, -1
		}
		return from + i, from + i + len(token)
	}
	for at := from; at <= len(hay); {
		i := strings.Index(hay[at:], head)
		if i < 0 {
			return -1, -1
		}
		i += at
		if stop, ok := phraseAt(hay, token, i); ok {
			return i, stop
		}
		at = i + 1
	}
	return -1, -1
}

// phraseAt matches token against hay starting at pos, taking each run of
// whitespace in token as a demand for whitespace rather than for those exact
// characters, and reports where the match ends.
func phraseAt(hay, token string, pos int) (end int, ok bool) {
	for t := 0; t < len(token); {
		if run := whitespaceRun(token, t); run > 0 {
			t += run
			run = whitespaceRun(hay, pos)
			if run == 0 {
				return 0, false
			}
			pos += run
			continue
		}
		word := token[t : t+wordRun(token, t)]
		if !strings.HasPrefix(hay[pos:], word) {
			return 0, false
		}
		pos += len(word)
		t += len(word)
	}
	return pos, true
}

// whitespaceRun reports the byte length of the run of whitespace beginning at
// pos, zero when nothing there is whitespace.
func whitespaceRun(s string, pos int) int {
	n := 0
	for pos+n < len(s) {
		r, size := utf8.DecodeRuneInString(s[pos+n:])
		if !unicode.IsSpace(r) {
			break
		}
		n += size
	}
	return n
}

// wordRun reports the byte length of the run of non-whitespace beginning at
// pos, zero when whitespace begins there.
func wordRun(s string, pos int) int {
	n := 0
	for pos+n < len(s) {
		r, size := utf8.DecodeRuneInString(s[pos+n:])
		if unicode.IsSpace(r) {
			break
		}
		n += size
	}
	return n
}

// matchesFilters reports whether e satisfies every filter (a repeated key is
// therefore an AND: two "type:" filters both must hold, so they are jointly
// unsatisfiable rather than last-wins).
func (e *entry) matchesFilters(filters []Filter) bool {
	for _, f := range filters {
		if !e.matchesFilter(f) {
			return false
		}
	}
	return true
}

// matchesFilter reports whether e satisfies one filter. type compares the
// folded copy; draft asks the flag, which Parse reads only as true or false;
// folder is a rel_path prefix taken one directory name at a time, so
// "folder:Writing" matches "Writing/x.md" and "writing/x.md", but never
// "Writing-old/x.md".
func (e *entry) matchesFilter(f Filter) bool {
	switch f.Key {
	case filterType:
		return e.noteTypeFold == f.Value
	case filterDraft:
		return e.draft == (f.Value == "true")
	default:
		return withinFolder(e.relPath, f.Value)
	}
}

// withinFolder reports whether relPath is folder itself or sits under it. Both
// sides are cut at their own "/" first and the directory names are folded one
// by one, so case and width still meet inside a name while a name that carries
// a fullwidth solidus stays one directory rather than reading as a parent and a
// child. Folding the two paths whole and looking for a "/" cannot tell those
// apart, since the fold narrows that character to a separator the vault never
// wrote.
func withinFolder(relPath, folder string) bool {
	names := strings.Split(relPath, "/")
	want := strings.Split(folder, "/")
	if len(want) > len(names) {
		return false
	}
	for i, name := range want {
		if Fold(name) != Fold(names[i]) {
			return false
		}
	}
	return true
}

// result is everything a row says about a hit but its passage.
func (h hit) result(metadataAvailable bool) Result {
	e := h.entry
	declared := metadataAvailable && e.metadataCapable
	r := Result{
		RelPath:  e.relPath,
		Title:    e.title,
		Draft:    e.draft && declared,
		Alias:    h.alias,
		Tag:      h.tag,
		Language: e.language,
	}
	if declared {
		r.NoteType = e.noteType
	}
	return r
}

// passage writes where a body match lands and what is shown of it. Words of a
// query that stand side by side in one block are the place it asks for, so the
// earliest of them alone is taken only where they never do.
func (e *entry) passage(tokens []string, r *Result) {
	r.Landing, r.Lead = Landing{}, Lead{}
	if len(tokens) > 1 {
		phrase := []string{strings.Join(tokens, " ")}
		if at := e.landing(phrase); at.Start != "" && at.End == "" {
			r.Landing, r.Lead = at, e.lead(phrase, tokens)
		}
	}
	if r.Landing.Start == "" {
		r.Landing = e.landing(tokens)
	}
	if len(r.Lead.Runs) == 0 {
		r.Lead = e.lead(tokens, tokens)
	}
}

// runesBefore returns the byte offset n characters back from off, and the start
// of the text when there are fewer than n. It walks characters rather than
// subtracting bytes so the window is the same size to every reader.
func runesBefore(s string, off, n int) int {
	if off > len(s) {
		off = len(s)
	}
	for range n {
		if off <= 0 {
			return 0
		}
		_, size := utf8.DecodeLastRuneInString(s[:off])
		off -= size
	}
	return off
}

// runesAfter returns the byte offset n characters forward from off, and the end
// of the text when there are fewer than n.
func runesAfter(s string, off, n int) int {
	if off < 0 {
		off = 0
	}
	for range n {
		if off >= len(s) {
			return len(s)
		}
		_, size := utf8.DecodeRuneInString(s[off:])
		off += size
	}
	return off
}

// earliest returns the folded byte range of the token a result lands on: the
// earliest hit in prose, or in a code block where the words live only there.
// start is < 0 when no token occurs.
func (e *entry) earliest(tokens []string) (start, end int) {
	start, codeStart, codeEnd := -1, -1, 0
	for _, t := range tokens {
		for at := 0; ; {
			i, stop := phraseIndex(e.plainFold, t, at)
			if i < 0 || start >= 0 && i >= start {
				break
			}
			if !e.blocks[e.blockAtFold(i)].Code {
				start, end = i, stop
				break
			}
			if codeStart < 0 || i < codeStart {
				codeStart, codeEnd = i, stop
			}
			at = max(stop, i+1)
		}
	}
	if start < 0 {
		return codeStart, codeEnd
	}
	return start, end
}

// wordEdgeBudget bounds how far a boundary may move to keep a word whole. A
// date or an identifier fits inside it; a run longer than this is not a word
// anyone is reading as one, and the window matters more than it does.
const wordEdgeBudget = 24

// wholeWordStart moves a passage's opening boundary back to the start of a word
// the cut fell into, so a date arrives as 2026-07-30 rather than 026-07-30. Only
// runs of ASCII letters and digits are treated this way, since CJK prose has no
// word boundary to respect. It moves outward, since forward leaves a fragment.
func wholeWordStart(s string, i int) int {
	if i <= 0 || i >= len(s) {
		return i
	}
	if !isWordByte(s[i-1]) || !isWordByte(s[i]) {
		return i
	}
	j := i
	for j > 0 && isWordByte(s[j-1]) && i-j < wordEdgeBudget {
		j--
	}
	if j > 0 && isWordByte(s[j-1]) {
		// The run outran the budget, so it is not a word worth keeping whole;
		// step off its tail instead of dragging it in.
		for i < len(s) && isWordByte(s[i]) {
			i++
		}
		return i
	}
	return j
}

// wholeWordEnd is the same adjustment at the closing boundary.
func wholeWordEnd(s string, i int) int {
	if i <= 0 || i >= len(s) {
		return i
	}
	if !isWordByte(s[i-1]) || !isWordByte(s[i]) {
		return i
	}
	j := i
	for j < len(s) && isWordByte(s[j]) && j-i < wordEdgeBudget {
		j++
	}
	if j < len(s) && isWordByte(s[j]) {
		for i > 0 && isWordByte(s[i-1]) {
			i--
		}
		return i
	}
	return j
}

// isWordByte reports whether b belongs to a run the reader reads as one thing.
// Hyphen and underscore are in it because the runs that arrive mangled are dates
// and identifiers, which splitting at the punctuation would cut to their tail.
func isWordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '-' || b == '_'
}

// Run is a stretch of a piece of text, whether the query matched it, and, in an
// excerpt, whether the page strikes it through. The runs of one text cover it
// exactly once, in order.
type Run struct {
	Text    string
	Hit     bool
	Deleted bool
}

// MarkHits cuts a piece of text into the stretches that matched and those that did
// not, so a page can show why a result is here. The same cut serves the lead,
// the title, the path, and any other name a note can match by. Matching is
// done on the folded form while the runs carry slices of the original text,
// and overlapping matches merge into one mark.
func MarkHits(text string, tokens []string) []Run {
	covered := hitBytes(text, tokens)
	if covered == nil {
		return nil
	}
	var runs []Run
	start := 0
	for i := 1; i <= len(text); i++ {
		if i < len(text) && covered[i] == covered[start] {
			continue
		}
		runs = append(runs, Run{Text: text[start:i], Hit: covered[start]})
		start = i
	}
	return runs
}

// hitBytes marks each byte of text the query matched, or is nil where none is.
func hitBytes(text string, tokens []string) []bool {
	if text == "" || len(tokens) == 0 {
		return nil
	}
	fold, src := foldWithSourceOffsets(text)
	covered := make([]bool, len(text))
	found := false
	for _, t := range tokens {
		if t == "" {
			continue
		}
		for at := 0; at <= len(fold); {
			i, stop := phraseIndex(fold, t, at)
			if i < 0 {
				break
			}
			for j := src[i]; j < src[stop]; j++ {
				covered[j] = true
			}
			found = true
			at = max(stop, i+1)
		}
	}
	if !found {
		return nil
	}
	return covered
}
