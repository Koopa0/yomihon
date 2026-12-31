package note

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/wording"
)

// HasPlace reports whether rel is a note this snapshot lets a reader open and
// anchor is a place that note renders: one of its headings, the title standing
// in for an opening heading, or a slot-machine card of its drill. An empty
// anchor names the note as a whole. Heading ids do not depend on the interface
// language, so any one renders the same set.
func (h *Handler) HasPlace(rel, anchor string) bool {
	return newPlaceResolver(h.sources.Snapshot().Capture(), wording.ZhHant).hasPlace(rel, anchor)
}

// Reading is what a mark is placed in: the words of the note as its page shows
// them in lang, taken from the sanitised HTML the renderer makes and not from
// the Markdown, because a reader selects from the page. It is false for a note
// the vault does not let a reader open.
func (h *Handler) Reading(rel string, lang wording.Lang) (mark.Page, bool) {
	snap := h.sources.Snapshot().Capture()
	n, ok := readableNote(snap, rel)
	if !ok {
		return mark.Page{}, false
	}
	return mark.Page{
		Text:     render.TextContent(snap.Render(rel, n.Body, lang).HTML),
		Identity: hex.EncodeToString(n.ContentIdentity[:]),
	}, true
}

// placeResolver owns a request's captured generation and lazily resolves each
// shown note once. A note's complete rendered place set is built at most once.
type placeResolver struct {
	snap *snapshot.Generation
	// lang is the interface language a note's own words are drawn beside, and
	// the one a card with no words of its own is named in.
	lang  wording.Lang
	notes map[string]*resolvedPlaces
}

type resolvedPlaces struct {
	reading  snapshot.Reading
	readable bool
	// anchors and html are the note's one render, made when a place or the
	// words are first asked for.
	anchors map[string]resolvedPlace
	html    string
	text    string
	// title is the anchor the title inherited from an opening heading, if any.
	title string
}

type resolvedPlace struct {
	label pages.RowPlace
	card  int
	// heading is the words the place's heading reads, the title for the anchor
	// the title inherited from an opening heading, and empty for a card.
	heading string
}

func newPlaceResolver(snap *snapshot.Generation, lang wording.Lang) *placeResolver {
	return &placeResolver{snap: snap, lang: lang, notes: make(map[string]*resolvedPlaces)}
}

func (p *placeResolver) note(rel string) *resolvedPlaces {
	if resolved, ok := p.notes[rel]; ok {
		return resolved
	}
	n, ok := readableNote(p.snap, rel)
	resolved := &resolvedPlaces{reading: n, readable: ok}
	p.notes[rel] = resolved
	return resolved
}

func (p *placeResolver) hasPlace(rel, anchor string) bool {
	n := p.note(rel)
	if !n.readable {
		return false
	}
	if anchor == "" {
		return true
	}
	p.render(rel, n)
	_, found := n.anchors[anchor]
	return found
}

// text is the words of rel as its page shows them, which a mark is placed in; it
// is empty for a note a reader cannot open.
func (p *placeResolver) text(rel string) string {
	n := p.note(rel)
	if !n.readable {
		return ""
	}
	p.render(rel, n)
	if n.text == "" {
		n.text = render.TextContent(n.html)
	}
	return n.text
}

func (p *placeResolver) render(rel string, n *resolvedPlaces) {
	if n.anchors != nil {
		return
	}
	n.anchors = make(map[string]resolvedPlace)
	result := p.snap.Render(rel, n.reading.Body, p.lang)
	n.html = result.HTML
	if result.TitleAnchor != "" {
		n.anchors[result.TitleAnchor] = resolvedPlace{heading: strings.TrimSpace(n.reading.Title)}
		n.title = result.TitleAnchor
	}
	for _, heading := range result.TOC {
		n.anchors[heading.ID] = resolvedPlace{label: pages.RowPlace{Text: heading.Text, Language: n.reading.Language}, heading: heading.Text}
	}
	if sidecar, found := p.snap.Slots().Lookup(n.reading.Slug); found {
		for i, pattern := range sidecar.Patterns {
			n.anchors[pages.SlotPatternID(i)] = resolvedPlace{
				label: pages.RowPlace{Text: drill.AbstractTemplate(pattern.Template), Language: "ja"}, card: i + 1,
			}
		}
	}
}

// titleAnchor is the anchor rel's title inherited, once its places are
// resolved; empty when the title took over no heading.
func (p *placeResolver) titleAnchor(rel string) string {
	return p.note(rel).title
}

func (p *placeResolver) label(rel, anchor string) pages.RowPlace {
	if !p.hasPlace(rel, anchor) {
		return pages.RowPlace{}
	}
	place := p.note(rel).anchors[anchor]
	if place.card > 0 && place.label.Text == "" {
		return pages.RowPlace{Text: fmt.Sprintf(wording.PracticeCardLabelFmt.In(p.lang), place.card), Language: p.lang.Tag()}
	}
	return place.label
}

// opening is the first sentence of the section anchor names, read from the note
// as it stands, and empty for the whole note, for the title's anchor and for a
// practice card, which has no fixed text: the sentence on a card is a
// combination made when the page is opened.
func (p *placeResolver) opening(rel, anchor string) string {
	if anchor == "" || !p.hasPlace(rel, anchor) || anchor == p.titleAnchor(rel) {
		return ""
	}
	n := p.note(rel)
	place := n.anchors[anchor]
	if place.heading == "" || place.card > 0 {
		return ""
	}
	return render.SectionSentence(n.reading.Body, place.heading)
}

