// Package course serves a study path as a course: the study-path tree with a
// switcher across every study path in the vault, and the same course read
// aloud. The tree reads paths the navigation model already parsed; the
// listening page renders each lesson the course teaches, because a note's
// read-aloud markers survive only into rendered HTML and the snapshot keeps
// none.
package course

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// RequestSnapshot is everything one study-path request reads, captured
// together. The shell and the generation it was projected from arrive as one
// answer because a page that took them from two readings of the published
// pointer can state a course's names from one version of the vault and its
// declared languages from another. Deriving the shell here instead is not open
// to this package: the projection also needs the contract authority, which
// the study-path face has no other reason to hold.
type RequestSnapshot struct {
	Shell      nav.Shell
	Generation *snapshot.Generation
	// Kept is the place the reader deliberately left off at and Marked whether
	// they left one. A course compares the note it names against the rows it
	// already lists and follows nothing: a place kept anywhere else changes
	// nothing about the page.
	Kept   mark.Bookmark
	Marked bool
	// Finished is the notes the reader has finished, by path, and nil where this
	// process has nowhere to keep them.
	Finished map[string]bool

	// Authority answers which note type this vault files its course members
	// as. It may be absent, and the listening page then teaches nothing rather
	// than guessing at the name.
	Authority LessonTypes
}

// LessonTypes is the sliver of the contract authority this face needs,
// declared at the consumer.
type LessonTypes interface {
	// IsLessonType reports whether noteType is the type the vault files its
	// course members as.
	IsLessonType(noteType string) bool
}

// Handler serves the study-path page and the same course read aloud.
type Handler struct {
	current func() RequestSnapshot
	log     *slog.Logger
}

// New wires the course feature. Every dependency must be non-nil: a nil
// is a wiring bug that must fail here, not on the first request.
func New(current func() RequestSnapshot, log *slog.Logger) *Handler {
	if current == nil {
		panic("course: New requires a non-nil current-generation provider")
	}
	if log == nil {
		panic("course: New requires a non-nil Log")
	}
	return &Handler{current: current, log: log}
}

// The addresses a course answers at. A course used to be a study path with a
// syllabus page, and a reader may still hold a link or a bookmark written then:
// both old addresses answer with a permanent redirect to the same place under
// the new one, and nothing is served at them.
const (
	coursesIndex = "/courses"
	courseRoute  = "/courses/"

	retiredIndex = "/paths"
	retiredRoute = "/syllabus/"
)

// Register mounts the course index, one course's own page, and that course read
// aloud, and the two retired addresses that lead to the first two.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+coursesIndex, h.index)
	mux.HandleFunc("GET "+courseRoute+"{path...}", h.show)
	mux.HandleFunc("GET "+retiredIndex, movedTo(coursesIndex))
	mux.HandleFunc("GET "+retiredRoute+"{path...}", movedTo(courseRoute))
	mux.HandleFunc("GET /listen/{path...}", h.listen)
}

// movedTo answers a retired address with a permanent redirect to the address
// that replaced it. The part of the path after the retired prefix and the whole
// query are carried over untouched and still escaped, so a course whose name
// needed escaping, and the "from" a note names itself with, arrive intact.
func movedTo(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		where := target
		if target == courseRoute {
			where += strings.TrimPrefix(r.URL.EscapedPath(), retiredRoute)
		}
		if r.URL.RawQuery != "" {
			where += "?" + r.URL.RawQuery
		}
		// The target always begins with the fixed address of the course routes,
		// so no part of the request can make it leave this server.
		http.Redirect(w, r, where, http.StatusMovedPermanently) // #nosec G710 -- where starts with a constant path on this server
	}
}

