// Package render answers three questions about one vault file, in one place so
// every face of the program answers them alike: how a note reads, what words it
// contributes to a search, and what kind of file it is. It reports what it
// cannot render rather than repairing it, and authored HTML is inert display
// input: the ruby subset survives, and executable markup is shown as text.
package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"sync"

	cjkfriendly "github.com/tats-u/goldmark-cjk-friendly/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/wording"
)

// Transclusions is the captured note-body set used by embed expansion. The
// concrete reading snapshot implements this narrow consumer-owned capability,
// so link resolution and transclusion bodies can come from one generation.
type Transclusions interface {
	Transclusion(path string) (body string, ok bool)
}

// Titles answers which notes declare a given title. A title is not a name a link
// resolves by, so this never affects resolution: it is how a page that already
// failed to resolve a name can say the note is there under a name links do not
// follow. It returns display names rather than paths, which is all a sentence needs.
type Titles interface {
	TitledBy(name string) []string
}

// Files answers what the vault has at one vault-relative path. The resolver's
// index cannot: it keys on names, so a picture of the same name in another
// folder would read as the one a note asked for.
//
// The question is "missing" rather than "present" because absent and unseen are
// different answers and only the implementor can tell them apart: the scan never
// walks a path with a hidden segment, so a picture under one is not gone, it is
// somewhere this reader does not look, and marking it missing would report the
// reader's own boundary as a fault in somebody's note.
//
// OutsideScan is the other half of that distinction, asked of a path a link
// names: whether the scan looks there at all. A link into such a place is left
// as written rather than rewritten to an address that cannot be served.
//
// IsDirectory is asked of a path the scan observed: whether it is a folder
// rather than a file, because a link to a folder belongs on the folder's page,
// and the raw-bytes route answers nothing for one.
type Files interface {
	MissingFile(path string) bool
	OutsideScan(path string) bool
	IsDirectory(path string) bool
}

// DiagnosticKind classifies one Diagnostic. All but one are raised by a pass
// in this package; DiagTitleTruncatedAtHash says where its own comes from.
type DiagnosticKind string

