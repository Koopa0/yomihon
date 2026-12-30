package note

import (
	"context"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/wording"
)

// markedBody lays the reader's highlights, thoughts and questions over the
// rendered text of a note: each passage wrapped where the reader chose it, and
// each note after the paragraph it is about, so that a page with no script
// reads as the page with one does. The marks of a whole section, and those whose
// passage the note no longer has, are not on a passage: they are handed back by
// the place they belong to, a heading or one of the drill cards, for the page to
// draw after it, and the ones with no place left are drawn at the end of the text.
//
// The words are the note's words as the page now shows them, the same that a
// selection is placed in, so a passage is found where the reader chose it and
// not where its offsets used to be. Where the marks cannot be read the page is
// served without them, and the script that keeps them says so when it cannot.
func (h *Handler) markedBody(ctx context.Context, body string, n *snapshot.Reading, result *render.Result, cards []string, lang wording.Lang) (marked string, byPlace map[string][]string) {
	kept := h.sources.Kept
	if kept == nil {
		return body, nil
	}
	h.mend()
	live, err := kept.Live(n.RelPath)
	if err != nil || len(live) == 0 {
		return body, nil
	}
	text := render.TextContent(body)
	// Every place HasPlace answers for is one a mark still has, and of those a
	// heading folded away and the title's own have no margin to be drawn in.
	places := append(slices.Clone(cards), result.TitleAnchor)
	for i := range result.TOC {
		places = append(places, result.TOC[i].ID)
	}
	drawnAfter := slices.Clone(cards)
	for _, entry := range result.Outline() {
		if strings.TrimSpace(entry.Text) != "" {
			drawnAfter = append(drawnAfter, entry.ID)
		}
	}
	var (
		spans []render.Span
		notes []render.Note
		tail  strings.Builder
	)
	byPlace = make(map[string][]string)
	for i := range live {
		m := &live[i]
		drawn := noteOf(m, lang)
		place := mark.Locate(text, places, m)
		switch {
		case place.Status == mark.Found:
			spans = append(spans, drawn.Span(place.Start, place.End))
			if html := h.noteHTML(ctx, drawn, n.RelPath); html != "" {
				notes = append(notes, render.Note{At: place.End, HTML: html})
			}
		default:
			drawn.Changed = place.Status == mark.Changed
			html := h.noteHTML(ctx, drawn, n.RelPath)
			if slices.Contains(drawnAfter, m.Anchor) {
				byPlace[m.Anchor] = append(byPlace[m.Anchor], html)
			} else {
				tail.WriteString(html)
			}
		}
	}
	return render.Overlay(body, spans, notes, tail.String()), byPlace
}

// noteOf is a mark as the page draws it.
func noteOf(m *machinemarks.Mark, lang wording.Lang) *pages.MarkNote {
	return &pages.MarkNote{
		ID: m.ID, Kind: string(m.Kind), Words: m.Body, Quote: m.Quote, Section: m.Quote == "", Anchor: m.Anchor,
		Resolved: !m.Resolved.IsZero(), Day: m.At, Lang: lang,
	}
}

// noteHTML draws the note of a mark, and says to the log, not to the reader,
// when it cannot: the mark is then still in the text.
func (h *Handler) noteHTML(ctx context.Context, m *pages.MarkNote, rel string) string {
	html, err := m.NoteHTML(ctx)
	if err != nil {
		h.sources.Log.Error("draw the note of a mark", "path", rel, "error", err)
		return ""
	}
	return html
}

// Note is the note of a mark as the page draws it, in lang, for the routes that
// answer a change with what the page now shows. It is empty where the mark has
// none: a highlight on a passage is drawn in the text alone.
func (h *Handler) Note(ctx context.Context, m *machinemarks.Mark, placement string, lang wording.Lang) string {
	drawn := noteOf(m, lang)
	drawn.Changed = placement == "changed"
	return h.noteHTML(ctx, drawn, m.Path)
}
