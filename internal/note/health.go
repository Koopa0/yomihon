package note

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/shell"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// health renders the whole-folder view of what needs attention. Every fact on
// it is already computed for the single-note pages; nobody opens every note, so
// gathering them is the only way they are ever seen.
//
// The gathering itself is shared, because the foot of every rail says how many
// of these there are and a second count worked out beside the rail would be the
// number that disagrees with this page. What is decided here is what each row
// is called and in which language, which is a question about this request.
func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	lang := origin.Language(r)
	authority := h.sources.Authority()
	snap := h.sources.Snapshot().Capture()
	pageShell := h.projectShell(authority, snap)
	found := shell.GatherFindings(snap)
	articleLang := articleLanguageLookup(snap)
	contract := h.enumContract(authority)
	view := pages.HealthView{
		Unwritten:             healthLinks(found.Unwritten, articleLang),
		TitleOnly:             healthTitleLinks(found.TitleOnly, articleLang),
		Islands:               healthIslands(found.Islands, lang, articleLang),
		IslandCount:           healthIslandCount(found.Islands),
		Collisions:            healthCollisions(found.Collisions, articleLang),
		Blocked:               healthBlocked(found.Blocked),
		Notices:               folderNotices(found.Root, lang),
		Skipped:               healthSkipped(found.Skipped, lang),
		FrontmatterUnreadable: healthNoteFindings(found.FrontmatterUnreadable, snap, lang, contract, articleLang),
		SchemaFaults:          healthNoteFindings(found.SchemaFaults, snap, lang, contract, articleLang),
		NavigationFaults:      healthNavigationFaults(found.NavigationFaults, articleLang),
		UnmappedConcepts:      noteRefs(found.UnmappedConcepts, articleLang),
		EmptyBranches:         healthEmptyBranches(found.EmptyBranches, articleLang),
		InstanceScopeUnknown:  pages.FaultOf(lang, found.InstanceScopeUnknown),
		SchemaScopeUnknown:    schemaScopeUnknown(authority, pages.ContractStateFrom(pageShell.Governed, snap), lang),
		LastComplete:          lastCompleteBuild(found.LastComplete),
		// A word the table cannot order by leaves the page in its default
		// order: the reader asked for this page, and the ordering is how it is
		// laid out rather than what it is about.
		Sort: pages.ParseHealthColumn(r.URL.Query().Get("sort")),
		// A stretch of the table the report does not have leaves the reader on
		// its first page, for the same reason: which rows are on screen is how
		// the page is laid out.
		Page:    pages.ParsePageNumber(r.URL.Query().Get("page")),
		Sidebar: pages.NewDrawerSidebar(pageShell, pages.LibraryNone),
	}
	if err := pages.Health(view, layouts.ChromeFromRequest(r, wording.HealthTitle.In(lang))).Render(r.Context(), w); err != nil {
		h.sources.Log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write health page", "error", err)
	}
}

// schemaScopeUnknown is why the notes' frontmatter was not held against the
// rules file. A folder that has none states nothing, because there were no rules
// to hold it against; one whose rules file arrived after yomihon started has
// rules that nothing has read.
func schemaScopeUnknown(authority schema.Authority, contract pages.ContractState, lang wording.Lang) pages.Fault {
	if contract == pages.ContractUnloaded {
		return pages.Fault{Said: wording.JoinGuide(wording.IndexContractUnloaded, wording.RestartYomihon, lang)}
	}
	return pages.FaultOf(lang, authority.Claim())
}

// healthEmptyBranches carries each map that has a heading no note stands under
// across to the page, marked with the language its author wrote it in.
func healthEmptyBranches(found []snapshot.HealthEmptyBranch, articleLang pages.ArticleLanguageFor) []snapshot.HealthEmptyBranch {
	out := make([]snapshot.HealthEmptyBranch, len(found))
	for i, branch := range found {
		branch.Map = noteRef(branch.Map, articleLang)
		out[i] = branch
	}
	return out
}

// healthNoteFindings carries the gathered notes the schema had something to say
// about across to the page, each with what was said, in the sentences the note's
// own page says it in, so one fault is not described twice in two ways.
func healthNoteFindings(found []snapshot.HealthNoteFindings, snap *snapshot.Generation, lang wording.Lang, contract *schema.Contract, articleLang pages.ArticleLanguageFor) []pages.HealthNoteFindings {
	out := make([]pages.HealthNoteFindings, 0, len(found))
	for _, row := range found {
		reading, _ := snap.Note(row.Note.RelPath)
		var says [][]wording.SchemaPart
		if reading.FrontmatterUnclosed {
			says = append(says, []wording.SchemaPart{{Text: wording.HealthFrontmatterUnclosed.In(lang)}})
		}
		for _, notice := range schemaNotices(snap.SchemaFindings(row.Note.RelPath), &reading, lang, contract) {
			says = append(says, slices.Concat(notice.Says, wording.AllowedEnumValues(lang, notice.Field, notice.Known)))
		}
		out = append(out, pages.HealthNoteFindings{
			Note:     noteRef(row.Note, articleLang),
			Severity: row.Severity,
			Count:    row.Count,
			Says:     says,
		})
	}
	return out
}

// healthLinks carries the gathered citations with nowhere to land across to the
// page, each note marked with the language its author wrote it in.
func healthLinks(links []snapshot.HealthLink, articleLang pages.ArticleLanguageFor) []snapshot.HealthLink {
	if articleLang == nil {
		return links
	}
	out := make([]snapshot.HealthLink, len(links))
	for i, link := range links {
		out[i] = snapshot.HealthLink{From: noteRef(link.From, articleLang), Target: link.Target}
	}
	return out
}

