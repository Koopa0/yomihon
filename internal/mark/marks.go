package mark

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/wording"
)

// The reasons a 409 gives, which the page tells apart: a page that is old, a
// send that came after a newer send of the same edit, and a mark that is not
// there; and the two a 422 gives: a passage that cannot be told from another,
// and no room for one more mark.
const (
	reasonStale      = "stale"
	reasonSuperseded = "superseded"
	reasonGone       = "gone"
	reasonPlace      = "place"
	reasonLimit      = "limit"
)

// placedMark is a mark as a route answers with it: the mark as it is kept, where
// it stands in its note now, and the name of the value it is, which a change
// made from it sends back.
type placedMark struct {
	machinemarks.Mark

	Placement string `json:"placement"`
	Seen      string `json:"seen"`
	// Note is the mark as the reading page draws it in the margin, in the words
	// of the page's language, for a page that has just kept or changed it. It is
	// left out of a mark that is deleted, and where nothing draws one.
	Note string `json:"note,omitempty"`
}

// NoteDrawer draws a mark as the reading page draws it beside its text. The page
// that answers for a note is the one that knows how, so the routes ask it: a
// page that drew the same mark twice, once on arrival and once in a script,
// would be free to draw two different things.
type NoteDrawer interface {
	// Note is the margin note of m as a fragment of markup, or empty where the
	// mark has none to draw: a highlight on a passage is drawn in the text alone.
	Note(ctx context.Context, m *machinemarks.Mark, placement string, lang wording.Lang) string
}

// addRequest is what a page sends to leave a mark. The id, the time and the
// identity are not in it: the server makes them.
type addRequest struct {
	// ID is an id the page made for this mark, 32 lowercase hex digits, and is
	// optional. A page that sends one can send the same request again when an
	// answer never reached it: the mark with that id is the answer, and nothing
	// is kept twice.
	ID     string            `json:"id"`
	Kind   machinemarks.Kind `json:"kind"`
	Path   string            `json:"path"`
	Anchor string            `json:"anchor"`
	Quote  string            `json:"quote"`
	Before string            `json:"before"`
	After  string            `json:"after"`
	Body   string            `json:"body"`
	// Edit is the sitting the words were written in, optional: a later send of it
	// under the same id puts its words on the mark.
	Edit *machinemarks.Edit `json:"edit"`
}

// reviseRequest is what a page sends to change a mark: what it had read of the
// mark, which sitting this send is of, and the words or the resolution that are
// new. A field it leaves out is left as it is.
type reviseRequest struct {
	baseRequest

	// Kind is the state the mark is turned into. A mark keeps its id and its
	// words through a change of state; what the new state does not hold is
	// refused.
	Kind     *machinemarks.Kind `json:"kind"`
	Body     *string            `json:"body"`
	Resolved *bool              `json:"resolved"`
}

// baseRequest is what a page sends to delete a mark, or to undo that, and with
// every other change. Seen is the seen it was answered with last, and is not
// optional.
type baseRequest struct {
	Seen string             `json:"seen"`
	Edit *machinemarks.Edit `json:"edit"`
}

// refusalBody is a refusal a page tells apart from the others.
type refusalBody struct {
	Reason string `json:"reason"`
	Seen   string `json:"seen,omitempty"`
}

// refuseWrite answers a write the reader folder cannot take, which a page does
// not offer and a request that was made by hand is told. Why is for the log.
func (h *Handler) refuseWrite(w http.ResponseWriter, r *http.Request) bool {
	err := h.vaultMarks.Writable()
	if err == nil {
		return false
	}
	h.log.Warn("a mark was refused: the reader folder cannot be written to", "error", err)
	http.Error(w, wording.MarkNotKept.In(origin.Language(r)), http.StatusUnprocessableEntity)
	return true
}