const (
	// DiagMarkdownBroken means a local Markdown path has no captured target.
	DiagMarkdownBroken DiagnosticKind = "markdown-broken"
	// DiagWikilinkBroken means a [[wikilink]] or ![[embed]] target does
	// not resolve to any note or file.
	DiagWikilinkBroken DiagnosticKind = "wikilink-broken"
	// DiagWikilinkAmbiguous means a target resolves to more than one
	// file; the candidates are listed, never guessed at.
	DiagWikilinkAmbiguous DiagnosticKind = "wikilink-ambiguous"

	// DiagWikilinkTitleOnly means the target names some note's declared title,
	// which is not a name a link resolves by, so the link is broken either way.
	// It is a separate kind because the repair is: nothing needs writing, and an
	// alias on the note the citation meant makes the existing link work.
	DiagWikilinkTitleOnly DiagnosticKind = "wikilink-title-only"

	// DiagUnknownCallout means a "> [!type]" callout's type is not one
	// of the recognized callout types; it was rendered as a neutral
	// note-style callout without dropping its body.
	DiagUnknownCallout DiagnosticKind = "unknown-callout"
	// DiagRiskyFence means a fenced code block's content looks like the
	// wikilink, callout or table syntax the dialect passes would otherwise
	// convert; it was left untouched. At most one per render call.
	DiagRiskyFence DiagnosticKind = "risky-fence"
	// DiagEmbedFragmentMissing means an embed named a section or block its
	// target's captured body does not contain, so nothing of that note is shown
	// and a notice stands where the excerpt would. The author named one place;
	// widening to the whole note would present a scope they never chose as
	// their own.
	DiagEmbedFragmentMissing DiagnosticKind = "embed-fragment-missing"
	// DiagEmbedFragmentRepeated means an embed named a section its target carries
	// more than once. The first is shown, and the count is reported because an
	// excerpt chosen from several looks exactly like the only one there was.
	DiagEmbedFragmentRepeated DiagnosticKind = "embed-fragment-repeated"
	// DiagEmbedNotExpanded means an embed written inside a transcluded body was
	// rendered as an ordinary link, since transclusion stops one level down.
	DiagEmbedNotExpanded DiagnosticKind = "embed-not-expanded"
	// The five reasons an embedded figure is not shown; FigureFinding maps a
	// figure.Refusal onto them. A placeholder stands where the frame would,
	// with the same note the findings rail carries, and none of the figure is
	// served. Detail holds what the note names.
	DiagFigureTooLarge       DiagnosticKind = "figure-too-large"
	DiagFigureEncoding       DiagnosticKind = "figure-encoding"
	DiagFigureNestedFrame    DiagnosticKind = "figure-nested-frame"
	DiagFigureLoadsElsewhere DiagnosticKind = "figure-loads-elsewhere"
	DiagFigureScriptOutside  DiagnosticKind = "figure-script-outside"
	// DiagLinkFragmentMissing means a plain link named a block its target's
	// captured body does not carry. The link is left leading to the note itself,
	// since an address the destination stamps no anchor for would promise a block
	// and land the reader somewhere else.
	DiagLinkFragmentMissing DiagnosticKind = "link-fragment-missing"
	// DiagLinkSectionMissing means a plain link named a section neither scan of
	// its target's captured body could find. The address is kept exactly as
	// written, because a heading id is stamped by a pass that sees headings these
	// scans do not, so a miss is a name they failed to find rather than one the
	// page is certain to lack. That is why it is a separate kind from a missing
	// block, which withdraws the author's address.
	DiagLinkSectionMissing DiagnosticKind = "link-section-missing"
	// DiagCommentUnclosed means a "%%" or "<!--" comment marker never met its
	// closer, so everything after it is hidden from the page. Obsidian hides it
	// too, so the words are not restored; the reader is told where the silence
	// begins.
	DiagCommentUnclosed DiagnosticKind = "comment-unclosed"
	// DiagCommentContainerUnclosed means an unpaired HTML comment hides the
	// remainder of its Markdown container; later containers remain visible.
	DiagCommentContainerUnclosed DiagnosticKind = "comment-container-unclosed"
	// DiagImageMissing means a note showed a picture from a path inside the
	// vault and the vault holds no file there. The image is left where the
	// author put it, marked the way an unwritten citation is: the page says the
	// same thing about a name with nothing behind it whether the author reached
	// for it with a link or with a picture.
	DiagImageMissing DiagnosticKind = "image-missing"
	// DiagFrontmatterTOML means the note opens with a block of TOML fields. The
	// block is no part of the body a render is given, so nothing here raises it.
	DiagFrontmatterTOML DiagnosticKind = "frontmatter-toml"
	// DiagRenderFailed means the markdown renderer returned an error. It is
	// normally unreachable, and kept so an extension that breaks that assumption
	// produces a visible diagnostic rather than a blank page.
	DiagRenderFailed DiagnosticKind = "render-failed"
	// DiagHighlightFailed means a fenced code block's highlighter timed out or
	// otherwise failed, so the block is shown as plain escaped text rather than
	// taking the rest of the note with it. Highlighting is decoration.
	DiagHighlightFailed DiagnosticKind = "highlight-failed"
)

// Diagnostic is one note about content yomihon could read but could not present
// the way its author probably meant. Display-only: yomihon reports, it never
// fixes or rejects. Deciding that something is worth surfacing is a rendering
// decision, which is why the set lives here and not beside the resolver — and
// why the one kind nothing here raises is declared here too, so that a surface
// has a single table to look a diagnostic up in and a single set of words to
// say it with.
type Diagnostic struct {
	Kind    DiagnosticKind
	Target  string // the offending wikilink target / callout type / etc.
	Message string // human-readable

	// Section and Block carry the two halves of an address a link wrote after
	// "#", so a panel can say how the link was read; Target stays the bare name,
	// which is what other readers of that field look planned names up by. The two
	// are never both set, since "#^name" is a block address and anything else
	// after "#" is a section name.
	Section string
	Block   string

	// Detail is what a figure finding's note names: the markup found, or the
	// file's size. Empty for every other kind.
	Detail string
}