func healthTitleLinks(links []snapshot.HealthTitleLink, articleLang pages.ArticleLanguageFor) []snapshot.HealthTitleLink {
	if articleLang == nil {
		return links
	}
	out := make([]snapshot.HealthTitleLink, len(links))
	for i, link := range links {
		out[i] = snapshot.HealthTitleLink{
			From:   noteRef(link.From, articleLang),
			Target: link.Target,
			Note:   noteRef(link.Note, articleLang),
		}
	}
	return out
}

func noteRefs(refs []nav.NoteRef, articleLang pages.ArticleLanguageFor) []nav.NoteRef {
	if articleLang == nil {
		return refs
	}
	out := make([]nav.NoteRef, len(refs))
	for i, ref := range refs {
		out[i] = noteRef(ref, articleLang)
	}
	return out
}

func noteRef(ref nav.NoteRef, articleLang pages.ArticleLanguageFor) nav.NoteRef {
	if ref.Language != "" || articleLang == nil {
		return ref
	}
	ref.Language = articleLang(ref.RelPath)
	return ref
}

// healthIslands names each folder for the reader in front of it. The folder at
// the top of the vault has no name of its own, and what stands in for it is a
// word rather than a path, so it is chosen here — where the request says which
// language to choose it in — rather than by the scan that grouped the notes.
func healthIslands(groups []snapshot.HealthIslandGroup, lang wording.Lang, articleLang pages.ArticleLanguageFor) []pages.HealthIslandGroup {
	out := make([]pages.HealthIslandGroup, 0, len(groups))
	for _, g := range groups {
		name := g.Dir
		if name == "" {
			name = wording.VaultRoot.In(lang)
		}
		out = append(out, pages.HealthIslandGroup{Dir: g.Dir, Name: name, Notes: noteRefs(g.Notes, articleLang)})
	}
	return out
}

func healthIslandCount(groups []snapshot.HealthIslandGroup) int {
	total := 0
	for _, g := range groups {
		total += len(g.Notes)
	}
	return total
}

// healthBlocked carries the freshness record's blocked sources across to the
// page as plain values, like every other health finding.
func healthBlocked(blocked []snapshot.BlockedSource) []pages.HealthBlockedSource {
	out := make([]pages.HealthBlockedSource, 0, len(blocked))
	for _, source := range blocked {
		out = append(out, pages.HealthBlockedSource{Path: source.Path, Reason: source.Reason, ParsePanic: source.ParsePanic})
	}
	return out
}

// healthSkipped carries the generation's unindexed paths across to the page.
// They are not a freshness fact like the blocked list: a later reading will
// skip them again, so the page states them as they are rather than as
// something that may recover. A name at fault is explained in the reader's own
// language, since the repair is to change it.
func healthSkipped(skipped []snapshot.Skipped, lang wording.Lang) []pages.HealthSkippedSource {
	out := make([]pages.HealthSkippedSource, 0, len(skipped))
	for _, source := range skipped {
		row := pages.HealthSkippedSource{Path: source.Path, Reason: source.Reason, Size: source.Size}
		if source.Kind == vault.SkipNotUTF8 {
			row.Says = wording.SkippedNotUTF8.In(lang)
		}
		if source.Kind == vault.SkipSameName {
			row.Says = fmt.Sprintf(wording.SkippedSameNameFmt.In(lang), vault.Spelled(source.Spelled), vault.Spelled(source.Kept))
		}
		out = append(out, row)
	}
	return out
}

// lastCompleteBuild formats when the folder was last read whole, which is not
// always when the generation behind this page was built: a generation
// published without the sources it could not re-read carries the time of the
// last one that did read everything. Empty means there has been no whole read
// since startup, and the page says that instead — which it may not say while
// one has happened, because a reader deciding whether to trust the page is
// then being told the folder has never been seen entire.
func lastCompleteBuild(lastComplete time.Time) string {
	if lastComplete.IsZero() {
		return ""
	}
	return lastComplete.Format("2006-01-02 15:04")
}

// healthCollisions maps each shared name onto the page type, which keeps
// Candidates as []nav.NoteRef rather than the generation's []string.
func healthCollisions(collisions []snapshot.HealthCollision, articleLang pages.ArticleLanguageFor) []pages.HealthCollision {
	out := make([]pages.HealthCollision, 0, len(collisions))
	for _, collision := range collisions {
		// Every row of one collision would otherwise read the same word:
		// nav.Label names a file by its base name, and these files collide
		// precisely because they share it. The path is the only thing that
		// separates them, and separating them is the whole point of the list.
		candidates := make([]nav.NoteRef, 0, len(collision.Candidates))
		for _, candidate := range collision.Candidates {
			candidates = append(candidates, noteRef(nav.NoteRef{Name: candidate, RelPath: candidate}, articleLang))
		}
		out = append(out, pages.HealthCollision{Name: collision.Name, Candidates: candidates})
	}
	return out
}

// healthNavigationFaults carries readable navigation notes with their authored language.
func healthNavigationFaults(found []nav.CoreFault, articleLang pages.ArticleLanguageFor) []nav.CoreFault {
	out := make([]nav.CoreFault, len(found))
	for i, fault := range found {
		out[i] = nav.CoreFault{Note: noteRef(fault.Note, articleLang), Reason: fault.Reason}
	}
	return out
}