// addMark keeps a mark of any kind, at a place in a note this vault holds and on
// words the note has. A highlight or a question already kept in that place is the
// answer, and is not kept twice; a thought is always new.
func (h *Handler) addMark(w http.ResponseWriter, r *http.Request) {
	const doing = "keep a mark"
	w.Header().Set("Cache-Control", "no-store")
	var request addRequest
	if !h.decode(w, r, &request, maxMarkBytes) || h.refuseWrite(w, r) {
		return
	}
	page, readable := h.places.Reading(request.Path, origin.Language(r))
	if !readable {
		h.refuse(w, r, fmt.Errorf("%w: not a note this vault holds", machinemarks.ErrInvalid), doing)
		return
	}
	m := machinemarks.Mark{
		ID: request.ID, Kind: request.Kind, Path: request.Path, Anchor: request.Anchor,
		Quote: request.Quote, Before: request.Before, After: request.After,
		Identity: page.Identity, Body: request.Body, At: stamp(),
	}
	if m.ID == "" {
		m.ID = newID()
	}
	if err := m.Validate(); err != nil {
		h.refuse(w, r, err, doing)
		return
	}
	view, err := h.vaultMarks.View()
	if err != nil {
		h.refuse(w, r, err, doing)
		return
	}
	// A mark that is there already stands, whatever became of the note since.
	if len(view.Values(m.ID)) == 0 && !h.standsIn(&m, &page) {
		err = errNotOnePlace
		if m.Quote == "" {
			err = fmt.Errorf("%w: not a section of the note", machinemarks.ErrInvalid)
		}
		h.refuse(w, r, err, doing)
		return
	}
	line, added, err := h.vaultMarks.Add(&m, request.Edit)
	if err != nil {
		h.refuse(w, r, err, doing)
		return
	}
	status := http.StatusOK
	if added {
		status = http.StatusCreated
	}
	h.send(w, r, status, &line)
}

// newID makes the name of a new mark: 128 random bits, which two marks never
// share.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never returns an error
	return hex.EncodeToString(b[:])
}

// standsIn reports whether m can be kept in the note page is: the anchor is a
// place the note renders, and the words are in it exactly as chosen, at one
// place. Words the note never had are not a mark, and neither are words at
// several places that what was sent around them does not tell apart. The words
// around them are kept as they were sent, to place the words again later.
func (h *Handler) standsIn(m *machinemarks.Mark, page *Page) bool {
	if !h.places.HasPlace(m.Path, m.Anchor) {
		return false
	}
	found := Locate(page.Text, []string{m.Anchor}, m)
	if m.Quote == "" {
		return found.Status == SectionOnly
	}
	return found.Status == Found && found.Exact
}

// getMark answers a mark as it is now: the value that counts, and what names it,
// which a change is sent on top of. A deleted mark is answered too, with deleted
// set, so that what was deleted can be put back.
func (h *Handler) getMark(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	view, err := h.vaultMarks.View()
	if err != nil {
		h.refuse(w, r, err, "read a mark")
		return
	}
	values := view.Values(r.PathValue("id"))
	if len(values) == 0 {
		h.absent(w, r)
		return
	}
	h.send(w, r, http.StatusOK, &values[0])
}

// reviseMark changes the words of a thought or of a question, turns a mark into
// another state, or resolves or reopens a question.
func (h *Handler) reviseMark(w http.ResponseWriter, r *http.Request) {
	var request reviseRequest
	h.change(w, r, &request, &request.baseRequest, "change a mark", func(was machinemarks.Mark) (machinemarks.Mark, error) {
		return revised(&was, &request, stamp())
	})
}

// removeMark deletes a mark and answers with it as it was, deleted. The words
// stay in the mark's line, so that it can be put back.
func (h *Handler) removeMark(w http.ResponseWriter, r *http.Request) {
	var request baseRequest
	h.change(w, r, &request, &request, "delete a mark", func(was machinemarks.Mark) (machinemarks.Mark, error) {
		if was.Deleted {
			return was, ErrGone
		}
		was.Deleted = true
		return was, nil
	})
}

// putBack puts back a mark that was deleted, with the words it was deleted with.
// It takes back the deletion the page names and no later one.
func (h *Handler) putBack(w http.ResponseWriter, r *http.Request) {
	var request baseRequest
	h.change(w, r, &request, &request, "put a mark back", func(was machinemarks.Mark) (machinemarks.Mark, error) {
		was.Deleted = false
		return was, nil
	})
}

// change reads request, whose base is in it, gives the mark the value next makes
// of it, and answers with it.
func (h *Handler) change(w http.ResponseWriter, r *http.Request, request any, base *baseRequest, doing string, next func(machinemarks.Mark) (machinemarks.Mark, error)) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.decode(w, r, request, maxMarkBytes) || h.refuseWrite(w, r) {
		return
	}
	line, err := h.vaultMarks.Change(r.PathValue("id"), Base{Seen: base.Seen, Edit: base.Edit}, next)
	if err != nil {
		h.refuse(w, r, err, doing)
		return
	}
	h.send(w, r, http.StatusOK, &line)
}

