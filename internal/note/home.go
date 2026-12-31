package note

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// home renders the desk: four ways into the library, built from one coherent
// snapshot, with whatever is wrong with the vault stated below the seam. It is
// a read face: no status forms or write capability enter the view.
func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	lang := origin.Language(r)
	authority := h.sources.Authority()
	snap := h.sources.Snapshot().Capture()
	// The desk links to the folder's own introduction rather than reprinting
	// it, so nothing here renders it and its absence is not news.
	_, hasReadme := snap.Entry(pages.HomeReadmeRelPath)
	// One reading of the folder's state, used by both halves of the notice
	// below. Read live, it can change between two questions, and the count in
	// the sentence would then be answered by a different set of files than the
	// technical detail beside it lists.
	fresh := snap.Freshness()
	visible := h.projectShell(authority, snap)
	visibleNav := visible.Nav
	articleLang := pages.ArticleLanguageFromSnapshot(snap)
	blocks := pages.NewDeskBlocks(visibleNav, snap.NavigationRoles(), pages.ContractStateFrom(visible.Governed, snap), lang, articleLang)
	// One moment for every age and day the desk states, in the zone of the
	// machine yomihon runs on, which is the reader's own.
	now := time.Now()
	// The reason a way in is empty, stated once at the foot of the page. The
	// desk draws all four ways in, so what it says here is the union of what
	// the four pages behind them say: the write authority, which empties the
	// distribution the folder mode carries; the navigation declaration, which
	// empties the courses and the maps; and the artifact policy, which does
	// both and also takes the knowledge layer off the recent list. The reports
	// are a listing of a directory that no declaration can close, so they add
	// nothing here. A mode added later without its reason reaching this line
	// would empty a block on this page and never say why.
	//
	// The rail no longer carries this on every page, because the rail is now
	// the book being read, which makes this the only place it is said.
	fault := pages.FaultOf(lang,
		authority.Claim(),
		visibleNav.NavigationClosure().Claim(),
		visibleNav.ArtifactClosure().Claim(),
	)
	kept, hasMark := h.sources.Bookmark()
	keptRow := continueRow(&kept, hasMark, snap, visibleNav, lang)
	keptRow.Endpoint = h.sources.MarkAddress
	if keptRow.Show {
		keptRow.Age, keptRow.AgeAt = pages.Ago(kept.At, now, lang), kept.At.Format(time.RFC3339)
	}
	view := pages.HomeView{
		VaultID:        h.vaultID,
		VaultName:      visible.VaultName,
		VaultPath:      vault.Tilde(h.sources.Source.Name()),
		Fault:          fault,
		Marks:          h.newestMarks(snap, authority, lang),
		PrivacyFault:   pages.FaultOf(lang, snap.PrivacyPolicy().Claim()),
		Degraded:       degradedNotice(&fresh, lang),
		DegradedDetail: blockedDetail(fresh.Blocked),
		Notices:        folderNotices(fresh.Root, lang),
		Blocks:         blocks,
		ReadmeMissing:  !hasReadme,
		Continue:       keptRow,
		Recent:         pages.NewRecentShelf(visibleNav.KnowledgeNotes(), now, lang, articleLang),
		Sidebar:        pages.NewLibrarySidebar(visible, pages.LibraryDesk, ""),
	}
	view.Sidebar.FaultsStated = true
	if err := pages.Home(view, layouts.ChromeFromRequest(r, "")).Render(r.Context(), w); err != nil {
		h.sources.Log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write home page", "error", err)
	}
}

// continueRow is the desk's way back to the place the reader kept.
//
// The note it names is resolved inside snap — the same generation the rest of
// the page was built from — so the row's sentence about the note having
// changed is decided against the version this desk is describing, rather than
// against whatever the folder holds a moment later. An identity that no longer
// matches still goes to the mark: it is the reader's own best pointer, and the
// sentence says why the place may have moved rather than withholding it.
func continueRow(kept *mark.Bookmark, hasMark bool, snap *snapshot.Generation, model *nav.Model, lang wording.Lang) pages.ContinueRow {
	if !hasMark {
		return pages.ContinueRow{}
	}
	reading, found := snap.Note(kept.RelPath)
	if !found {
		// Nothing is cleared. The reader did not ask for that, and a note can
		// be missing from one generation because the folder was mid-write.
		return pages.ContinueRow{Show: true, Title: kept.RelPath, Notice: wording.BookmarkNoteGone.In(lang)}
	}
	row := pages.ContinueRow{
		Show:     true,
		Title:    cmp.Or(reading.Title, kept.RelPath),
		Language: reading.Language,
		Href:     pages.ResumeHref(kept.RelPath, kept.Anchor, kept.Offset),
		Section:  newPlaceResolver(snap, lang).label(kept.RelPath, kept.Anchor),
	}
	row.Kicker, row.KickerLanguage = continueKicker(model, snap, kept.RelPath)
	if hex.EncodeToString(reading.ContentIdentity[:]) != kept.Identity {
		row.Notice = wording.BookmarkNoteChanged.In(lang)
	}
	return row
}

// continueKicker says where the kept note sits: the course that walks it and
// the part of that course, and for a note no course walks the folder it is in.
// A note two courses walk is placed in the first, as the course page that
// leads to it is.
func continueKicker(model *nav.Model, snap *snapshot.Generation, rel string) (kicker, language string) {
	if steps := model.PathNeighbors(rel); len(steps) > 0 {
		parts := []string{steps[0].PathTitle}
		if place, ok := model.PathPlace(rel, steps[0].PathRelPath); ok && place.Part != "" {
			parts = append(parts, place.Part)
		}
		language = ""
		if note, ok := snap.Note(steps[0].PathRelPath); ok {
			language = note.Language
		}
		return strings.Join(parts, " · "), language
	}
	if dir := path.Dir(rel); dir != "." {
		return dir, ""
	}
	return "", ""
}

// degradedNotice states, in the reader's language, that the snapshot behind
// the page could not read everything, so the content may be incomplete or held
// at an older generation. Empty when the snapshot is whole and current, which
// is the ordinary case and renders nothing.
func degradedNotice(fresh *snapshot.Freshness, lang wording.Lang) string {
	n := len(fresh.Blocked)
	if n == 0 {
		return ""
	}
	if n == 1 {
		return fmt.Sprintf(wording.DegradedNoticeOne.In(lang), n)
	}
	return fmt.Sprintf(wording.DegradedNoticeMany.In(lang), n)
}

// blockedDetail joins the blocked paths and their errors into the technical
// detail shown beside the notice, in the same shape other diagnostics use.
func blockedDetail(blocked []snapshot.BlockedSource) string {
	parts := make([]string, 0, len(blocked))
	for _, source := range blocked {
		if source.Reason == "" {
			parts = append(parts, source.Path)
			continue
		}
		parts = append(parts, source.Path+": "+source.Reason)
	}
	return strings.Join(parts, "; ")
}
