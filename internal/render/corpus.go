package render

import (
	"bytes"
	"strings"
	"unicode"

	cjkfriendly "github.com/tats-u/goldmark-cjk-friendly/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"

	"github.com/koopa0/yomihon/internal/sequence"
	"github.com/koopa0/yomihon/internal/vault"
)

// Corpus is the text search reads: the words a note's page shows, block by
// block, and what a search has to know about the page to point back into it.
// Offsets name bytes of Text.
type Corpus struct {
	// Text is the words, one block to a line, in NFC.
	Text   string
	Blocks []Block
	// Deleted are the stretches the page strikes through.
	Deleted [][2]int
	Cuts    []Cut
	// Names are words the source holds and the page does not show: what a link
	// or an embed points at. A note is found by them, and no excerpt shows them.
	Names []string
}

// Cut is where the page may show something Text leaves out: a footnote's number,
// a reading, a picture, a forced line break, a word of the interface's own, the
// reason beside a link that leads nowhere. Words either side of one are not side
// by side.
type Cut struct {
	At int
	// Joins reports that what stands there may be read as one word with the
	// words beside it: a number, a label, or nothing at all.
	Joins bool
	// Number is the footnote's number, where that is what stands there.
	Number string
}

// Block is one block of the page: a paragraph, a heading, a cell, a code block.
type Block struct {
	Start, End int
	// Level is a heading's level, and zero for any other block.
	Level int
	// Code reports a code block or a diagram's source.
	Code bool
	// Readings reports the line of a block's readings, which follows it here and
	// which the page shows among its words.
	Readings bool
}

// corpusPipeline renders a body for its words alone. It resolves no link,
// expands no embed and highlights no code, so the words of a note never depend
// on another file.
var corpusPipeline = Pipeline{md: goldmark.New(goldmark.WithExtensions(
	extension.GFM, cjkfriendly.CJKFriendlyEmphasisAndStrikethrough, extension.Footnote,
	highlightExtension{}, safeMarkupExtension{}, externalLinkExtension{}, taskListExtension{},
))}

// ReadCorpus reads the searchable words of a note body off the page's own
// rendering of it. The body must arrive with its frontmatter removed.
func ReadCorpus(body string) Corpus {
	stripped, _ := stripBody(body)
	var names []string
	page := &composition{names: &names}
	rendered := corpusPipeline.renderBody(&bodyInput{text: stripped.text, address: stripped.address}, embedsDenied, page, hostRegion).HTML
	if strings.Contains(rendered, "{sequence") {
		rendered = stripListRowRoles(stripHeadingRoles(rendered))
	}
	reader := corpusReader{open: -1, struck: -1}
	reader.read(rendered)
	return Corpus{Text: string(reader.text), Blocks: reader.blocks, Deleted: reader.deleted, Cuts: reader.cuts, Names: names}
}

// stripHeadingRoles takes a declared role off each heading, as a page does when
// it names them.
func stripHeadingRoles(rendered string) string {
	return headingTag.ReplaceAllStringFunc(rendered, func(heading string) string {
		const tag, end = len("<h2>"), len("</h2>")
		inner := heading[tag : len(heading)-end]
		return heading[:tag] + sequence.HeadingName(inner, int(heading[2]-'0')) + heading[len(heading)-end:]
	})
}

// PlainText is the words of a note body as its page shows them, one block to a
// line.
func PlainText(body string) string { return ReadCorpus(body).Text }

// corpusReader collects the words of rendered HTML, block by block.
type corpusReader struct {
	text    []byte
	blocks  []Block
	deleted [][2]int
	cuts    []Cut
	// open is where the block now being read starts, or -1 between blocks, and
	// block is what is known about it.
	open  int
	block Block
	// skipping is the element whose words are the interface's own, and numbering
	// says they are a footnote's number.
	skipping  string
	numbering bool
	struck    int
	// ruby names the annotation being read, rt or rp, and is empty in the text
	// it annotates. Readings wait for their block to end, so the phrase a
	// reader sees stays one run of words.
	ruby     string
	readings []byte
	broken   bool
}

func (r *corpusReader) read(rendered string) {
	tokens := html.NewTokenizer(strings.NewReader(rendered))
	for {
		switch kind := tokens.Next(); kind {
		case html.ErrorToken:
			r.endBlock()
			return
		case html.TextToken:
			r.words(tokens.Text())
		case html.StartTagToken, html.SelfClosingTagToken:
			r.opens(tokens)
		case html.EndTagToken:
			name, _ := tokens.TagName()
			r.closes(string(name))
		case html.CommentToken, html.DoctypeToken:
		}
	}
}