// TOCEntry is one heading in document order, with the id assigned to it
// (see heading.go's CJK-safe slug algorithm).
type TOCEntry struct {
	Level int
	Text  string
	ID    string
	// Folded is set on a heading inside a callout that is closed until the
	// reader opens it. A link can still land on it, but the contents list does
	// not name it, since a closed callout is where an author hides an answer.
	Folded bool
}

// Result is everything one HTML render produces.
type Result struct {
	HTML        string
	Diagnostics []Diagnostic
	TOC         []TOCEntry
	// Blocks lists the canonical ids of this note's emitted block anchors, in
	// document order. Hidden definitions and transcluded markers carry none.
	Blocks []string
	// TitleAnchor is the id the page's visible title has to carry, set only when
	// this render removed an authored opening heading saying the same thing. That
	// heading was a place a link could name, so the anchor moves to where its
	// words now are. It is empty when no such heading was written.
	TitleAnchor string
	// TranscludedIdentity is one digest over what this render made of every
	// embed it read, in the order the page shows them: each excerpt expanded,
	// bound to its source note and the scope decision that cut it, and each
	// absence shown where an excerpt would have stood. Empty when the render
	// read no embed. The reading page stamps it beside its content identity, so
	// a freshness answer can say whether a reload would deliver different words
	// — a note or an address written since the page opened included.
	TranscludedIdentity string
}

// Outline is the contents list the reading page shows: TOC without the
// headings that sit inside a closed callout. TOC itself keeps them, because a
// link to such a heading is still a link to a place that exists.
func (r *Result) Outline() []TOCEntry {
	return slices.DeleteFunc(slices.Clone(r.TOC), func(e TOCEntry) bool { return e.Folded })
}

// embedPolicy caps embed transclusion at exactly one level deep: an embedded
// note's own ![[...]] renders as plain wikilink text. That alone makes runaway
// and cyclic chains impossible, so no visited set is needed.
type embedPolicy int

const (
	embedsAllowed embedPolicy = iota
	embedsDenied
)

// Pipeline is a configured, reusable markdown pipeline for one captured vault
// generation.
type Pipeline struct {
	idx           *graph.Index
	transclusions Transclusions
	titles        Titles
	files         Files
	figures       Figures
	md            goldmark.Markdown
	// outlines holds each captured note's displayed headings by path, drawn
	// the first time a heading path names that note.
	outlines sync.Map
}

// New builds a rendering pipeline from one generation's link resolver and
// captured transclusion bodies, both of which describe the same generation and
// must not be nil. It enables GFM, footnotes, the inert authored-markup subset
// the Japanese lessons use, and the ==highlight== inline extension. Footnotes
// are enabled so "[^name]" is not read as an ordinary reference link, which
// resolved the reference against the definition's prose.
func New(idx *graph.Index, transclusions Transclusions, titles Titles, files Files) *Pipeline {
	if idx == nil {
		panic("render: New requires a non-nil *graph.Index")
	}
	if transclusions == nil {
		panic("render: New requires a non-nil Transclusions")
	}
	if titles == nil {
		panic("render: New requires a non-nil Titles")
	}
	if files == nil {
		panic("render: New requires a non-nil Files")
	}
	return &Pipeline{
		idx:           idx,
		transclusions: transclusions,
		titles:        titles,
		files:         files,
		md:            pageMarkdown(),
	}
}

// WithFigures gives the pipeline the generation's reads of the figures its
// pages embed, and returns it. A pipeline without one draws every figure as
// a frame without script, which is what a figure nobody approved gets, and
// leaves the document route to refuse what it must on its own read.
func (r *Pipeline) WithFigures(figures Figures) *Pipeline {
	r.figures = figures
	return r
}

// figure is what the pipeline knows about one embedded figure.
func (r *Pipeline) figure(relPath string) FigureState {
	if r.figures == nil {
		return FigureState{}
	}
	return r.figures.Figure(relPath)
}

