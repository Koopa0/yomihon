package note

import (
	"net/http"
	"time"

	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/ui/pages"
)

// journal shows the journal one month at a time: the month the address names, or
// the one the journal opens on when it names none or something that is not a
// month.
func (h *Handler) journal(w http.ResponseWriter, r *http.Request) {
	lang := origin.Language(r)
	authority := h.sources.Authority()
	// One reading of the published pointer, so the entries, their days and their
	// languages come from one generation.
	snap := h.sources.Snapshot().Capture()
	pageShell := h.projectShell(authority, snap)
	model := pageShell.Nav
	entries := model.Journal()
	month, named := pages.ParseMonth(r.URL.Query().Get(pages.JournalMonthParam))
	if !named {
		month = pages.JournalOpensAt(entries, pages.MonthOf(time.Now()))
	}
	view := pages.NewJournalIndex(entries, month, model.JournalClosure(), lang, articleLanguageLookup(snap))
	view.Sidebar = pages.NewDrawerSidebar(pageShell, pages.LibraryJournal)
	view.Sidebar.FaultsStated = true
	if err := pages.JournalIndex(view, layouts.ChromeFromRequest(r, view.Title)).Render(r.Context(), w); err != nil {
		h.sources.Log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write journal index", "month", month.String(), "error", err)
	}
}
