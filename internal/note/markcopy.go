package note

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/wording"
)

// maxCiteBytes bounds the passage a page asks to have written out. It is well
// over the longest passage a mark can keep, since copying keeps nothing.
const maxCiteBytes = 256 << 10

// Citer writes the marks of one generation as the citations they are handed out
// as, each note read and rendered once however many marks it holds. ok is false
// for a mark that may not leave: its note is one allowed refuses, or the note
// embeds such a one and the words marked are not in what is left of the page
// without it, so they may be the withheld note's. The function it returns is not
// safe to call from more than one goroutine.
func Citer(snap *snapshot.Generation, allowed func(rel string) bool, lang wording.Lang) func(*machinemarks.Mark) (c Citation, ok bool) {
	places := newPlaceResolver(snap.Within(allowed), lang)
	return func(m *machinemarks.Mark) (Citation, bool) {
		if !allowed(m.Path) || !places.holds(m.Path, m.Quote) && !snap.EmbedsWithin(m.Path, allowed) {
			return Citation{}, false
		}
		return places.citation(m), true
	}
}

// holds reports whether the page of rel shows words, however the lines break.
func (p *placeResolver) holds(rel, words string) bool {
	oneLine := func(text string) string { return strings.Join(strings.Fields(text), " ") }
	return words == "" || strings.Contains(oneLine(p.text(rel)), oneLine(words))
}

func (p *placeResolver) citation(m *machinemarks.Mark) Citation {
	c := Citation{Path: m.Path, Quote: m.Quote, Words: m.Body}
	located := locateMark(p, m.Path, m.Anchor)
	if located.Lost != LostNote {
		c.Title = p.snap.DeclaredTitle(m.Path)
	}
	if located.Lost == LostNothing && m.Anchor != "" && located.AnchorText != c.Title {
		c.Section = located.AnchorText
	}
	if m.Quote == "" || located.Lost == LostNote {
		return c
	}
	// A mark keeps its words with every run of white space as one space, which is
	// all it takes to find them again and is not code. Where the words are still
	// in a block of code, they are taken from the block.
	at := mark.Locate(p.text(m.Path), nil, m)
	if at.Status == mark.Found && at.Exact {
		if code, language, ok := render.CodeAt(p.note(m.Path).html, at.Start, at.End); ok {
			c.Quote, c.Code, c.Language = code, true, language
		}
	}
	return c
}

// copyMark answers one mark as the text a reader pastes.
func (h *Handler) copyMark(w http.ResponseWriter, r *http.Request) {
	lang := origin.Language(r)
	kept, ok := h.keptMarks(w, r)
	if !ok {
		return
	}
	at := slices.IndexFunc(kept, func(m machinemarks.Mark) bool { return m.ID == r.PathValue("id") })
	if at < 0 {
		http.Error(w, wording.MarkNotFound.In(lang), http.StatusNotFound)
		return
	}
	snap := h.sources.Snapshot().Capture()
	m := &kept[at]
	cite, ok := Citer(snap, egress.Allowing(r.Context(), h.sources.Source), lang)(m)
	if !ok {
		http.Error(w, wording.CopyWithheld.In(lang), http.StatusForbidden)
		return
	}
	h.sendText(w, r, writeCitation(snap, &cite, lang)+"\n")
}