// pageMarkdown creates each consumer's parser from the page grammar. Parser
// contexts and delimiter observations belong to that consumer's single parse.
// extra options come after the page's own, for a consumer that watches the parse
// without changing what it reads.
//
// Emphasis follows the CJK-friendly amendment to CommonMark's flanking rules.
// Prose in Chinese and Japanese closes a bold run after full-width punctuation
// and continues with no space, as in **題目：**答案; plain CommonMark refuses
// that closer and leaves the asterisks on the page, while Obsidian's reading
// view shows the bold. Only emphasis takes the amendment: strikethrough stays
// goldmark's own parser, which the display-effect observation recognises.
func pageMarkdown(extra ...goldmark.Option) goldmark.Markdown {
	return goldmark.New(append([]goldmark.Option{
		goldmark.WithExtensions(
			extension.GFM,
			cjkfriendly.CJKFriendlyEmphasis,
			// The extension is told only what to prefix the ids with, per body,
			// so several bodies on one page do not share a first note's id.
			extension.NewFootnote(extension.WithFootnoteIDPrefixFunction(footnoteRegionPrefix)),
			highlightExtension{}, codeBlockExtension{}, tableWrapExtension{}, safeMarkupExtension{}, footnoteBacklinkExtension{}, externalLinkExtension{}, taskListExtension{},
		),
	}, extra...)...)
}

// HTML renders one note's body: the markdown pipeline, plus the passes that
// only make sense once at the top level — removing a leading H1 that duplicates
// the page's title, assigning heading slugs one tag down so they sit under the
// chrome title while data-level keeps the authored outline for look and contents,
// collecting the table of contents over the assembled HTML so ids stay unique,
// taking a declared role off a list row the way a heading already loses one,
// and resolving assets. relPath is required because markdown writes an image
// path relative to its own note.
func (r *Pipeline) HTML(relPath, title, body string, lang wording.Lang) Result {
	return r.HTMLIn(hostRegion, relPath, title, body, lang)
}

// HTMLIn is HTML for a body placed on a page already carrying another separately
// rendered one, so the caller names the region this one occupies. What that buys
// is bounded: footnote ids are named under region and nested regions carry it,
// while heading ids are not qualified. region must be distinct per body and
// derived from the page rather than a running process, so two readers of one
// lesson receive the same bytes.
func (r *Pipeline) HTMLIn(region, relPath, title, body string, lang wording.Lang) Result {
	return r.htmlIn(region, relPath, title, body, &composition{base: region, lang: lang})
}

// ExcerptHTMLIn is HTMLIn for a note shown inside another page — a hover
// card, a course's opening — rather than opened. Every figure in it becomes
// its stand-in: no frame, so nothing of the figure is fetched and none of its
// scripts runs. An approval means the owner's figure runs where its note is
// read, not wherever a link to that note is passed over.
func (r *Pipeline) ExcerptHTMLIn(region, relPath, title, body string, lang wording.Lang) Result {
	return r.htmlIn(region, relPath, title, body, &composition{base: region, lang: lang, figureStandIns: true})
}

func (r *Pipeline) htmlIn(region, relPath, title, body string, page *composition) Result {
	lang := page.lang
	stripped, comments := stripBody(body)
	source, titleAnchor, first, dropped := removeBodyFirstH1(title, stripped.text)
	address := stripped.address
	if dropped > 0 {
		// The heading came out of the text, so it comes out of the geometry
		// beside it: the two are read by line number together.
		address = slices.Delete(slices.Clone(address), first+1, first+dropped)
	}
	res := r.renderBody(&bodyInput{path: relPath, text: source, address: address, original: body, onPage: region == hostRegion}, embedsAllowed, page, region)
	res.Diagnostics = append(res.Diagnostics, commentDiagnostics(comments)...)
	// The anchor the page title inherits is claimed before any body heading is
	// slugged, so a section further down that reduces to the same name is the
	// one that has to move aside.
	htmlOut, toc := assignHeadingIDs(res.HTML, titleAnchor)
	// A container row's {sequence=…} is the same grammar a heading already
	// loses; the source is left as the author wrote it.
	htmlOut = stripListRowRoles(htmlOut)
	res.HTML = widenTables(plateLonePictures(resolveAssetHrefs(htmlOut, relPath, r.files, lang, &res.Diagnostics)))
	res.TOC = toc
	res.TitleAnchor = titleAnchor
	res.TranscludedIdentity = transcludedIdentity(page.transcluded)
	return res
}