// MarkedLocation is what one marked location names in a generation, in the
// words a program reading the open list is given.
type MarkedLocation struct {
	// Lost says what is gone, when anything is.
	Lost Loss
	// AnchorText is what the page shows for the place the anchor names: a
	// heading's words, the title for the anchor the title inherited from an
	// opening heading, or a practice card's pattern. It is empty for the whole
	// note and for a lost location.
	AnchorText string
	// Wikilink is the vault's own link to the location, brackets included,
	// written as a thought cites its source. It is empty wherever it could name
	// somewhere else: a note whose path a link cannot spell back to it, a
	// heading whose link text another heading of the note shares, and a lost
	// location. A practice card and the title's anchor have no heading a link
	// can name, so theirs is the note's own.
	Wikilink string
}

// Loss is what a marked location no longer finds.
type Loss int

const (
	// LostNothing is a location whose note renders the place.
	LostNothing Loss = iota
	// LostNote is a location whose note this generation does not let a reader
	// open.
	LostNote
	// LostLocation is a location whose note is there and renders no place the
	// anchor names.
	LostLocation
)

// String names a loss for a log line or a panic.
func (l Loss) String() string {
	switch l {
	case LostNothing:
		return "nothing"
	case LostNote:
		return "note"
	case LostLocation:
		return "location"
	default:
		panic("note: unknown Loss: " + strconv.Itoa(int(l)))
	}
}

// MarkLocator resolves marked locations against snap through the same place set
// the shelf and the mark route accept. Each note is read and rendered once
// however many marks it holds. A card's words are given in lang where the card
// has no pattern of its own to show. The function it returns is not safe to call
// from more than one goroutine.
func MarkLocator(snap *snapshot.Generation, lang wording.Lang) func(rel, anchor string) MarkedLocation {
	places := newPlaceResolver(snap, lang)
	return func(rel, anchor string) MarkedLocation { return locateMark(places, rel, anchor) }
}

func locateMark(places *placeResolver, rel, anchor string) MarkedLocation {
	n := places.note(rel)
	if !n.readable {
		return MarkedLocation{Lost: LostNote}
	}
	if !places.hasPlace(rel, anchor) {
		return MarkedLocation{Lost: LostLocation}
	}
	var located MarkedLocation
	cites := citable(places.snap, rel)
	whole := ""
	if cites {
		whole = wikilinkTo(rel, "")
	}
	if anchor == "" {
		located.Wikilink = whole
		return located
	}
	place := n.anchors[anchor]
	if place.heading == "" || anchor == places.titleAnchor(rel) {
		located.AnchorText = cmp.Or(place.heading, places.label(rel, anchor).Text)
		located.Wikilink = whole
		return located
	}
	located.AnchorText = place.heading
	link := headingLinkKey(place.heading)
	if !cites || link == "" {
		return located
	}
	for id, other := range n.anchors {
		if id != anchor && other.heading != "" && headingLinkKey(other.heading) == link {
			return located
		}
	}
	located.Wikilink = wikilinkTo(rel, place.heading)
	return located
}

// NoteWikilink is the vault's own link to the whole of rel, brackets
// included, or empty when a link cannot spell its path back to it.
func NoteWikilink(snap *snapshot.Generation, rel string) string {
	if !citable(snap, rel) {
		return ""
	}
	return wikilinkTo(rel, "")
}

// citable reports whether a link that spells rel's path reaches rel and no
// other file.
func citable(snap *snapshot.Generation, rel string) bool {
	target := strings.TrimSuffix(rel, ".md")
	if strings.ContainsAny(target, "#^|[]") {
		return false
	}
	parsed, valid := graph.ParseWikilink(target)
	if !valid {
		return false
	}
	resolved := snap.Graph().Resolve(parsed.Target)
	return resolved.Kind == graph.KindUnique && resolved.RelPath == rel
}

// wikilinkTo is the vault's own link to rel and the section whose heading reads
// sectionText: the path without its .md, then the heading as Obsidian matches
// it. An empty section names the whole note. Any other extension is written
// out: Obsidian finds a file by its bare name only when it ends in .md.
func wikilinkTo(rel, sectionText string) string {
	target := strings.TrimSuffix(rel, ".md")
	if heading := headingLinkText(sectionText); heading != "" {
		target += "#" + heading
	}
	return "[[" + target + "]]"
}

// headingLinkText makes heading text safe inside a wikilink. Characters that
// end or split a link target are written as spaces, as Obsidian does when it
// composes a heading link itself.
func headingLinkText(text string) string {
	cleaned := strings.Map(func(r rune) rune {
		if strings.ContainsRune("#|[]^:", r) {
			return ' '
		}
		return r
	}, text)
	return strings.Join(strings.Fields(cleaned), " ")
}

// headingLinkKey is the heading as a link names it, folded the way two
// headings could be mistaken for one another by an editor matching it.
func headingLinkKey(text string) string {
	return graph.FoldFragment(headingLinkText(text))
}