// show renders the study-path whose vault path matches the request. An unknown
// path, and an empty model before the first scan, both answer the not-found
// page rather than a line of text.
func (h *Handler) show(w http.ResponseWriter, r *http.Request) {
	// A vault holds its names composed and a request can carry either spelling
	// of the same letter, so the name is composed before it is looked up.
	rel := vault.NormalizeNFC(r.PathValue("path"))

	lang := origin.Language(r)
	request := h.current()
	shell := request.Shell
	current := shell.Nav.Path(rel)
	if current == nil {
		h.refuseCourse(w, r, &shell, lang, "study-path", rel)
		return
	}

	// Where the reader is in this course, as the note they opened it from. It
	// is composed like the path above, because it names the same kind of thing
	// and a query can carry either spelling too. Nothing is followed: the value
	// is compared against the rows this course already lists, so a note the
	// course does not teach — and a reader who arrived from the desk carrying
	// nothing — marks no row.
	cover := pages.CourseCover{
		Here:     vault.NormalizeNFC(r.URL.Query().Get(pages.CourseFromParam)),
		Finished: request.Finished,
	}
	cover.OpeningHTML, cover.OpeningLanguage = h.opening(request.Generation, rel, lang)
	// The page that plays the course is offered only where it has something to
	// play, which is asked of the same reading of each lesson that page makes.
	cover.Listenable = listenable(current, &request, lang)
	if request.Marked {
		cover.KeptNote = request.Kept.RelPath
		cover.KeptHref = pages.ResumeHref(request.Kept.RelPath, request.Kept.Anchor, request.Kept.Offset)
	}

	view := pages.BuildPathView(current, &cover)
	if request.Finished != nil {
		view.FinishedAddress = mark.FinishedPath
	}
	view.Sidebar = pages.NewLibrarySidebar(shell, pages.LibraryCourses, "")
	if err := pages.Syllabus(view, layouts.ChromeFromRequest(r, current.Title)).Render(r.Context(), w); err != nil {
		h.log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write course page", "path", rel, "error", err)
	}
}

// refuseCourse answers a request for a course the navigation model does not
// hold. Two causes empty the model of a course the reader was just reading, and
// only one of them is an address that names nothing: a contract whose bytes
// changed after yomihon read it stops yomihon projecting any course until it is
// started again, and a 404 that suggests a mistyped address sends the author
// who has just edited the contract looking in the wrong place. That cause is
// read from the closure's reason, never from its words, and says to restart.
//
// face names the route for the log line a failed write leaves behind, and rel
// is the course name the reader asked for, as the log has always recorded it.
func (h *Handler) refuseCourse(w http.ResponseWriter, r *http.Request, shell *nav.Shell, lang wording.Lang, face, rel string) {
	if shell.Nav.DeclaredClosure().Reason() == schema.ReasonContractChanged {
		chrome := layouts.ChromeFromRequest(r, wording.ContractChangedTitle.In(lang))
		if err := pages.WriteContractChanged(r.Context(), w, chrome); err != nil {
			h.log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write "+face+" contract-changed page", "path", rel, "error", err)
		}
		return
	}
	view := pages.NotFoundView{Asked: r.URL.Path, Sidebar: pages.NewDrawerSidebar(*shell, pages.LibraryNone)}
	// The title names which route refused; the page below it is shared.
	chrome := layouts.ChromeFromRequest(r, wording.CourseNotFound.In(lang))
	if err := pages.WriteNotFound(r.Context(), w, view, chrome); err != nil {
		h.log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write "+face+" not-found page", "path", rel, "error", err)
	}
}

// opening is the course note's own words above its first heading, rendered, and
// the language that note declared them in.
//
// It is rendered through the generation the rest of the page was built from, so
// a link the author wrote in those words resolves against the vault the page is
// describing rather than against whatever the folder holds a moment later. The
// places inside it come off afterwards: the opening shares a document with the
// course below it, and every name it brought would be a second element
// answering to one the page already has.
//
// A note this generation has no reading of — the file went missing between the
// scan and this request — has no opening to print, and the page draws none. The
// course itself is drawn from navigation and stands either way.
func (h *Handler) opening(snap *snapshot.Generation, rel string, lang wording.Lang) (html, language string) {
	note, ok := snap.Note(rel)
	if !ok {
		return "", ""
	}
	source := render.Opening(note.Body)
	if source == "" {
		return "", ""
	}
	return render.StripAnchors(snap.RenderExcerptIn(openingRegion, rel, source, lang).HTML), note.Language
}

// openingRegion names the cover's opening among the separately rendered bodies
// one page can carry, so a footnote the author wrote in it cannot answer to an
// id something else already claimed. It is fixed rather than counted: a course
// prints one opening and every reader of the page receives the same bytes.
const openingRegion = "c-"
