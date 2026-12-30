package render

import (
	"fmt"
	"hash/fnv"
	"html"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/koopa0/yomihon/internal/figure"
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// unwrittenTarget renders a link whose target does not exist yet, saying which
// name failed both in a title a pointer reveals and in offscreen text a reader
// who is listening receives. heading is the section name the fragment parsed
// to; when present the explanation says so, since otherwise a shorter name than
// the one the author typed is reported failing with nothing saying why.
func unwrittenTarget(target, display, heading string, lang wording.Lang) string {
	fmtString := wording.UnwrittenTargetFmt
	if NamesAFile(target) {
		fmtString = wording.UnwrittenFileFmt
	}
	reason := fmt.Sprintf(fmtString.In(lang), target)
	if heading != "" {
		reason += fmt.Sprintf(wording.UnwrittenHeadingFmt.In(lang), heading)
	}
	return degradedSpan("wikilink-broken", display, reason, lang)
}

// NamesAFile reports whether a citation's target names a file rather than a
// note, so an absence can be described as what the author was reaching for. It
// recognises the extensions this program already reads and infers nothing wider
// from a dot: a note called "Go sync.Pool" is not a picture.
func NamesAFile(target string) bool {
	return IsPicture(target) || IsPDF(target)
}

// degradedSpan is the one shape every citation the page could not follow takes:
// the author's words, an explanation a pause reveals, and the same string again
// offscreen, so a pointer and a voice are never told different things.
func degradedSpan(class, display, reason string, lang wording.Lang) string {
	escaped := html.EscapeString(reason)
	return `<span class="` + class + `" title="` + escaped + `">` +
		html.EscapeString(display) + `<span class="` + offscreenNoteClass + `">` +
		html.EscapeString(wording.ParenOpen.In(lang)) + escaped +
		html.EscapeString(wording.ParenClose.In(lang)) + `</span></span>`
}

// titleOnlyTarget says the name reached a note's declared title, which is not a
// name a link follows. One holder is named and several are counted rather than
// listed, because this sentence is spoken aloud and a list of paths read
// mid-sentence follows nobody; the panel beside the article names them all.
func titleOnlyTarget(target, display string, held []string, lang wording.Lang) string {
	var reason string
	if len(held) == 1 {
		reason = fmt.Sprintf(wording.TitleOnlyTargetFmt.In(lang), target, held[0])
	} else {
		reason = fmt.Sprintf(wording.TitleOnlySeveralFmt.In(lang), target, len(held))
	}
	escaped := html.EscapeString(reason)
	return `<span class="wikilink-broken wikilink-title-only" title="` + escaped + `">` +
		html.EscapeString(display) + `<span class="` + offscreenNoteClass + `">` +
		html.EscapeString(wording.ParenOpen.In(lang)) + escaped + html.EscapeString(wording.ParenClose.In(lang)) + `</span></span>`
}

// ambiguousTarget says the name placed more than one file, and which, in both
// the pointer's pause and the offscreen text, from one source. The element
// stays non-interactive and takes no tab stop, since a focus stop that opened
// nothing would be an affordance in name only.
func ambiguousTarget(target, display string, candidates []string, lang wording.Lang) string {
	reason := fmt.Sprintf(wording.AmbiguousTargetFmt.In(lang), target, strings.Join(candidates, ", "))
	return degradedSpan("wikilink-ambiguous", display, reason, lang)
}

// offscreenNoteClass names the element an explanation is carried out of sight
// in. The heading scan removes elements of this name before reading a heading's
// words, so an explanation never becomes the name of the section around it.
const offscreenNoteClass = "y-offscreen"

// fragmentMiss says how a link's fragment failed to place. A missing block
// withdraws the address and the link leads to the whole note; a missing section
// keeps the address exactly as the author wrote it.
type fragmentMiss uint8

const (
	fragmentPlaced fragmentMiss = iota
	fragmentSectionMissing
	fragmentBlockMissing
)

// degradedLink renders a link whose note was found and whose fragment was not.
// It stays an anchor, because the address still leads somewhere real, and adds
// the reason the way an unwritten name carries its own: a title for whoever can
// point at it, an offscreen sentence for whoever is listening.
func degradedLink(href string, link graph.Wikilink, miss fragmentMiss, lang wording.Lang) string {
	reason := wording.BlockNotFound.In(lang)
	if miss == fragmentSectionMissing {
		reason = fmt.Sprintf(wording.SectionNotFoundFmt.In(lang), link.Heading)
	}
	escaped := html.EscapeString(reason)
	return `<a href="` + attributeEscaper.Replace(href) + `" class="wikilink wikilink-degraded" title="` + escaped + `">` +
		html.EscapeString(link.Display) + `<span class="` + offscreenNoteClass + `">` + html.EscapeString(wording.ParenOpen.In(lang)) + escaped + html.EscapeString(wording.ParenClose.In(lang)) + `</span></a>`
}

// The marker delimiters below are written by the placeholder builders and read
// back by the substitution pass, in one place so the two cannot drift.
const (
	blockMarkOpen   = "<!--yomihon-block:"
	blockMarkClose  = "-->"
	inlineMarkOpen  = "\ue000"
	inlineMarkClose = "\ue001"
	wideMarkOpen    = "\ue002"
	wideMarkClose   = "\ue003"
)

// blockPlaceholder is the reserved marker substituted into markdown source for
// first-party markup standing on its own line — a transclusion, a callout. An
// HTML comment is one indivisible raw node, so it arrives as a standalone block
// without the authored-HTML allowlist admitting a general-purpose element.
func blockPlaceholder(i int) string {
	return blockMarkOpen + strconv.Itoa(i) + blockMarkClose
}

// inlinePlaceholder is the marker for first-party markup that belongs inside a
// line — a rendered wikilink. It cannot be the comment above, because a comment
// opening a line is a markdown HTML block that swallows the paragraph. These are
// private-use code points, carried through as ordinary text and wrapped with the
// words beside them, delimited at both ends so no marker nests in another.
func inlinePlaceholder(i int) string {
	return inlineMarkOpen + strconv.Itoa(i) + inlineMarkClose
}

// blockMarkupPlaceholder is the marker for first-party markup found inside a
// line whose rendered form is a block — a transclusion's container written
// mid-sentence. It travels like the inline marker and the substitution pass then
// parts the paragraph around it, because a div left inside <p> makes a browser
// close the paragraph and orphan the rest of the sentence. Its delimiters are a
// second pair of private-use code points, unreadable as the first.
func blockMarkupPlaceholder(i int) string {
	return wideMarkOpen + strconv.Itoa(i) + wideMarkClose
}

// markerIsBlockShaped is the one decision of which marker pair an inline
// substitution travels under, asked by the pass that plants a marker and by the
// pass that redeems it. It reads the markup itself: every string substituted
// this way is renderer-written, and a div is the one block element any opens with.
func markerIsBlockShaped(markup string) bool {
	return strings.HasPrefix(markup, "<div")
}

// placeholderFor spells the marker an inline substitution is planted under,
// putting the index between the delimiter pair its markup's shape selects.
func placeholderFor(i int, markup string) string {
	if markerIsBlockShaped(markup) {
		return blockMarkupPlaceholder(i)
	}
	return inlinePlaceholder(i)
}

// inlinePlaceholderRunes are stripped from authored text before any real marker
// exists, since a note containing them could otherwise select or relocate
// renderer-owned markup. Unicode does assign them — they sit in the Private Use
// Area — but it assigns them no meaning: what one stands for is whatever a
// sender and a receiver agreed between themselves, and no writing system spells
// anything with them. So a note carrying one carries no word.
//
// It may still carry a picture. A private agreement is exactly what an icon
// font is, and a glyph pasted from one in this range is dropped wherever it
// stands — inside a fenced block and inside a code span too, where every other
// character survives as typed. Nothing readable is lost; something somebody
// could see is.
const inlinePlaceholderRunes = "\ue000\ue001\ue002\ue003"

// blockMarkupMarker matches one planted block-markup marker in rendered HTML.
// The runes are stripped from authored text before markers exist, so every
// occurrence is the renderer's own.
var blockMarkupMarker = regexp.MustCompile("\ue002\\d+\ue003")

// A tag that holds a planted marker, and a marker of either pair. Text and
// attributes are escaped, so a bare < or > only ever bounds a tag.
var (
	tagWithMarker = regexp.MustCompile("<[^<>\ue000\ue002]*[\ue000\ue002][^<>]*>")
	inlineMarker  = regexp.MustCompile("[\ue000\ue002](\\d+)[\ue001\ue003]")
)

// wordsInAttributes redeems the markers that stand inside a tag, as a link
// among a picture's words does. An attribute holds text, and markup spliced into
// it would end it and open attributes of the author's writing.
func wordsInAttributes(htmlOut string, inline []string) string {
	if len(inline) == 0 {
		return htmlOut
	}
	return tagWithMarker.ReplaceAllStringFunc(htmlOut, func(tag string) string {
		return inlineMarker.ReplaceAllStringFunc(tag, func(marker string) string {
			i, err := strconv.Atoi(inlineMarker.FindStringSubmatch(marker)[1])
			if err != nil || i >= len(inline) {
				return marker
			}
			return html.EscapeString(TextContent(inline[i]))
		})
	})
}

// substituteBlocks redeems every marker the preprocessing passes planted, in one
// walk over the rendered document, which prices a page at its length rather than
// at its length times its citation count. Each planted index is redeemed once, at
// its first occurrence, and only under the marker pair its markup's own shape
// selects; bytes that merely resemble a marker pass through as written. Redeemed
// markup is spliced and never rescanned.
func substituteBlocks(htmlOut string, blocks, inline []string) string {
	out, _ := substituteMarkedBlocks(htmlOut, &markers{blocks: blocks, inline: inline})
	return out
}

// substituteMarkedBlocks returns anchors only when their private marker is
// redeemed. Parsing may discard a definition or move a footnote, so planting
// an anchor alone establishes neither its presence nor its document order.
func substituteMarkedBlocks(htmlOut string, marks *markers) (rendered string, emitted []string) {
	blocks, inline := marks.blocks, marks.inline
	htmlOut = partParagraphsAtBlockMarkup(htmlOut)
	if len(blocks) == 0 && len(inline) == 0 {
		return htmlOut, nil
	}
	var out strings.Builder
	grown := len(htmlOut)
	for _, b := range blocks {
		grown += len(b)
	}
	for _, b := range inline {
		grown += len(b)
	}
	out.Grow(grown)

	usedBlock := make([]bool, len(blocks))
	usedInline := make([]bool, len(inline))
	pos := 0
	nextComment := strings.Index(htmlOut, blockMarkOpen)
	nextInline := strings.Index(htmlOut, inlineMarkOpen)
	nextWide := strings.Index(htmlOut, wideMarkOpen)
	splice := func(cand, end int, markup string) {
		out.WriteString(htmlOut[pos:cand])
		out.WriteString(markup)
		pos = end
	}
	for {
		cand := leftmostMark(nextComment, nextInline, nextWide)
		if cand < 0 {
			break
		}
		// Each family's cursor is re-aimed only past its own consumed or refused
		// opening. No family's opening delimiter occurs inside another's marker,
		// so redeeming one never steps over another's pending opening.
		switch cand {
		case nextComment:
			if markup, end, idx, ok := redeemBlockAt(htmlOut, cand, blocks, usedBlock); ok {
				splice(cand, end, markup)
				emitted = appendEmittedAnchor(emitted, marks.blockAnchors[idx])
			}
			nextComment = nextMark(htmlOut, blockMarkOpen, max(pos, cand+1))
		case nextInline:
			if markup, end, idx, ok := redeemInlineAt(htmlOut, cand, inline, usedInline, false); ok {
				splice(cand, end, markup)
				emitted = appendEmittedAnchor(emitted, marks.anchors[idx])
			}
			nextInline = nextMark(htmlOut, inlineMarkOpen, max(pos, cand+1))
		default:
			if markup, end, idx, ok := redeemInlineAt(htmlOut, cand, inline, usedInline, true); ok {
				splice(cand, end, markup)
				emitted = appendEmittedAnchor(emitted, marks.anchors[idx])
			}
			nextWide = nextMark(htmlOut, wideMarkOpen, max(pos, cand+1))
		}
	}
	out.WriteString(htmlOut[pos:])
	return out.String(), emitted
}

// appendEmittedAnchor leaves ordinary inline markup out of the anchor list.
func appendEmittedAnchor(emitted []string, id string) []string {
	if id != "" {
		return append(emitted, id)
	}
	return emitted
}

// leftmostMark picks the leftmost pending marker opening among the three
// families, each -1 when its family has no further occurrence; -1 means the
// document holds no candidate at all.
func leftmostMark(a, b, c int) int {
	best := a
	if b >= 0 && (best < 0 || b < best) {
		best = b
	}
	if c >= 0 && (best < 0 || c < best) {
		best = c
	}
	return best
}

// nextMark reports where a family's opening delimiter next occurs at or after
// from, -1 when it never does again.
func nextMark(doc, open string, from int) int {
	i := strings.Index(doc[from:], open)
	if i < 0 {
		return -1
	}
	return from + i
}

// markerIndex reads the planted index and closing delimiter completing a marker
// whose opening delimiter ends just before after. The builders write canonical
// decimal, so any other spelling is document text that happens to open like a
// marker and names none. end is the offset just past the closer, relative to after.
func markerIndex(after, closing string) (idx, end int, ok bool) {
	w := 0
	for w < len(after) && '0' <= after[w] && after[w] <= '9' {
		w++
	}
	if w == 0 || w > 9 || (after[0] == '0' && w > 1) {
		return 0, 0, false
	}
	if !strings.HasPrefix(after[w:], closing) {
		return 0, 0, false
	}
	for _, c := range []byte(after[:w]) {
		idx = idx*10 + int(c-'0')
	}
	return idx, w + len(closing), true
}

// redeemBlockAt redeems the block marker opening at cand when it completes
// with an index that was planted and not yet redeemed, marking it redeemed
// and returning its markup with the document offset just past the marker.
func redeemBlockAt(doc string, cand int, blocks []string, used []bool) (markup string, end, index int, ok bool) {
	idx, n, matched := markerIndex(doc[cand+len(blockMarkOpen):], blockMarkClose)
	if !matched || idx >= len(blocks) || used[idx] {
		return "", 0, 0, false
	}
	used[idx] = true
	return blocks[idx], cand + len(blockMarkOpen) + n, idx, true
}

// redeemInlineAt is redeemBlockAt for the two private-use marker pairs. wide
// selects the pair, and a marker redeems only when its markup's shape agrees, so
// an index travelling under one pair is never surrendered to the other.
func redeemInlineAt(doc string, cand int, inline []string, used []bool, wide bool) (markup string, end, index int, ok bool) {
	open, closing := inlineMarkOpen, inlineMarkClose
	if wide {
		open, closing = wideMarkOpen, wideMarkClose
	}
	idx, n, matched := markerIndex(doc[cand+len(open):], closing)
	if !matched || idx >= len(inline) || used[idx] || markerIsBlockShaped(inline[idx]) != wide {
		return "", 0, 0, false
	}
	used[idx] = true
	return inline[idx], cand + len(open) + n, idx, true
}

// partParagraphsAtBlockMarkup opens every paragraph around the block-markup
// markers it carries: the words before keep a paragraph, the marker stands
// between paragraphs, and the words after open another. A side that is only
// whitespace gets no paragraph. Only the bare <p> the markdown pass emits is
// read; a table cell or tight list item holds a div legally and is left alone,
// and so is a heading, where an excerpt in a section title has no meaning here.
func partParagraphsAtBlockMarkup(htmlOut string) string {
	if !strings.Contains(htmlOut, "\ue002") {
		return htmlOut
	}
	var out strings.Builder
	rest := 0
	for {
		open := strings.Index(htmlOut[rest:], "<p>")
		if open < 0 {
			break
		}
		open += rest
		closing := strings.Index(htmlOut[open:], "</p>")
		if closing < 0 {
			break
		}
		closing += open
		inner := htmlOut[open+len("<p>") : closing]
		out.WriteString(htmlOut[rest:open])
		if strings.Contains(inner, "\ue002") {
			writePartedParagraph(&out, inner)
		} else {
			out.WriteString(htmlOut[open : closing+len("</p>")])
		}
		rest = closing + len("</p>")
	}
	out.WriteString(htmlOut[rest:])
	return out.String()
}

// writePartedParagraph writes one paragraph's content with each block-markup
// marker set free between paragraph-wrapped runs of the remaining words.
func writePartedParagraph(out *strings.Builder, inner string) {
	last := 0
	for _, loc := range blockMarkupMarker.FindAllStringIndex(inner, -1) {
		writeParagraphSegment(out, inner[last:loc[0]])
		out.WriteString(inner[loc[0]:loc[1]])
		last = loc[1]
	}
	writeParagraphSegment(out, inner[last:])
}

// writeParagraphSegment wraps one run of a parted paragraph's words, and
// writes nothing for a run that holds no words to wrap.
func writeParagraphSegment(out *strings.Builder, segment string) {
	if strings.TrimSpace(segment) == "" {
		return
	}
	out.WriteString("<p>")
	out.WriteString(segment)
	out.WriteString("</p>")
}

var pipeTableLine = regexp.MustCompile(`^\s*\|.*\|\s*$`)

// fenceOpen reports whether line opens a fenced code block, with its marker
// byte ('`' or '~'), how many of that marker the opener used, and the trimmed
// info string. The open and the run length are the line scan's; the info
// string is this face's, because a mermaid fence is identified by what
// follows the marks.
func fenceOpen(line string) (marker byte, n int, info string, ok bool) {
	marker, n, ok = graph.FenceOpens(line)
	if !ok {
		return 0, 0, "", false
	}
	t := strings.TrimLeft(line, " \t")
	return marker, n, strings.TrimSpace(t[n:]), true
}

// fenceCloses reports whether line is a bare fence-close line for marker:
// once trimmed, every character is marker and there are at least openerLen
// of them. A shorter all-marker line is still fence content.
func fenceCloses(line string, marker byte, openerLen int) bool {
	return graph.FenceCloses(line, marker, openerLen)
}

// leadingSpace is the indentation a line carries, which a close this scan writes
// for that line's block has to repeat to stay inside the same container.
func leadingSpace(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

// looksRisky reports whether line contains one of the dialect patterns the
// preprocessing passes would otherwise convert — worth one warning when found
// inside a fence, never acted on.
func looksRisky(line string) bool {
	if strings.Contains(line, "[[") {
		return true
	}
	if calloutStartPattern.MatchString(line) {
		return true
	}
	return pipeTableLine.MatchString(line)
}

// preprocess is the single fence-aware, line-based pass that converts the
// Obsidian dialect elements goldmark's parser has no concept of — wikilinks,
// embeds, callouts, mermaid fences — before goldmark runs, treating fence contents
// as literal source. One note is one call, so the markup it plants is numbered
// once across everything that note holds. At most one risky-fence diagnostic is
// recorded per scan: a callout's body is scanned on its own, and a transcluded
// embed is a call of its own, so each has its own budget.
func (r *Pipeline) preprocess(body string, address []string, allowEmbed embedPolicy, col *collector) (out string, marks *markers) {
	st := &preprocessState{
		lines:   strings.Split(body, "\n"),
		address: address,
		quoted:  r.indentedCodeLines(body),
		marks:   &markers{},
	}
	r.scan(st, allowEmbed, col)
	// Joined as scanned rather than through source: nothing follows a note's own
	// last line, so a block still open there has nothing left to swallow and the
	// end of the document ends it. Writing a close here would put a line the
	// author never typed into their last block.
	return strings.Join(st.kept, "\n"), st.marks
}

// scan reads st's lines to their end, consuming each dialect construct it
// recognizes and keeping every other line as its author wrote it.
func (r *Pipeline) scan(st *preprocessState, allowEmbed embedPolicy, col *collector) {
	st.kept = make([]string, 0, len(st.lines))
	// Whether a code span owns each line's address is read from the run around
	// it, so it is answered for the whole body in one pass. Asked line by line it
	// would read a run of addressed lines once per line.
	owned := CodeSpanOwnedAddresses(st.address)
	// A consumed unknown opener may hold the backtick that owns a body's
	// caret. Removing that opener does not make the authored caret an address.
	for i := range min(len(st.owned), len(owned)) {
		owned[i] = owned[i] || st.owned[i]
	}
	st.owned = owned

	for st.i < len(st.lines) {
		switch {
		case st.inFence:
			scanFenceLine(st, col)
		// While an HTML block is still running, every line belongs to it: a fence
		// marker or a callout opener inside one is raw text, not the start of
		// anything, so neither pass may claim it.
		case st.htmlEnds == nil && tryOpenFence(st):
			// handled: either entered a fence, or fully consumed a
			// mermaid block — see tryOpenFence.
		case st.htmlEnds == nil && r.tryConsumeCallout(st, allowEmbed, col):
			// handled: a callout block was consumed.
		default:
			// An indented code block hands its line to the reader as written, so
			// a bracket pair on it is syntax being shown and stays as typed. The
			// address a line carries is read there all the same, because a code
			// block is somewhere in the note a reader can be sent to and the
			// adjudicator counts one written there. A block opener shown that way
			// is being displayed rather than opened, so it starts nothing this
			// scan would afterwards have to close.
			line := st.lines[st.i]
			if !st.quoted[st.i] {
				st.trackHTMLBlock(line)
				line = r.convertWikilinks(line, allowEmbed, col, &st.marks.inline)
			}
			// A transcluded body's blocks belong to the note it came from, so an
			// excerpt never takes an id on the page reading it; the line is still
			// classified so speech can drop the address. Embeds being allowed is
			// exactly the state of being the note's own text. Links convert first,
			// so a caret inside one is never read as an address. A code span is
			// the same kind of quoted text, asked of the author's own lines
			// because a span can run past the end of one; the answer does not
			// widen to indented code.
			if !st.owned[st.i] {
				line = markBlockAnchor(line, col.page, st.marks, allowEmbed == embedsAllowed)
			}
			st.kept = append(st.kept, line)
			st.i++
		}
	}
}

// markers is the table of renderer-written markup one note's preprocessing
// plants, kept apart from the scan that plants it because a callout's body is
// read by a nested scan and both number into this one table. An index therefore
// names the same markup wherever it was planted, which is what the substitution
// pass reads it as.
type markers struct {
	blocks []string
	inline []string
	// anchors binds a claimed block id to the inline marker that emits it.
	anchors map[int]string

	// blockAnchors binds an opening-line id to the shell marker that emits it.
	blockAnchors map[int]string

	// shells holds the markers of each callout's own markup: true for the one
	// that opens it and false for the one that closes it.
	shells map[int]bool
}

// plantBlock files markup that stands on its own line and answers with the
// index its marker carries.
func (m *markers) plantBlock(markup string) int {
	m.blocks = append(m.blocks, markup)
	return len(m.blocks) - 1
}

// plantShell is plantBlock for one half of a callout's markup.
func (m *markers) plantShell(markup string, opens bool) int {
	at := m.plantBlock(markup)
	if m.shells == nil {
		m.shells = make(map[int]bool)
	}
	m.shells[at] = opens
	return at
}

// preprocessState carries one scan's running state so the per-construct
// handlers below (fence, mermaid, callout) can share it without a long,
// repeated parameter list. A callout's body is read by a scan with a state of
// its own over that body's lines, sharing only the marker table.
type preprocessState struct {
	lines []string
	i     int

	// address holds these same lines with the blank-or-not shape their author
	// wrote, which is the only thing that bounds the run the block-address pass
	// widens over. It is never rendered and never kept: the passes below read
	// lines, and only that pass reads this.
	address []string

	// quoted holds the lines an indented code block shows as written. It is
	// read once per body rather than per line, since answering it needs the
	// whole body's block structure.
	quoted map[int]bool

	// owned records address carets inside the original source's code spans,
	// including ownership inherited from a consumed unknown opener.
	owned []bool

	kept  []string
	marks *markers

	inFence   bool
	fenceByte byte
	fenceLen  int
	// htmlEnds matches the appearance that ends the HTML block this scan is
	// inside, nil when it is inside none.
	htmlEnds *regexp.Regexp
	// pendingClose is the whole line, its container's indentation included, that
	// would end whatever block the scan is currently inside. A fenced code block
	// and an HTML block both set it, and never both at once, since neither can
	// open inside the other. Empty when the scan is inside no such block.
	pendingClose       string
	riskyFenceReported bool
}

// source is the scanned lines as one piece of markdown, with any block the scan
// never left closed off at the end. A callout's body is written inside a
// blockquote, and a block inside one is closed by the end of that quote; the
// body's source is laid into the note's own, so a block left open would read on
// past it and take the rest of the note — the renderer's own closing markup
// included — as its own content. Only a caller that lays this source in front
// of more text needs that; the note's own scan joins its lines untouched.
func (st *preprocessState) source() string {
	if st.pendingClose == "" {
		return strings.Join(st.kept, "\n")
	}
	closed := make([]string, 0, len(st.kept)+1)
	closed = append(closed, st.kept...)
	closed = append(closed, st.pendingClose)
	return strings.Join(closed, "\n")
}

// htmlBlockKinds is this package's copy of the kinds of HTML block a blank
// line does not end, taken once so the scan asks it line by line for nothing.
var htmlBlockKinds = graph.HTMLBlockKinds()

// trackHTMLBlock records whether line leaves an HTML block open. It only reads
// the line; what the line renders as is decided elsewhere, so noticing a block
// here changes nothing about the page unless the scan stops while one is open.
//
// It asks only the kinds a blank line does not end, which are the kinds a scan
// stopping mid-block has to be able to close: a callout's body is laid into its
// note with a blank line after it, which ends the other two. The comment and
// declaration kinds are asked on purpose. The marker this renderer plants to
// close a callout happens to end both today, through the "-->" and ">" in its
// spelling, and that would stop the moment the marker were respelled.
func (st *preprocessState) trackHTMLBlock(line string) {
	if st.htmlEnds != nil {
		if st.htmlEnds.MatchString(line) {
			st.htmlEnds, st.pendingClose = nil, ""
		}
		return
	}
	for i := range htmlBlockKinds {
		kind := &htmlBlockKinds[i]
		opener := kind.Opens.FindStringIndex(line)
		if opener == nil {
			continue
		}
		// The end may stand on the opening line, which is where every read-aloud
		// marker and every marker this renderer plants ends.
		if kind.Ends.MatchString(line[opener[1]:]) {
			return
		}
		st.htmlEnds = kind.Ends
		st.pendingClose = leadingSpace(line) + kind.Closing
		return
	}
}

// scanFenceLine handles one line while st.inFence is true: it either closes the
// fence or is fence content, checked once for a risky-looking pattern.
func scanFenceLine(st *preprocessState, col *collector) {
	line := st.lines[st.i]
	switch {
	case fenceCloses(line, st.fenceByte, st.fenceLen):
		st.inFence, st.pendingClose = false, ""
	case !st.riskyFenceReported && looksRisky(line):
		st.riskyFenceReported = true
		col.report(&Diagnostic{
			Kind:    DiagRiskyFence,
			Message: "wikilink/callout/table syntax found inside a fenced code block; left untouched",
		})
	}
	st.kept = append(st.kept, line)
	st.i++
}

// tryOpenFence opens a fence at the current line and reports whether the line was
// a fence opener. A ```mermaid fence is instead consumed whole by consumeMermaid,
// never left open for scanFenceLine.
func tryOpenFence(st *preprocessState) bool {
	marker, n, info, ok := fenceOpen(st.lines[st.i])
	if !ok {
		return false
	}
	if strings.EqualFold(info, "mermaid") {
		consumeMermaid(st, marker, n)
		return true
	}
	// A close of this scan's own writing has to look like the opener: as many
	// marker characters, since a shorter run does not close a longer fence, and
	// the same indentation, since a fence opened inside a list item is closed
	// from inside that item — a close at the margin ends the item instead and
	// opens a fence of its own.
	st.inFence, st.fenceByte, st.fenceLen = true, marker, n
	st.pendingClose = leadingSpace(st.lines[st.i]) + strings.Repeat(string(marker), n)
	st.kept = append(st.kept, st.lines[st.i])
	st.i++
	return true
}

// diagramKey names a diagram by its source, in hexadecimal so a stylesheet can
// select on it without escaping. The browser remembers how tall it drew each
// diagram under this name, so a page that comes back is laid out with the
// diagram already at that height.
func diagramKey(source string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(source)) // best-effort: a hash.Hash64 write never fails
	return strconv.FormatUint(h.Sum64(), 16)
}

// CarriesDiagrams reports whether rendered HTML holds a diagram the browser will
// draw, which is what makes a page worth telling the browser how tall it drew
// them last time. Only the placeholder consumeMermaid writes counts: an authored
// tag of the same class reaches the page escaped.
func CarriesDiagrams(htmlOut string) bool {
	return strings.Contains(htmlOut, `<div class="mermaid-diagram" data-mermaid-key="`)
}

// consumeMermaid consumes a ```mermaid fence up to and including its closing
// fence and replaces the block with a div.mermaid-diagram placeholder carrying
// the raw source twice: HTML-escaped as the element's text, which is what a
// reader without scripting sees, and URL-encoded in data-mermaid-code, whose
// charset needs no further attribute escaping. The browser side decodes that
// attribute and replaces the content with the rendered diagram. The
// placeholder stands on a plate (diagramPlate).
func consumeMermaid(st *preprocessState, marker byte, openerLen int) {
	st.i++
	start := st.i
	for st.i < len(st.lines) && !fenceCloses(st.lines[st.i], marker, openerLen) {
		st.i++
	}
	src := strings.Join(st.lines[start:st.i], "\n")
	if st.i < len(st.lines) {
		st.i++ // consume the closing fence line
	}
	//nolint:gocritic // sprintfQuotedString false positive: the quotes are HTML attribute syntax, not Go string quoting; url.QueryEscape's output charset (letters, digits, "-_.~%+") never needs further escaping
	block := diagramPlate(src, fmt.Sprintf(
		`<div class="mermaid-diagram" data-mermaid-key="%s" data-mermaid-code="%s">%s</div>`,
		diagramKey(src),
		url.QueryEscape(src),
		html.EscapeString(src),
	))
	st.kept = append(st.kept, "", blockPlaceholder(st.marks.plantBlock(block)), "")
}

// tryConsumeCallout consumes a callout block starting at the current line. An
// unrecognized type keeps its diagnostic and uses the neutral note shell.
func (r *Pipeline) tryConsumeCallout(st *preprocessState, allowEmbed embedPolicy, col *collector) bool {
	// A line an indented code block holds is shown as written, so a callout
	// opener on it is syntax on display: neither a callout nor an unknown type.
	if st.quoted[st.i] {
		return false
	}
	typ, fold, title, ok := calloutStart(st.lines[st.i])
	if !ok {
		return false
	}
	bucket, defaultTitle := calloutBucketOf(typ)
	if bucket == bucketUnknown {
		col.report(&Diagnostic{
			Kind:    DiagUnknownCallout,
			Target:  typ,
			Message: fmt.Sprintf("unknown callout type %q; rendered as a neutral callout", typ),
		})
	}
	if _, labelled := calloutLabel(typ, bucket); title == "" && col.page.names == nil && (!labelled || !namesItsLabel(typ)) {
		title = defaultTitle
	}
	titleHTML, openingID := calloutTitleHTML(title, bucket, st.owned[st.i], col.page, allowEmbed)

	st.i++
	opened := st.i
	var bodyLines []string
	for st.i < len(st.lines) && strings.HasPrefix(strings.TrimSpace(st.lines[st.i]), ">") {
		if _, _, _, isNew := calloutStart(st.lines[st.i]); isNew {
			break
		}
		bodyLines = append(bodyLines, quotePrefix.ReplaceAllString(st.lines[st.i], ""))
		st.i++
	}

	// The two halves of the callout's own markup are planted as markers and the
	// body's source is laid between them, so the note's one parse sees the whole
	// of what its author wrote — a footnote reference and the definition it names
	// among it, wherever either was written. The body is scanned by a scan of its
	// own because it has its own fence state, its own reading of which lines an
	// indented code block shows as written, and its own diagnostic budget; the
	// two scans plant into one marker table.
	open, closing := calloutShell(bucket, typ, fold, calloutOpening(typ, bucket, col.page.lang), titleHTML)
	openMark := st.marks.plantShell(open, true)
	if openingID != "" {
		if st.marks.blockAnchors == nil {
			st.marks.blockAnchors = make(map[int]string)
		}
		st.marks.blockAnchors[openMark] = openingID
	}
	bodySource := strings.Join(bodyLines, "\n")
	body := &preprocessState{
		lines: bodyLines,
		// Taking the quote marker off a line that carried nothing else leaves
		// it empty, and the author did write something there, so the body's
		// geometry is the note's own for these lines rather than what the cut
		// left.
		address: blockAddressLines(st.address[opened:st.i], bodySource),
		quoted:  r.indentedCodeLines(bodySource),
		marks:   st.marks,
	}
	if bucket == bucketUnknown {
		body.owned = st.owned[opened:st.i]
	}
	r.scan(body, allowEmbed, col)
	closeMark := st.marks.plantShell(closing, false)

	st.kept = append(st.kept, "", blockPlaceholder(openMark), "", body.source(), "", blockPlaceholder(closeMark), "")
	return true
}

// calloutTitleHTML writes a callout's title. An unknown type's opening line
// keeps the address it can carry as an anchor; a known type's cannot carry
// one, and an address written there is syntax with nowhere to go, so it is not
// in the title. A caret a code span holds is the author's text.
func calloutTitleHTML(title string, bucket calloutBucket, owned bool, page *composition, allowEmbed embedPolicy) (markup, id string) {
	switch {
	case owned:
		return html.EscapeString(title), ""
	case bucket == bucketUnknown:
		return calloutOpeningTitle(title, page, allowEmbed)
	}
	trimmed, m := blockAddressIn(title)
	if m == nil {
		return html.EscapeString(title), ""
	}
	return html.EscapeString(strings.TrimRight(trimmed[:m[2]], " \t")), ""
}

// calloutOpeningTitle preserves an unknown opening's address while treating
// the authored title as literal text. Its span is written directly into the
// shell because inserted marker markup is not scanned for further markers.
func calloutOpeningTitle(title string, page *composition, allowEmbed embedPolicy) (markup, id string) {
	trimmed, m := blockAddressIn(title)
	if m == nil {
		return html.EscapeString(title), ""
	}
	anchor, id := blockAnchorSpan(trimmed[m[2]:m[3]], page, allowEmbed == embedsAllowed)
	return html.EscapeString(trimmed[:m[2]]) + anchor + html.EscapeString(title[len(trimmed):]), id
}

// convertWikilinks scans one source line for [[...]] and ![[...]] and replaces
// each with its rendered form.
func (r *Pipeline) convertWikilinks(text string, allowEmbed embedPolicy, col *collector, inline *[]string) string {
	// A code span is quoted text: the author is showing what a wikilink looks
	// like, not making one. Converting it would print a placeholder in place of
	// the syntax and report a broken link the author never wrote.
	spans := codeSpanRanges(text)
	return replaceOutside(text, spans, func(token graph.WikilinkToken, m string) string {
		embed := token.Embed
		// A backslash escape is the author writing the syntax to be shown, not
		// followed, so the match is left to goldmark's own escape handling. The
		// same rule decides what the adjudicator counts as a citation.
		if graph.EscapedWikilinkAt(text, token.Open()) {
			return m
		}
		link, ok := graph.ParseWikilink(token.Inner)
		localHeading := !ok && !embed && link.Heading != "" && link.Block == "" && vault.IsMarkdown(col.relPath)
		if localHeading && link.Display == "" {
			link.Display = "#" + link.Heading
		}
		if !ok && !localHeading {
			// Local blocks and embeds keep their plain-text fallback. Only a
			// same-note heading is a page link without a cross-file target.
			return html.EscapeString(link.Display)
		}
		if col.page.names != nil {
			linkHTML := col.namedLink(token.Inner, link, embed)
			*inline = append(*inline, linkHTML)
			return placeholderFor(len(*inline)-1, linkHTML)
		}
		if embed {
			embedHTML := r.renderEmbed(link, m, allowEmbed, col)
			*inline = append(*inline, embedHTML)
			return placeholderFor(len(*inline)-1, embedHTML)
		}
		linkHTML := r.renderWikilink(link, col)
		*inline = append(*inline, linkHTML)
		return placeholderFor(len(*inline)-1, linkHTML)
	})
}

// namedLink is a link or an embed where only the words are wanted: the words a
// link shows, or a picture's place for an embed. What the author wrote inside
// the brackets is kept aside where the words do not say it.
func (c *collector) namedLink(inner string, link graph.Wikilink, embed bool) string {
	if embed || link.Aliased {
		*c.page.names = append(*c.page.names, strings.ReplaceAll(inner, "|", " "))
	}
	if embed {
		return `<img alt="">`
	}
	return `<a>` + html.EscapeString(link.Display) + `</a>`
}

// replaceOutside applies fn to every wikilink lying wholly outside the given
// ranges, leaving everything else byte-identical. fn receives the link
// alongside the matched bytes.
func replaceOutside(text string, skip [][2]int, fn func(token graph.WikilinkToken, m string) string) string {
	var out strings.Builder
	last := 0
	for _, token := range graph.WikilinkTokens(text) {
		if withinAny(skip, token.Start, token.End) {
			continue
		}
		out.WriteString(text[last:token.Start])
		out.WriteString(fn(token, text[token.Start:token.End]))
		last = token.End
	}
	out.WriteString(text[last:])
	return out.String()
}

// withinAny reports whether the half-open range start..end lies wholly inside one
// of the given ranges, so the rewrite pass and the embed scan ignore one set of
// quoted text rather than each keeping an answer.
func withinAny(ranges [][2]int, start, end int) bool {
	for _, r := range ranges {
		if start >= r[0] && end <= r[1] {
			return true
		}
	}
	return false
}

// escapedVaultPath percent-escapes each segment of a vault-relative path on its
// own, leaving "/" as the separator, so a literal slash inside a segment can
// never be read as one and the route patterns receive the path they expect.
func escapedVaultPath(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}

// notesHref builds the reading page's URL for a vault-relative path.
func notesHref(p string) string {
	return "/notes/" + escapedVaultPath(p)
}

// rawHref builds the raw-bytes URL for a vault-relative path — the route a
// browser fetches when the file itself, not a page about it, is wanted.
func rawHref(p string) string {
	return "/raw/" + escapedVaultPath(p)
}

// foldersHref builds the browse-page URL for a vault-relative folder. It is
// the address the folder shelf itself links to, so a link written to a folder
// lands where the shelf would send the reader.
func foldersHref(dir string) string {
	return "/folders/" + escapedVaultPath(dir)
}

// sectionHref is notesHref plus the place inside the destination a link named.
// What it returns is a URL, which the attribute it goes into escapes on its own.
// A section's fragment is built by the same call that stamps the destination's
// heading ids; a block address takes precedence when the author
// wrote both, and is percent-escaped.
// Only the block scan is authoritative, so a block it cannot find is withdrawn,
// while a section address always survives and a miss is reported only when a
// second, generous scan agrees the name is nowhere. Nothing is claimed about an
// uncaptured body, and anything that is not a note gets no fragment at all.
func (r *Pipeline) sectionHref(relPath string, link graph.Wikilink, col *collector) (string, fragmentMiss) {
	href := notesHref(relPath)
	localPage := link.Target == "" && relPath == col.relPath && col.onPage
	if localPage {
		href = ""
	}
	if !vault.IsMarkdown(relPath) {
		return href, fragmentPlaced
	}
	switch {
	case link.Block != "":
		address := "^" + link.Block
		body, ok := r.transclusions.Transclusion(relPath)
		if !ok {
			return href, fragmentPlaced
		}
		// A probe into another note reports only on the address it came to
		// check. Whatever that note's own markers do is its own page's news.
		strippedTarget, _ := stripBody(body)
		if _, found := blockSlice(strippedTarget, link.Block); !found {
			col.report(&Diagnostic{
				Kind:    DiagLinkFragmentMissing,
				Target:  link.Target,
				Block:   link.Block,
				Message: fmt.Sprintf("no block in %q matched %q; the link leads to the note itself", relPath, address),
			})
			return href, fragmentBlockMissing
		}
		return href + "#" + url.PathEscape(blockAnchorID(address)), fragmentPlaced
	case link.Heading != "":
		return r.headingHref(relPath, href, localPage, link, col)
	}
	return href, fragmentPlaced
}

// headingHref uses a path's assigned leaf id and a single name's existing
// generous reading, then the GitHub spelling of a heading's anchor as a second
// look at a name neither found. Missing headings keep the authored address in
// every case.
func (r *Pipeline) headingHref(relPath, href string, localPage bool, link graph.Wikilink, col *collector) (string, fragmentMiss) {
	addressed := href + "#" + graph.SectionID(link.Heading)
	if col.page.headingLookup {
		return addressed, fragmentPlaced
	}
	body, ok := r.transclusions.Transclusion(relPath)
	if localPage {
		body, ok = col.body, true
	}
	if !ok {
		return addressed, fragmentPlaced
	}
	var found bool
	if IsHeadingPath(link.Heading) {
		var id string
		id, found = r.headingPathLeaf(relPath, localPage, link.Heading, col)
		if found {
			addressed = href + "#" + id
		}
	} else if id, stamped := r.stampedHeadingID(relPath, localPage, link.Heading, col); stamped {
		// An id the page stamps is an address before it is a name, so it wins
		// over both readings below.
		addressed, found = href+"#"+id, true
	} else {
		stripped, _ := stripObsidianComments(body)
		_, matches := headingSlice(stripped, link.Heading)
		found = matches > 0 || headingAnchorMayExist(stripped, link.Heading) || r.embedBringsHeading(stripped, link.Heading)
	}
	if !found {
		// A fragment written the way GitHub spells one names a heading this
		// page stamps under another id, so the link is pointed at that id.
		var id string
		if id, found = githubAnchorIn(r.outlineFor(relPath, localPage, col), link.Heading); found {
			addressed = href + "#" + id
		}
	}
	if found {
		return addressed, fragmentPlaced
	}
	col.report(&Diagnostic{
		Kind:    DiagLinkSectionMissing,
		Target:  link.Target,
		Section: link.Heading,
		Message: fmt.Sprintf("no heading in %q matched %q; the address is left as written and may land at the top of the note", relPath, link.Heading),
	})
	return addressed, fragmentSectionMissing
}

// outlineFor is every heading the note a link lands in displays: the page being
// read when the link points into it, the destination's captured body otherwise.
func (r *Pipeline) outlineFor(relPath string, localPage bool, col *collector) []TOCEntry {
	if localPage {
		return r.hostOutline(col)
	}
	outline, _ := r.capturedOutline(relPath)
	return outline
}

// repeatedHeadingID is how an id this page stamps on a repeated name ends. Any
// other id is a heading's own words, which the name scan answers without
// drawing the destination's outline, so only a numbered fragment asks for it.
var repeatedHeadingID = regexp.MustCompile(`-\d+$`)

func (r *Pipeline) stampedHeadingID(relPath string, localPage bool, fragment string, col *collector) (id string, found bool) {
	if !repeatedHeadingID.MatchString(fragment) {
		return "", false
	}
	return stampedIn(r.outlineFor(relPath, localPage, col), fragment)
}

// stampedIn finds the heading whose stamped id is the fragment itself, folded
// the way an id is.
func stampedIn(outline []TOCEntry, fragment string) (id string, found bool) {
	want := graph.FoldFragment(fragment)
	for _, h := range outline {
		if h.ID == want {
			return h.ID, true
		}
	}
	return "", false
}

// AnchoredHeading is the id the destination stamps on the heading a fragment
// addresses as an id, or by the way GitHub spells the heading's anchor, so a
// check can be as quiet as the page it describes about a link the page follows.
func (r *Pipeline) AnchoredHeading(relPath, fragment string) (id string, found bool) {
	outline, ok := r.capturedOutline(relPath)
	if !ok {
		return "", false
	}
	if id, found = stampedIn(outline, fragment); found {
		return id, true
	}
	return githubAnchorIn(outline, fragment)
}

// githubAnchorIn finds the heading of outline a GitHub-style fragment names:
// its anchors are counted over the whole outline, because a repeated name's
// suffix depends on every heading before it.
func githubAnchorIn(outline []TOCEntry, fragment string) (id string, found bool) {
	if len(outline) == 0 {
		return "", false
	}
	names := make([]string, len(outline))
	for i, h := range outline {
		names[i] = h.Text
	}
	want := graph.FoldFragment(fragment)
	for i, anchor := range graph.GitHubAnchors(names) {
		if anchor == want {
			return outline[i].ID, true
		}
	}
	return "", false
}

// headingPathLeaf resolves a heading path within the page being read against
// that page's own body, and any other against the destination's captured one.
func (r *Pipeline) headingPathLeaf(relPath string, localPage bool, heading string, col *collector) (id string, found bool) {
	if localPage {
		return leafID(r.hostOutline(col), heading)
	}
	return r.HeadingPath(relPath, heading)
}

// renderWikilink renders a plain (non-embed) [[target|display]] as one open/close
// tag pair around escaped text, routed through a reserved placeholder so authored
// raw HTML and renderer-owned markup never share a trust decision. Only a name
// that placed exactly one file gets a fragment; a name placing several is not
// answered here, since this renderer never picks one of them.
func (r *Pipeline) renderWikilink(link graph.Wikilink, col *collector) string {
	if link.Target == "" {
		return r.resolvedWikilink(col.relPath, link, col)
	}
	res := r.idx.Resolve(link.Target)
	switch res.Kind {
	case graph.KindUnique:
		return r.resolvedWikilink(res.RelPath, link, col)
	case graph.KindAmbiguous:
		col.report(&Diagnostic{
			Kind: DiagWikilinkAmbiguous, Target: link.Target,
			Message: fmt.Sprintf("wikilink %q is ambiguous: %s", link.Target, strings.Join(res.Candidates, ", ")),
		})
		return ambiguousTarget(link.Target, link.Display, res.Candidates, col.page.lang)
	case graph.KindUnresolved:
		// The name found nothing, which is as far as the resolver goes: a title
		// is deliberately not a name a link follows. Whether it is nonetheless
		// some note's title changes the repair, so it changes what the page says.
		if held := r.titles.TitledBy(link.Target); len(held) > 0 {
			col.report(&Diagnostic{
				Kind: DiagWikilinkTitleOnly, Target: link.Target, Section: link.Heading,
				Message: fmt.Sprintf("wikilink %q names the title of: %s", link.Target, strings.Join(held, ", ")),
			})
			return titleOnlyTarget(link.Target, link.Display, held, col.page.lang)
		}
		col.report(&Diagnostic{
			Kind: DiagWikilinkBroken, Target: link.Target, Section: link.Heading,
			Message: fmt.Sprintf("wikilink %q does not resolve to any note or file", link.Target),
		})
		return unwrittenTarget(link.Target, link.Display, link.Heading, col.page.lang)
	default:
		panic("render: unknown graph.Kind: " + res.Kind.String())
	}
}

// resolvedWikilink renders a link to one known note, including the current
// body whose identity the caller already holds without a filename lookup.
func (r *Pipeline) resolvedWikilink(relPath string, link graph.Wikilink, col *collector) string {
	href, miss := r.sectionHref(relPath, link, col)
	if miss != fragmentPlaced {
		return degradedLink(href, link, miss, col.page.lang)
	}
	// A heading path's leaf id can carry a suffix the source never wrote, so a
	// preview of another note is told the authored path. A link within the page
	// is never previewed.
	preview := ""
	if IsHeadingPath(link.Heading) && link.Block == "" && strings.HasPrefix(href, "/notes/") {
		if _, captured := r.transclusions.Transclusion(relPath); captured && vault.IsMarkdown(relPath) {
			preview = ` data-preview-section="` + html.EscapeString(link.Heading) + `"`
		}
	}
	//nolint:gocritic // sprintfQuotedString false positive: the quotes are HTML attribute syntax, not Go string quoting; the href is percent-escaped as a URL and then escaped for the attribute, and the name is html.EscapeString'd
	return fmt.Sprintf(`<a href="%s" class="wikilink"%s>%s</a>`, attributeEscaper.Replace(href), preview, html.EscapeString(link.Display))
}

// renderEmbed renders ![[target]] for the parsed link. A unique markdown-note
// target is transcluded through the same pipeline, but only one level deep: with
// allowEmbed embedsDenied it renders as plain wikilink text instead. A fragment
// narrows the transclusion to the named section or block. A unique picture paints
// inline from the raw-bytes route; any other non-markdown target gets a labelled
// placeholder, and an ambiguous or unresolved one degrades like a broken link.
func (r *Pipeline) renderEmbed(link graph.Wikilink, source string, allowEmbed embedPolicy, col *collector) string {
	if allowEmbed == embedsDenied {
		// Transclusion stops one level down, so this excerpt's own citation is
		// shown as a link, and the excerpt around it says so once.
		col.report(&Diagnostic{
			Kind: DiagEmbedNotExpanded, Target: link.Target, Section: link.Heading,
			Message: fmt.Sprintf("embed of %q inside a transcluded body was rendered as a link", link.Target),
		})
		return r.renderWikilink(link, col)
	}

	target := link.Target
	res := r.idx.Resolve(target)
	switch res.Kind {
	case graph.KindUnresolved:
		col.report(&Diagnostic{
			Kind: DiagWikilinkBroken, Target: target, Section: link.Heading,
			Message: fmt.Sprintf("embed target %q does not resolve", target),
		})
		// The reader is told there is no such note, which a reload can deliver
		// news about exactly as an excerpt can: once someone writes the note,
		// this record is no longer what the render makes of the embed.
		col.page.transcluded = append(col.page.transcluded, transcludedExcerpt{
			absence: absentNote,
			path:    target,
		})
		return unwrittenTarget(target, source, link.Heading, col.page.lang)
	case graph.KindAmbiguous:
		col.report(&Diagnostic{
			Kind: DiagWikilinkAmbiguous, Target: target,
			Message: fmt.Sprintf("embed target %q is ambiguous: %s", target, strings.Join(res.Candidates, ", ")),
		})
		return ambiguousTarget(target, source, res.Candidates, col.page.lang)
	case graph.KindUnique:
		if IsPicture(res.RelPath) {
			return pictureEmbed(res.RelPath, link)
		}
		if figure.Is(res.RelPath) {
			state := r.figure(res.RelPath)
			return figureEmbed(res.RelPath, link, &state, col)
		}
		if !vault.IsMarkdown(res.RelPath) {
			return mediaStub(res.RelPath, col.page.lang)
		}
		body, ok := r.transclusions.Transclusion(res.RelPath)
		if !ok {
			col.report(&Diagnostic{
				Kind: DiagWikilinkBroken, Target: target,
				Message: fmt.Sprintf("embed target %q is unavailable in the captured generation", res.RelPath),
			})
			return degradedSpan("wikilink-broken", source, wording.EmbedUnreadable.In(col.page.lang), col.page.lang)
		}
		slice, matches := embedScope(link, res.RelPath, body, col)
		if matches == 0 {
			// The author named one place in the note and the note has no such
			// place, so nothing of it is shown: the block says which address
			// failed, and the provenance line is the way on to the note for a
			// reader who wants the rest. No words of the note reached the page,
			// so what is recorded is the absence itself, and an address written
			// into that note later moves the record off it.
			col.page.transcluded = append(col.page.transcluded, transcludedExcerpt{
				absence: absentAddress,
				path:    res.RelPath,
			})
			return `<div class="` + embedClass(true) + `">` + embedSourceLine(res.RelPath, col.page.lang) +
				withheldNotice(res.RelPath, fragmentOf(link), col.page.lang) + `</div>`
		}
		// The excerpt is recorded exactly as cut, at the one point where expansion
		// happens: the freshness stamp derives from these entries, so a wider or
		// narrower one would move for words the page never showed.
		col.page.transcluded = append(col.page.transcluded, transcludedExcerpt{
			path:    res.RelPath,
			matches: matches,
			slice:   slice,
		})
		inner := r.render(slice, res.RelPath, embedsDenied, col.page)
		col.diags = append(col.diags, inner.Diagnostics...)
		heldBack := false
		for _, d := range inner.Diagnostics {
			if d.Kind == DiagEmbedNotExpanded {
				heldBack = true
				break
			}
		}
		// An image inside a transcluded body was written relative to the note it
		// came from, so it is resolved here, where that path is still known.
		return `<div class="` + embedClass(false) + `">` + embedSourceLine(res.RelPath, col.page.lang) +
			repeatedNotice(link.Heading, matches, col.page.lang) + notExpandedNotice(heldBack, col.page.lang) +
			resolveAssetHrefs(inner.HTML, res.RelPath, r.files, col.page.lang, &col.diags) + `</div>`
	default:
		panic("render: unknown graph.Kind: " + res.Kind.String())
	}
}

// embedScope cuts a transcluded body to the section or block the embed's
// fragment named, with the one cut every excerpt is made with, and reports on
// the cut. An address the note does not answer to comes back with no matches
// and nothing cut: the author named one place, and the whole note would be a
// wider answer than the one they wrote. A section name the note carries more
// than once is cut at the first and counted, so the page can say which one it
// is showing. Where the excerpt's edges are unruled the narrower reading is
// taken. This is the only place a transcluded body's Obsidian %% comments come
// off, so no later pass can reopen a marker this one ruled literal.
func embedScope(link graph.Wikilink, resPath, body string, col *collector) (scoped string, matches int) {
	stripped, comments := stripBody(body)
	for _, diagnostic := range commentDiagnostics(comments) {
		col.report(&diagnostic)
	}
	scoped, matches = excerptOf(stripped, fragmentOf(link))
	switch {
	case matches == 0 && link.Block != "":
		col.report(&Diagnostic{
			Kind:    DiagEmbedFragmentMissing,
			Target:  link.Target,
			Block:   link.Block,
			Message: fmt.Sprintf("no block in %q matched %q; the excerpt is withheld", resPath, "^"+link.Block),
		})
	case matches == 0:
		col.report(&Diagnostic{
			Kind:    DiagEmbedFragmentMissing,
			Target:  link.Target,
			Section: link.Heading,
			Message: fmt.Sprintf("no heading in %q matched %q; the excerpt is withheld", resPath, link.Heading),
		})
	case matches > 1:
		col.report(&Diagnostic{
			Kind:    DiagEmbedFragmentRepeated,
			Target:  link.Target,
			Section: link.Heading,
			Message: fmt.Sprintf("%d headings in %q matched %q; the first is shown", matches, resPath, link.Heading),
		})
	}
	return scoped, matches
}

// embedClass marks the block an embed leaves behind when its fragment matched
// nothing, so a withheld excerpt is visible in the article rather than only in
// the diagnostics face.
func embedClass(withheld bool) string {
	if withheld {
		return "embed embed--withheld"
	}
	return "embed"
}

// saidClass is the class of what the interface says in place of an embed or
// beside it, which is no part of the note's words: it changes with the language
// the interface is read in.
const saidClass = "embed__said"

func said(markup string) string {
	return `<span class="` + saidClass + `">` + markup + `</span>`
}

// mediaStub stands where an embedded file the page cannot show inline would
// have been: the sentence saying so, carrying a link to the file's own page
// where it names it, so the reader is left a way to the thing they asked for.
// The sentence comes from the dictionary the rest of this article's own
// sentences come from, in the language the reader chose; it and the element
// around the file's name are this program's own bytes, while the name inside is
// the author's and is escaped.
func mediaStub(relPath string, lang wording.Lang) string {
	//nolint:gocritic // sprintfQuotedString false positive: the quotes are HTML attribute syntax, not Go string quoting; the href is percent-escaped as a URL and then escaped for the attribute, and the name is html.EscapeString'd
	named := fmt.Sprintf(`<a href="%s">%s</a>`,
		attributeEscaper.Replace(notesHref(relPath)), html.EscapeString(path.Base(relPath)))
	return `<div class="embed-media">` + said(fmt.Sprintf(wording.EmbedMediaFmt.In(lang), named)) + `</div>`
}

// embedSourceLine opens an excerpt with the name of the note its words came from,
// as a link there, because the page around it otherwise never says whose words
// these are. The name is the file's own, the one a citation resolves by.
func embedSourceLine(relPath string, lang wording.Lang) string {
	return `<p class="embed__source"><span class="` + saidClass + `" lang="` + lang.Tag() + `">` + html.EscapeString(wording.EmbedSourceFrom.In(lang)) + `</span>` +
		`<a href="` + attributeEscaper.Replace(notesHref(relPath)) + `">` + html.EscapeString(noteName(relPath)) + `</a></p>`
}

// withheldNotice states, where the excerpt would have stood, which address the
// note does not answer to. The diagnostics rail says so too, but it collapses
// on a narrow viewport, and a block that shows nothing says nothing about
// whether anything was asked for unless it says this.
func withheldNotice(relPath, fragment string, lang wording.Lang) string {
	return `<p class="embed__note" lang="` + lang.Tag() + `">` + said(html.EscapeString(ExcerptWithheld(relPath, fragment, lang))) + `</p>`
}

// repeatedNotice states, above the excerpt, that the fragment named a section the
// source note carries more than once and that the first is what follows, so a
// reader can tell a chosen excerpt from the only candidate. Nothing is said for a
// single match, which would drown the notice that matters.
func repeatedNotice(heading string, matches int, lang wording.Lang) string {
	if matches < 2 {
		return ""
	}
	return `<p class="embed__note" lang="` + lang.Tag() + `">` +
		said(html.EscapeString(fmt.Sprintf(wording.EmbedRepeatedHeadingFmt.In(lang), matches, heading))) +
		`</p>`
}

// notExpandedNotice states that a citation inside this excerpt was written as an
// embed and is shown as a link. It is said once for the excerpt, because the
// reason is a property of the excerpt rather than of any one link in it.
func notExpandedNotice(heldBack bool, lang wording.Lang) string {
	if !heldBack {
		return ""
	}
	return `<p class="embed__note" lang="` + lang.Tag() + `">` + said(html.EscapeString(wording.EmbedNotExpanded.In(lang))) + `</p>`
}

// headingAnchorMayExist reports whether any line of body could stamp the id a
// section address names. It is deliberately generous where headingSlice is exact,
// because its only job is to stop a miss being reported about a heading the page
// really carries: a false yes costs one unreported fragment, a false no tells a
// reader a section they can see is not there. Both ways of writing a heading
// count, an underlined paragraph included.
func headingAnchorMayExist(body, heading string) bool {
	want := graph.SectionID(heading)
	var paragraph []string
	for line := range strings.SplitSeq(body, "\n") {
		candidate := withoutQuoteAndListMarkers(line)
		if m := graph.ATXHeading.FindStringSubmatch(candidate); m != nil {
			if graph.SectionID(headingSourceText(m[2], len(m[1]))) == want {
				return true
			}
			paragraph = nil
			continue
		}
		// A row of dashes closing a paragraph underlines it rather than drawing a
		// rule, which is the order the page reads them in too.
		if len(paragraph) > 0 && graph.SetextUnderline.MatchString(candidate) {
			if graph.SectionID(headingSourceText(strings.Join(paragraph, "\n"), graph.SetextLevel(candidate))) == want {
				return true
			}
			paragraph = nil
			continue
		}
		if candidate == "" {
			paragraph = nil
			continue
		}
		paragraph = append(paragraph, candidate)
	}
	return false
}

// withoutQuoteAndListMarkers reduces a line to the text a heading could have been
// written as, removing nested quote markers and one list marker. The page keeps a
// heading inside both, so a scan stopping at either would miss ids it stamps.
func withoutQuoteAndListMarkers(line string) string {
	candidate := strings.TrimSpace(line)
	for graph.QuotedLine.MatchString(candidate) {
		candidate = strings.TrimSpace(strings.TrimPrefix(candidate, ">"))
	}
	if loc := graph.ListItemLine.FindString(candidate); loc != "" {
		candidate = strings.TrimSpace(candidate[len(loc):])
	}
	return candidate
}

// embedBringsHeading reports whether a heading absent from this body arrives
// inside one of the notes it embeds, which the scans reading one note's own source
// cannot see while the page stamps its id all the same. The walk goes exactly one
// level, the limit the render already has, and reads the source the way the pass
// that expands it will. Only a note can bring headings.
func (r *Pipeline) embedBringsHeading(body, heading string) bool {
	spans := codeSpanRanges(body)
	for _, token := range graph.WikilinkTokens(body) {
		if !token.Embed || withinAny(spans, token.Start, token.End) {
			continue
		}
		if graph.EscapedWikilinkAt(body, token.Open()) {
			continue
		}
		link, ok := graph.ParseWikilink(token.Inner)
		if !ok {
			continue
		}
		res := r.idx.Resolve(link.Target)
		if res.Kind != graph.KindUnique || !vault.IsMarkdown(res.RelPath) {
			continue
		}
		embedded, ok := r.transclusions.Transclusion(res.RelPath)
		if !ok {
			continue
		}
		stripped, _ := stripBody(embedded)
		if headingBroughtBy(link, stripped, heading) {
			return true
		}
	}
	return false
}

// headingBroughtBy reports whether the heading is inside the part of an embedded
// body the embed actually shows: a fragment narrows the excerpt, so a heading
// outside it never reaches the page, and a fragment matching nothing withholds
// the excerpt, so nothing of that body reaches the page at all. Both readings
// are the ones embedScope applies for display, from the same cut.
func headingBroughtBy(link graph.Wikilink, embedded strippedBody, heading string) bool {
	scoped, matches := excerptOf(embedded, fragmentOf(link))
	if matches == 0 {
		return false
	}
	if _, found := headingSlice(scoped, heading); found > 0 {
		return true
	}
	return headingAnchorMayExist(scoped, heading)
}