// copyMarks answers the marks of one kind, or of every kind, as one text: the
// groups and the shapes of `yomihon marks --export`, with the reader's drafts,
// which are notes of their own, named among the thoughts. The marks and drafts of
// a note the rules withhold are left out; the page says so beside the button.
func (h *Handler) copyMarks(w http.ResponseWriter, r *http.Request) {
	lang := origin.Language(r)
	snap, allowed := h.sources.Snapshot().Capture(), egress.Allowing(r.Context(), h.sources.Source)
	listed, err := h.listedMarks(snap)
	if err != nil {
		h.sources.Log.Error("read the marks to copy", "error", err)
		http.Error(w, wording.QuestionUnavailable.In(lang), http.StatusInternalServerError)
		return
	}
	orderMarks(listed, pages.MarksOldest)
	asked := pages.ParseMarkKind(r.URL.Query().Get("kind"))
	cited := Citer(snap, allowed, lang)
	citation := func(item *listedMark) (Citation, bool) {
		if item.mark != nil {
			return cited(item.mark)
		}
		rel, _, _ := item.identity()
		return Citation{Path: rel, Title: snap.DeclaredTitle(rel)}, allowed(rel)
	}
	var b strings.Builder
	for _, kind := range pages.MarkKinds {
		if asked != "" && asked != kind {
			continue
		}
		headed := false
		for i := range listed {
			if listed[i].kind() != kind {
				continue
			}
			cite, ok := citation(&listed[i])
			if !ok {
				continue
			}
			if !headed {
				b.WriteString("\n## " + kind.Heading().In(lang) + "\n")
				headed = true
			}
			b.WriteString("\n" + writeCitation(snap, &cite, lang) + "\n")
		}
	}
	if b.Len() == 0 {
		http.Error(w, wording.MarksNoneOfKind.In(lang), http.StatusNotFound)
		return
	}
	h.sendText(w, r, wording.ExportLede.In(lang)+"\n"+b.String())
}

// keptMarks reads the marks, and answers for a process that cannot.
func (h *Handler) keptMarks(w http.ResponseWriter, r *http.Request) ([]machinemarks.Mark, bool) {
	if h.sources.Marks == nil {
		return nil, true
	}
	kept, err := h.sources.Marks()
	if err != nil {
		h.sources.Log.Error("read the marks to copy", "error", err)
		http.Error(w, wording.QuestionUnavailable.In(origin.Language(r)), http.StatusInternalServerError)
		return nil, false
	}
	return kept, true
}

// citeRequest is a passage a page has selected and not marked: where it is, and
// whether it is a block of code and in which language.
type citeRequest struct {
	Path     string `json:"path"`
	Anchor   string `json:"anchor"`
	Quote    string `json:"quote"`
	Code     bool   `json:"code"`
	Language string `json:"language"`
}

// citeSelection answers a passage the reader selected as the text they paste. It
// keeps nothing.
func (h *Handler) citeSelection(w http.ResponseWriter, r *http.Request) {
	lang := origin.Language(r)
	var request citeRequest
	body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCiteBytes))
	body.DisallowUnknownFields()
	if err := body.Decode(&request); err != nil || strings.TrimSpace(request.Quote) == "" {
		http.Error(w, wording.RequestUnreadable.In(lang), http.StatusBadRequest)
		return
	}
	snap := h.sources.Snapshot().Capture()
	if _, ok := readableNote(snap, request.Path); !ok {
		http.Error(w, wording.NoteNotFound.In(lang), http.StatusNotFound)
		return
	}
	cite, ok := Citer(snap, egress.Allowing(r.Context(), h.sources.Source), lang)(&machinemarks.Mark{Path: request.Path, Anchor: request.Anchor, Quote: request.Quote})
	if !ok {
		http.Error(w, wording.CopyWithheld.In(lang), http.StatusForbidden)
		return
	}
	cite.Quote, cite.Code, cite.Language = request.Quote, request.Code, request.Language
	h.sendText(w, r, writeCitation(snap, &cite, lang)+"\n")
}

// writeCitation is Cite with the renderer the note's own page is drawn with.
func writeCitation(snap *snapshot.Generation, c *Citation, lang wording.Lang) string {
	return Cite(c, lang, func(markdown string) string { return snap.Render(c.Path, markdown, lang).HTML })
}

func (h *Handler) sendText(w http.ResponseWriter, r *http.Request, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := io.WriteString(w, text); err != nil { // #nosec G705 -- served as text/plain, with nosniff on every response
		h.sources.Log.Log(r.Context(), origin.WriteFailureLevel(r, err), "send a copy", "error", err)
	}
}