// revised is the mark m with what a request changes of it, which only a mark of
// the state that has it may have: words are a thought's and a question's, a
// resolution a question's. A state is turned into another with its words as they
// are sent, so a thought turned into a highlight is sent with none. Resolving a
// question that is resolved already leaves the time it was resolved at;
// reopening it clears the time.
func revised(was *machinemarks.Mark, r *reviseRequest, now time.Time) (machinemarks.Mark, error) {
	m := *was
	if m.Deleted {
		return machinemarks.Mark{}, ErrGone
	}
	if r.Body == nil && r.Resolved == nil && r.Kind == nil {
		return machinemarks.Mark{}, fmt.Errorf("%w: nothing to change", machinemarks.ErrInvalid)
	}
	if r.Kind != nil {
		m.Kind = *r.Kind
	}
	if r.Resolved != nil && m.Kind != machinemarks.Question {
		return machinemarks.Mark{}, fmt.Errorf("%w: only a question is resolved", machinemarks.ErrInvalid)
	}
	if r.Body != nil {
		m.Body = *r.Body
	}
	if r.Resolved != nil {
		switch {
		case !*r.Resolved:
			m.Resolved = time.Time{}
		case m.Resolved.IsZero():
			m.Resolved = now
		}
	}
	if err := m.Validate(); err != nil {
		return machinemarks.Mark{}, err
	}
	return m, nil
}

// errNotOnePlace means a passage is not in its note, or is there more than once
// with nothing to say which was meant.
var errNotOnePlace = errors.New("the passage does not stand at one place")

// statusOf is the one place a refusal of the marks becomes a status and the
// reason, where there is one a page tells apart.
func statusOf(err error) (status int, reason, seen string) {
	if stale, ok := errors.AsType[*StaleError](err); ok {
		return http.StatusConflict, reasonStale, stale.Seen
	}
	switch {
	case errors.Is(err, ErrNoBase):
		return http.StatusBadRequest, "", ""
	case errors.Is(err, ErrNoMark):
		return http.StatusNotFound, "", ""
	case errors.Is(err, ErrSuperseded):
		return http.StatusConflict, reasonSuperseded, ""
	case errors.Is(err, ErrGone):
		return http.StatusConflict, reasonGone, ""
	case errors.Is(err, ErrFull):
		return http.StatusUnprocessableEntity, reasonLimit, ""
	case errors.Is(err, errNotOnePlace):
		return http.StatusUnprocessableEntity, reasonPlace, ""
	case errors.Is(err, machinemarks.ErrInvalid):
		return http.StatusUnprocessableEntity, "", ""
	default:
		return http.StatusInternalServerError, "", ""
	}
}

// refuse answers for a write that did not happen, or a read that could not be
// made, saying no more than the reader can act on.
func (h *Handler) refuse(w http.ResponseWriter, r *http.Request, err error, doing string) {
	lang := origin.Language(r)
	status, reason, seen := statusOf(err)
	if status == http.StatusUnprocessableEntity {
		h.log.Warn("a mark was refused", "doing", doing, "error", err)
	}
	switch {
	case reason != "":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		body := refusalBody{Reason: reason, Seen: seen}
		if encodeErr := json.NewEncoder(w).Encode(&body); encodeErr != nil {
			h.log.Log(r.Context(), origin.WriteFailureLevel(r, encodeErr), "send a refusal", "error", encodeErr)
		}
	case status == http.StatusNotFound:
		h.absent(w, r)
	case status == http.StatusBadRequest:
		http.Error(w, wording.RequestUnreadable.In(lang), status)
	case status == http.StatusUnprocessableEntity:
		http.Error(w, wording.MarkNotKept.In(lang), status)
	case errors.Is(err, ErrUnreadable):
		h.log.Error("read the marks", "doing", doing, "directory", h.store.Dir(), "error", err)
		http.Error(w, wording.QuestionUnavailable.In(lang), status)
	default:
		h.log.Error("write the marks", "doing", doing, "directory", h.store.Dir(), "error", err)
		http.Error(w, wording.QuestionNotStored.In(lang), status)
	}
}

// send answers with the mark of a line, where it stands in its note now, and what
// names the line.
func (h *Handler) send(w http.ResponseWriter, r *http.Request, status int, line *machinemarks.Line) {
	lang, m := origin.Language(r), &line.Mark
	answer := placedMark{Mark: *m, Placement: h.placement(m, lang), Seen: line.Seen()}
	if drawer, ok := h.places.(NoteDrawer); ok && !m.Deleted {
		answer.Note = drawer.Note(r.Context(), m, answer.Placement, lang)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(&answer); err != nil {
		h.log.Log(r.Context(), origin.WriteFailureLevel(r, err), "send a mark", "error", err)
	}
}

// placement says where m stands in its note as the note is now.
func (h *Handler) placement(m *machinemarks.Mark, lang wording.Lang) string {
	page, readable := h.places.Reading(m.Path, lang)
	if !readable {
		return placedChanged
	}
	var sections []string
	if h.places.HasPlace(m.Path, m.Anchor) {
		sections = []string{m.Anchor}
	}
	switch Locate(page.Text, sections, m).Status {
	case Found:
		return placedFound
	case SectionOnly:
		return placedSection
	default:
		return placedChanged
	}
}
