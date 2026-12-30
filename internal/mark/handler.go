package mark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/wording"
)

// writeContext is the context a change of the reader's marks is made under: the
// request's, without its cancellation. A change the server has received is made
// even when the page that sent it has gone, a page left as its words were sent
// or a fetch the browser gave up on, since what the reader wrote is theirs to
// keep. Each of its waits for a lock is bounded by confdir.LockWait on its own:
// the vault's, and the ledger's for each line it records. Its wait for a change
// of this process already under way, which machinemarks makes one at a time, is
// not bounded.
func writeContext(r *http.Request) context.Context {
	return context.WithoutCancel(r.Context())
}

// The paths the Handler answers at. They are exported because the route and the
// address a reading page posts to are decided on two sides of a package
// boundary: the command reads them from here and hands them to the page, which
// renders them rather than spelling its own. An address written twice is one
// that drifts.
const (
	BookmarkPath = "/bookmark"
	MarkPath     = "/mark"
	FinishedPath = "/finished"
)

// Places says whether a note is readable now and renders an anchor, and what
// words it holds. An empty anchor names the note as a
// whole. The routes keep a mark only in a note this reports readable, so none
// stores a path the vault never showed. The mark route also asks
// about the anchor; the bookmark route holds its anchor to a shape only.
// Reading is what a quote is found in, in the language the page is drawn in,
// because a page's own words (a callout's title, a footnote's label) are part
// of what a reader selects.
type Places interface {
	HasPlace(rel, anchor string) bool
	Reading(rel string, lang wording.Lang) (Page, bool)
}

// Handler serves the routes a mark reaches the process through, and the ones a
// page reads the marks back from.
//
// A page cannot write a file, so a mark travels over a route of its own on the
// same loopback listener, with a body cap. They are not a face an agent has any
// business calling: these endpoints are the reader's. The routes that write
// refuse a request another origin made (the command wraps them in
// http.NewCrossOriginProtection and origin.LoopbackOnly) and a vault whose
// reader folder cannot be written to.
//
// It keeps a mark only in a note the vault holds now. The path is the one field
// of a mark that can reach the desk as text, so a path nobody's note carries is
// refused rather than stored for a later page to print. It reaches the
// highlights, thoughts and questions only through VaultMarks, which keeps them
// in the vault's machine files, and the bookmark and finished notes only
// through a Store, which keeps them in the configuration directory.
type Handler struct {
	store      *Store
	vaultMarks *VaultMarks
	places     Places
	log        *slog.Logger
}

// NewHandler wires the routes around a Store, the marks of the vault and
// the vault whose notes a mark may name.
func NewHandler(store *Store, vaultMarks *VaultMarks, places Places, log *slog.Logger) *Handler {
	if store == nil {
		panic("mark: NewHandler requires a non-nil Store")
	}
	if vaultMarks == nil {
		panic("mark: NewHandler requires a non-nil VaultMarks")
	}
	if places == nil {
		panic("mark: NewHandler requires a non-nil Places")
	}
	if log == nil {
		panic("mark: NewHandler requires a non-nil logger")
	}
	return &Handler{store: store, vaultMarks: vaultMarks, places: places, log: log}
}

// Register mounts the routes. The serving command supplies the loopback and
// cross-origin protections.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+BookmarkPath, h.getBookmark)
	mux.HandleFunc("PUT "+BookmarkPath, h.putBookmark)
	mux.HandleFunc("DELETE "+BookmarkPath, h.removeBookmark)
	mux.HandleFunc("POST "+MarkPath, h.addMark)
	mux.HandleFunc("GET "+MarkPath+"/{id}", h.getMark)
	mux.HandleFunc("PUT "+MarkPath+"/{id}", h.putBack)
	mux.HandleFunc("PATCH "+MarkPath+"/{id}", h.reviseMark)
	mux.HandleFunc("DELETE "+MarkPath+"/{id}", h.removeMark)
	mux.HandleFunc("GET "+FinishedPath, h.getFinished)
	mux.HandleFunc("PUT "+FinishedPath+"/{path...}", h.finish(true))
	mux.HandleFunc("DELETE "+FinishedPath+"/{path...}", h.finish(false))
}

// getBookmark answers where the bookmark kept now is, for a page that was drawn
// before it was last set: one shown again from the browser's cache is the page
// of the visit before, and what it draws of the place is that visit's. It names
// the note, the anchor, how far below it and when, which is all a page needs to
// tell whether the place is in it, where, and how old it is; the identity is
// the page's own business and is not sent. It answers no content where none is
// kept. The browser is told not to keep the answer: one that was kept
// would be the staleness this exists to remove.
//
// A file that cannot be read answers no content too, and is logged: the page
// asked on the reader's behalf, and there is nowhere to continue from.
func (h *Handler) getBookmark(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	b, found, err := h.store.Bookmark()
	if err != nil {
		h.log.Warn("read the bookmark", "directory", h.store.Dir(), "error", err)
	}
	if err != nil || !found {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err = json.NewEncoder(w).Encode(struct {
		Path   string    `json:"path"`
		Anchor string    `json:"anchor"`
		Offset int       `json:"offset"`
		At     time.Time `json:"at"`
	}{Path: b.RelPath, Anchor: b.Anchor, Offset: b.Offset, At: b.At}); err != nil {
		h.log.Log(r.Context(), origin.WriteFailureLevel(r, err), "send the bookmark", "error", err)
	}
}

// refuseBookmark answers for a bookmark that was not kept or cleared.
//
// The reader wrote none of the fields of a refused one, so the refusal is a
// fault in the page rather than something they can correct. It is logged where
// it can be acted on and answered with the one sentence they can use.
func (h *Handler) refuseBookmark(w http.ResponseWriter, r *http.Request, err error, doing string) {
	lang := origin.Language(r)
	if errors.Is(err, ErrChanged) {
		http.Error(w, wording.BookmarkMovedElsewhere.In(lang), http.StatusConflict)
		return
	}
	if errors.Is(err, ErrInvalid) {
		h.log.Warn("a bookmark was refused", "doing", doing, "error", err)
		http.Error(w, wording.BookmarkRefused.In(lang), http.StatusUnprocessableEntity)
		return
	}
	h.log.Error("write the bookmark", "doing", doing, "directory", h.store.Dir(), "error", err)
	http.Error(w, wording.BookmarkNotStored.In(lang), http.StatusInternalServerError)
}

// setBookmark stores b and answers the one it replaced, if that is the one
// expect names, when its shape is one progress.json holds and its note is one the
// vault holds. The shape is judged first, so a path no note could carry never
// reaches the vault to be looked up.
//
// Only the note is asked after: the empty anchor names it as a whole. An anchor
// is any id the rendered body carries — a block address or a footnote as
// readily as a heading — and the vault's answer for an anchor covers headings
// alone, so asking it about the anchor would refuse a place a reading page
// honestly stamps. The anchor stays bounded by its shape, and it only ever
// reaches the desk inside an address.
func (h *Handler) setBookmark(b *Bookmark, expect *Expectation) (Bookmark, bool, error) {
	if err := validateBookmark(b); err != nil {
		return Bookmark{}, false, err
	}
	if !h.places.HasPlace(b.RelPath, "") {
		return Bookmark{}, false, fmt.Errorf("%w: %q is not a note this vault holds", ErrInvalid, b.RelPath)
	}
	return h.store.MoveBookmark(b, expect)
}