// hostRegion is the note's own body: the first thing rendered on a page and the
// only region whose footnote ids are left bare.
const hostRegion = ""

// composition is the state shared by every body one render assembles. Each body
// is parsed on its own and numbers its footnotes from one, so base names every
// region it hands out and qualifies footnote ids and nothing else. The counter
// belongs to the render rather than the process, since two requests for one note
// have to produce the same bytes. blocks is the set of block addresses already
// anchored, held here because only something the bodies share keeps one unique.
type composition struct {
	base    string
	regions int
	blocks  map[string]bool
	// headingLookup renders a destination's outline without following its
	// links' fragments back into other outlines, which may cite this one.
	headingLookup bool
	// hostOutline is the displayed headings of the note being read, drawn
	// from its own body the first time one of its links names a path.
	hostOutline *[]TOCEntry
	// transcluded records what every embed this assembly read came to, in
	// document order. Only something the separately parsed bodies share
	// accounts for all.
	transcluded []transcludedExcerpt
	// lang is the language this render's own sentences are written in. It sits
	// here rather than on the pipeline, which belongs to a scan and serves readers
	// who may each have chosen differently.
	lang wording.Lang
	// figureStandIns draws every figure as its stand-in, for an excerpt shown
	// inside another page.
	figureStandIns bool
}

// The two absences a page shows where an excerpt would have stood: nobody has
// written the note, or the note is there and answers to no such address in it.
// They are held apart because a note written without the address the embed
// names moves the page from one of these sentences to the other, and they are
// short tokens of their own rather than any of those sentences, because the
// digest covers source bytes, which no language of the interface can reach.
const (
	absentNote    = "absent-note"
	absentAddress = "absent-address"
)

// transcludedExcerpt is one embed as the page received it: the excerpt it
// expanded, or the absence shown in its place. An expanded one is recorded as
// the page consumed it — the source note, how many places answered the address
// the cut was made at, and the sliced bytes. Identical bytes from two notes are
// two different excerpts, because an image inside each resolves against its own
// note's directory; the same bytes cut as the only candidate and as the first
// of several are two excerpts too, because the page says which it is showing.
type transcludedExcerpt struct {
	// absence is empty for an expanded excerpt and otherwise names which of the
	// two the page showed instead. It is the one thing that tells those two
	// apart: a match count of zero says an excerpt was withheld, not which
	// address failed. The address itself stays out, because it is written in
	// the host's own bytes, which the content identity already covers.
	absence string
	// path is the note the excerpt came from, or the name the embed wrote where
	// nothing answered to it.
	path    string
	matches int
	slice   string
}

// transcludedIdentity is one digest over what a render made of every embed it
// read. Every value is length-delimited before hashing, so two different
// collections cannot frame the same byte stream. No embed read at all yields the
// empty string rather than a digest of an empty list.
func transcludedIdentity(excerpts []transcludedExcerpt) string {
	if len(excerpts) == 0 {
		return ""
	}
	var framed []byte
	for i := range excerpts {
		e := &excerpts[i]
		framed = frameValue(framed, e.absence)
		framed = frameValue(framed, e.path)
		framed = frameValue(framed, strconv.Itoa(e.matches))
		framed = frameValue(framed, e.slice)
	}
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:])
}

// frameValue appends one length-delimited value to the byte stream the digest
// reads, so a value can never bleed into its neighbour.
func frameValue(framed []byte, value string) []byte {
	framed = binary.BigEndian.AppendUint64(framed, uint64(len(value)))
	return append(framed, value...)
}