func (r *corpusReader) words(text []byte) {
	if r.broken {
		text, r.broken = bytes.TrimPrefix(text, []byte("\n")), false
	}
	switch {
	case r.numbering:
		r.cuts[len(r.cuts)-1].Number += string(text)
		return
	case r.skipping != "" || r.ruby == "rp":
		return
	case r.ruby == "rt":
		r.readings = append(r.readings, text...)
		return
	case r.open < 0:
		text = bytes.TrimLeftFunc(text, func(c rune) bool { return c == '\n' || !r.block.Code && unicode.IsSpace(c) })
		if len(text) == 0 {
			return
		}
		r.begin()
	}
	r.text = append(r.text, vault.NormalizeNFC(string(text))...)
}

func (r *corpusReader) begin() {
	if len(r.text) > 0 {
		r.text = append(r.text, '\n')
	}
	r.open = len(r.text)
	if r.struck >= 0 {
		r.struck = r.open
	}
}

func (r *corpusReader) opens(tokens *html.Tokenizer) {
	raw, _ := tokens.TagName()
	name := string(raw)
	switch name {
	case "br":
		if r.open >= 0 {
			r.cut(false)
			r.words([]byte("\n"))
			r.broken = true
		}
	case "del":
		r.struck = len(r.text)
	case "ruby":
		r.ruby = ""
		if len(r.readings) > 0 {
			r.readings = append(r.readings, ' ')
		}
	case "rt", "rp":
		r.ruby = name
		r.cut(true)
	case "img":
		r.cut(false)
		r.words([]byte(tagAttribute(tokens, "alt")))
		r.cut(false)
	case "a", "span":
		if class := tagAttribute(tokens, "class"); ofTheInterface[class] {
			// An explanation stands in parentheses, which join nothing.
			r.cut(class != offscreenNoteClass)
			r.skipping, r.numbering = name, class == "footnote-ref"
		}
	default:
		if endsALine[name] {
			r.endBlock()
			r.block = blockOf(name, tokens)
		}
	}
}

// blockOf is what an element that opens a block says of it.
func blockOf(name string, tokens *html.Tokenizer) Block {
	switch {
	case len(name) == 2 && name[0] == 'h' && name != "hr":
		return Block{Level: int(name[1] - '0')}
	case name == "pre", name == "div" && tagAttribute(tokens, "class") == "mermaid-diagram":
		return Block{Code: true}
	}
	return Block{}
}

func (r *corpusReader) closes(name string) {
	switch name {
	case r.skipping:
		r.skipping, r.numbering = "", false
	case "del":
		if r.struck >= 0 && r.struck < len(r.text) {
			r.deleted = append(r.deleted, [2]int{r.struck, len(r.text)})
		}
		r.struck = -1
	case "a":
		r.cut(true)
	case "rt", "rp", "ruby":
		r.ruby = ""
	default:
		if endsALine[name] {
			r.endBlock()
		}
	}
}

func (r *corpusReader) cut(joins bool) {
	at := len(r.text)
	if r.open < 0 && at > 0 {
		at++ // the next block opens after a line break
	}
	if last := len(r.cuts) - 1; last >= 0 && r.cuts[last].At == at {
		r.cuts[last].Joins = r.cuts[last].Joins && joins
		return
	}
	r.cuts = append(r.cuts, Cut{At: at, Joins: joins})
}

// endBlock closes the block being read, without the white space at its end,
// and writes the readings it carried as a line of their own.
func (r *corpusReader) endBlock() {
	if r.open >= 0 {
		r.text = bytes.TrimRightFunc(r.text, unicode.IsSpace)
		for i := len(r.cuts) - 1; i >= 0 && r.cuts[i].At > len(r.text); i-- {
			r.cuts[i].At = len(r.text)
		}
		r.block.Start, r.block.End = r.open, len(r.text)
		r.blocks = append(r.blocks, r.block)
		r.open = -1
	}
	r.block, r.ruby, r.broken = Block{}, "", false
	if readings := bytes.TrimSpace(r.readings); len(readings) > 0 {
		r.readings = nil
		r.block.Readings = true
		r.words(readings)
		r.endBlock()
	}
}

// ofTheInterface are the classes of an element whose words the page adds to
// the author's: an explanation out of sight, a callout's label, and a
// footnote's number and the way back from it.
var ofTheInterface = map[string]bool{
	offscreenNoteClass: true, "callout-type": true, "footnote-ref": true, "footnote-backref": true,
}

func tagAttribute(tokens *html.Tokenizer, name string) string {
	for {
		key, value, more := tokens.TagAttr()
		if string(key) == name {
			return string(value)
		}
		if !more {
			return ""
		}
	}
}
