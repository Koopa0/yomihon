package note

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// maxOpeningRunes bounds the first sentence of a thought shown beside the text it
// answers, so one long run of words does not become a column of its own.
const maxOpeningRunes = 120

// sectionsIn lays the reader's own record over a note's rendered text: beside
// each section the controls, what the reader marked there and the day, and the
// first sentence and the day of every thought of theirs whose source is that
// section; beside the title the thoughts about the note as a whole. It returns
// the body with the margins in it and the title's thoughts, which the page draws
// itself.
//
// A heading written with no words has no margin: it names nothing to mark or to
// write about.
//
// Everything it shows is read from this generation and the reader's own marks,
// so the page says on arrival what a second reading would find, without a script.
func (h *Handler) sectionsIn(ctx context.Context, snap *snapshot.Generation, n *snapshot.Reading, result *render.Result, record *sectionRecord, lang wording.Lang) (body string, title []pages.ThoughtLine) {
	idPrefix := record.idPrefix
	keeps := h.markRoutes() != ""
	plan := &pages.SectionPlan{
		Lang:     lang,
		RelPath:  n.RelPath,
		IDPrefix: idPrefix,
		Marks:    keeps,
		Door:     record.door,
		Own:      keeps && idPrefix == "",
		Sections: make(map[string]pages.SectionMargin),
		Cards:    make(map[string][]string),
	}
	for _, card := range record.cards {
		if notes := record.notes[card]; len(notes) > 0 {
			plan.Cards[card] = notes
		}
	}
	marked := make(map[string]time.Time)
	for i := range record.asked {
		if record.asked[i].Path == n.RelPath {
			marked[record.asked[i].Anchor] = record.asked[i].On
		}
	}
	lines := result.HeadingLines(n.Title, n.Body)
	for _, entry := range result.Outline() {
		if strings.TrimSpace(entry.Text) == "" {
			continue
		}
		at, isMarked := marked[strings.TrimPrefix(entry.ID, idPrefix)]
		margin := pages.SectionMargin{Text: entry.Text, Marked: isMarked, MarkedOn: at, Notes: record.notes[strings.TrimPrefix(entry.ID, idPrefix)]}
		if line, ok := lines[entry.ID]; ok {
			margin.Line = n.BodyLine + line
		}
		plan.Sections[entry.ID] = margin
	}
	if record.place != nil && record.place.Anchor != "" {
		plan.PlaceAnchor = idPrefix + record.place.Anchor
	}
	title = h.thoughtsAbout(snap, n, plan, idPrefix)
	body, err := pages.InjectSections(ctx, result.HTML, plan)
	if err != nil {
		// The page reads the same without the margins, so it is served without them.
		h.sources.Log.Error("draw the margins beside the sections", "path", n.RelPath, "error", err)
		return result.HTML, title
	}
	return body, title
}

// sectionRecord is what the reader left in a note, as the margins of its page
// draw it.
type sectionRecord struct {
	idPrefix string
	// door is whether a note of the reader's own can be started from this one.
	door bool
	// place is the bookmark, nil where it is in another note.
	place *mark.Bookmark
	// notes are the marks of whole places as markup, by the anchor each names,
	// and cards the drill cards among those places.
	notes map[string][]string
	cards []string
	// asked are the open questions about whole places.
	asked []pages.AskedPlace
}

// askedIn is every open question the reader has about a whole place of these
// notes, by what the page needs to show it and to take it away. Marks that
// cannot be read give none: the page reads the same without them.
func (h *Handler) askedIn(paths []string) []pages.AskedPlace {
	if h.sources.Marks == nil {
		return nil
	}
	h.mend()
	kept, err := h.sources.Marks()
	if err != nil {
		return nil
	}
	var asked []pages.AskedPlace
	for i := range kept {
		m := &kept[i]
		if m.Quote == "" && m.Resolved.IsZero() && KindOf(m) == pages.MarkQuestion && slices.Contains(paths, m.Path) {
			asked = append(asked, pages.AskedPlace{Path: m.Path, Anchor: m.Anchor, ID: m.ID, On: m.At})
		}
	}
	return asked
}

// thoughtsAbout files the reader's own thoughts under what they are about. A
// thought is a note of the contract's thought type that names this note in
// based_on: with no section it is about the note as a whole, which is the
// returned list, and with a section it stands in that section's margin in the
// plan. A thought about a block, or about a section the note no longer has, is
// left where it is: the first has no heading to stand beside, and the second
// names a place nobody can see.
func (h *Handler) thoughtsAbout(snap *snapshot.Generation, n *snapshot.Reading, plan *pages.SectionPlan, idPrefix string) (whole []pages.ThoughtLine) {
	role := snap.NavigationRoles().AnswerType()
	if role == "" {
		return nil
	}
	for _, declaration := range snap.DeclaredBy(n.RelPath) {
		thought, ok := snap.Note(declaration.Note.RelPath)
		if !ok || schema.NormalizeWord(thought.Type) != role {
			continue
		}
		line := pages.ThoughtLine{
			Href:     pages.ResumeHref(thought.RelPath, "", 0),
			Opening:  cmp.Or(thoughtOpening(thought.Body), thought.Title),
			Language: thought.Language,
			On:       thought.Created,
		}
		for _, place := range declaration.Locations {
			switch {
			case place.Block != "":
			case place.Heading == "":
				whole = append(whole, line)
			default:
				id := idPrefix + graph.SectionID(place.Heading)
				if section, named := plan.Sections[id]; named {
					section.Thoughts = append(section.Thoughts, line)
					plan.Sections[id] = section
				}
			}
		}
	}
	for id, section := range plan.Sections {
		newestFirst(section.Thoughts)
		plan.Sections[id] = section
	}
	newestFirst(whole)
	return whole
}

// newestFirst orders thoughts by the day each was begun, latest first; those with
// no day, and those begun on the same one, keep to the order their notes sort in.
func newestFirst(lines []pages.ThoughtLine) {
	slices.SortStableFunc(lines, func(a, b pages.ThoughtLine) int {
		return cmp.Or(b.On.Compare(a.On), vault.ComparePaths(a.Href, b.Href))
	})
}

// thoughtOpening is the first sentence of what the reader wrote in a thought,
// read from its current text: the line a draft opens with to say a guess was
// written before the answer is skipped, being the page's words and not theirs.
// A thought with nothing written yet has no opening.
func thoughtOpening(body string) string {
	for line := range strings.SplitSeq(render.PlainText(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || wording.ThoughtBeforeAnswer.Says(line) {
			continue
		}
		return firstSentence(line)
	}
	return ""
}

// firstSentence cuts a line at its first sentence end: a Chinese or Japanese
// stop, or a Latin one followed by a space or the end of the line, so a version
// number is not read as two sentences. A sentence longer than the bound is cut at
// it and marked.
func firstSentence(line string) string {
	runes := []rune(line)
	end := len(runes)
	for i, r := range runes {
		if strings.ContainsRune("。！？", r) || (strings.ContainsRune(".!?", r) && (i+1 == len(runes) || unicode.IsSpace(runes[i+1]))) {
			end = i + 1
			break
		}
	}
	sentence := strings.TrimSpace(string(runes[:end]))
	if utf8.RuneCountInString(sentence) <= maxOpeningRunes {
		return sentence
	}
	return strings.TrimSpace(string([]rune(sentence)[:maxOpeningRunes])) + "…"
}