func (c *composition) nextRegion() string {
	c.regions++
	return c.base + "y" + strconv.Itoa(c.regions) + "-"
}

// claimBlockAnchor reports whether id is still free on this page, taking it when
// it is. Bodies are assembled in document order, so the first block written under
// a repeated address keeps it, which is what a browser would do anyway.
func (c *composition) claimBlockAnchor(id string) bool {
	if c.blocks[id] {
		return false
	}
	if c.blocks == nil {
		c.blocks = map[string]bool{}
	}
	c.blocks[id] = true
	return true
}

// collector gathers one region's diagnostics and carries the page that region
// belongs to, so a nested render can claim its own footnote id space without
// another parameter on every function between here and there.
type collector struct {
	diags []Diagnostic
	page  *composition
	// relPath owns the source being read; body is the current note's original
	// input, so local links do not consult another captured version of it.
	relPath string
	body    string
	// onPage permits a fragment-only address; excerpts instead name their source.
	onPage bool
}

func (c *collector) report(d *Diagnostic) { c.diags = append(c.diags, *d) }

// footnoteRegionAttr names the document attribute carrying one region's
// footnote id prefix. The renderer writes nothing for a document node's
// attributes, so this reaches the footnote extension and nothing else.
const footnoteRegionAttr = "yomihonFootnoteRegion"

// footnoteRegionPrefix is the single owner of footnote id naming: goldmark's
// own extension asks for the prefix and this answers from the document being
// rendered. Nothing here re-implements footnote parsing or numbering.
func footnoteRegionPrefix(n ast.Node) []byte {
	doc := n.OwnerDocument()
	if doc == nil {
		return nil
	}
	value, ok := doc.AttributeString(footnoteRegionAttr)
	if !ok {
		return nil
	}
	prefix, ok := value.([]byte)
	if !ok {
		return nil
	}
	return prefix
}

// render is the shared markdown-to-HTML core: the dialect preprocessing passes
// followed by the goldmark conversion. It serves the top-level HTML call and
// recurses for a transcluded embed's body, which is another note's text carrying
// footnotes defined in the note it came from: that body is its own region with
// its own footnote id space, under whatever region this render was given. A
// callout's body is not among them — it is the note's own text and is read by
// the note's own parse. The body arrives with its Obsidian %% comments already
// removed, and a second pass could reopen a marker ruled literal.
func (r *Pipeline) render(body, relPath string, allowEmbed embedPolicy, page *composition) Result {
	// An excerpt arrives already cut from a body whose comments came off where
	// that cut was made, so these lines are the geometry this render was handed.
	return r.renderBody(&bodyInput{path: relPath, text: body, address: strings.Split(body, "\n")}, allowEmbed, page, page.nextRegion())
}

// bodyInput keeps a body's captured owner beside its text and line geometry.
// An embedded body resolves its Markdown paths against its own file.
type bodyInput struct {
	path    string
	text    string
	address []string
	// original is the note's own text before preprocessing, set only for the
	// page's host body, so a same-note heading link reads that note and no other
	// captured version of it. onPage permits a fragment-only address.
	original string
	onPage   bool
}

// renderBody renders one body. address is that body's lines carrying the
// blank-or-not shape its author wrote, which the block-address pass reads
// instead of the lines this leaves: the neutralisation below can empty a line
// that held nothing but placeholder runes, and a run edge there is one nobody
// typed.
func (r *Pipeline) renderBody(input *bodyInput, allowEmbed embedPolicy, page *composition, region string) Result {
	body, address := input.text, input.address
	col := &collector{page: page, relPath: input.path, body: input.original, onPage: input.onPage}
	body = neutralizeRendererMarks(body)
	source, marks := r.preprocess(body, BlockAddressLines(address, body), allowEmbed, col)
	source = expandInlineFootnotes(source)

	// Parse and render as two steps rather than one Convert call, which is
	// exactly what Convert does, so this region's id prefix can be attached to
	// the document the footnote extension will ask about.
	src := []byte(source)
	doc := r.md.Parser().Parse(text.NewReader(src))
	r.resolveMarkdownLinks(doc, input.path, col)
	markHeadingNotes(doc)
	pairFolds(doc, src, marks)
	joinEastAsianLines(doc, src, marks)
	doc.SetAttributeString(footnoteRegionAttr, []byte(region))
	doc.SetAttributeString(footnoteLangAttr, []byte(page.lang))
	attachHighlightReporter(doc, col)

	var buf bytes.Buffer
	if err := r.md.Renderer().Render(&buf, src, doc); err != nil {
		// Never fail the whole render. This is normally unreachable, but the
		// fallback keeps the page non-blank if an extension breaks that.
		col.report(&Diagnostic{
			Kind:    DiagRenderFailed,
			Message: fmt.Sprintf("markdown render failed: %v", err),
		})
		return Result{HTML: codeFigure("", body, "<pre>"+html.EscapeString(body)+"</pre>"), Diagnostics: col.diags}
	}

	named := nameTaskLabels(wordsInAttributes(buf.String(), marks.inline), marks.inline, page.lang)
	htmlOut, blocks := substituteMarkedBlocks(named, marks)
	return Result{HTML: htmlOut, Blocks: blocks, Diagnostics: col.diags}
}

// neutralizeRendererMarks takes out of authored text what belongs to the
// renderer. The block marker's prefix belongs to preprocess, never to vault
// text: neutralizing an authored copy before placeholders exist prevents source
// from selecting or relocating renderer-owned HTML during substituteBlocks. The
// placeholder runes are dropped for the same reason, which joins the text either
// side of each one.
func neutralizeRendererMarks(body string) string {
	body = strings.ReplaceAll(body, blockMarkOpen, "&lt;!--yomihon-block:")
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(inlinePlaceholderRunes, r) {
			return -1
		}
		return r
	}, body)
}

// PageSource is body as the page's parser is handed it: its Obsidian and HTML
// comments off, and what belongs to the renderer taken out, by the same two
// steps a page takes. Each step can join text that was apart in body, so a link
// can be one in this text and not in body; a reader that has to find every link
// the page will draw reads this as well as body. The page's removal of the
// heading its title came from is not among the steps, since it only takes text
// away and leaves a blank line where it did.
func PageSource(body string) string {
	stripped, _ := stripBody(body)
	return neutralizeRendererMarks(stripped.text)
}

// DropsTitleHeading reports whether the page removes body's title heading
// because the page's title already says it. A reader of the page then
// meets those words only as the title, never as a heading of the body.
func DropsTitleHeading(title, body string) bool {
	stripped, _ := stripBody(body)
	_, _, _, dropped := removeBodyFirstH1(title, stripped.text)
	return dropped > 0
}

// removeBodyFirstH1 drops the level-1 heading a page's title was read from,
// wherever the body keeps it and however it is written: marked or underlined,
// indented, after other text, with bold or code marks in its words. The page
// shows those words once, as its title, and the comparison is made on the plain
// words both sides read. A page titled from something else keeps its heading.
// The second return is the anchor that heading would have been given, and only
// when one was removed: the title is then the only thing on the page still
// saying those words. The heading's first line stays as a blank one, so text
// either side of it is not run into one paragraph. The third and fourth are the
// first line the removal emptied and how many lines it covered, none when it
// took none, so anything read alongside this body by line number can lose the
// same ones after the first.
func removeBodyFirstH1(title, body string) (stripped, anchor string, first, count int) {
	heading, ok := graph.FirstTitleHeading(body)
	if !ok || foldSpace(heading.Words) != foldSpace(title) {
		return body, "", 0, 0
	}
	lines := slices.Clone(strings.Split(body, "\n"))
	lines[heading.Line] = ""
	lines = slices.Delete(lines, heading.Line+1, heading.Line+heading.Lines)
	return strings.Join(lines, "\n"), graph.SectionID(heading.Words), heading.Line, heading.Lines
}

// foldSpace is a heading's words with every run of white space as one space,
// the form a note's title takes from the heading it is read from.
func foldSpace(words string) string {
	return strings.Join(strings.Fields(words), " ")
}
