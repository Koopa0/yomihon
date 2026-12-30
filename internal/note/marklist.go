package note

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// mend puts back what git took out of this computer's file of marks, as a page
// that reads the marks is drawn, and tells the reader nothing of it.
func (h *Handler) mend() {
	if h.sources.Kept != nil {
		h.sources.Kept.Mend()
	}
}

// marks draws the page of the reader's marks.
func (h *Handler) marks(w http.ResponseWriter, r *http.Request) {
	h.mend()
	lang := origin.Language(r)
	snap := h.sources.Snapshot().Capture()
	authority := h.sources.Authority()
	kind, order := pages.ParseMarkKind(r.URL.Query().Get("kind")), pages.ParseMarkOrder(r.URL.Query().Get("order"))
	shell := h.projectShell(authority, snap)
	view := pages.MarksView{
		Kind: kind, Order: order, MarkRoutes: mark.MarkPath,
		List: h.markList(snap, authority, kind, order, lang),
		// Which notes are the reader's own drafts is read from the rules file, so
		// the page says when it could not be, as the desk does.
		Fault:   pages.FaultOf(lang, authority.Claim(), shell.Nav.NavigationClosure().Claim(), shell.Nav.ArtifactClosure().Claim()),
		Sidebar: pages.NewLibrarySidebar(shell, pages.LibraryMarks, ""),
	}
	view.Sidebar.FaultsStated = true
	if err := pages.Marks(view, layouts.ChromeFromRequest(r, wording.MarksTitle.In(lang))).Render(r.Context(), w); err != nil {
		h.sources.Log.Log(r.Context(), origin.WriteFailureLevel(r, err), "write the marks page", "error", err)
	}
}

// listedMark is one row of the reader's marks before it is drawn: a mark they
// made in a note, or a note of the contract's answer type that is still a
// draft. at is the day it is dated by and source the note it came from, which
// are what the list is ordered by.
type listedMark struct {
	mark   *machinemarks.Mark
	note   *snapshot.Reading
	at     time.Time
	source string
}

func (l *listedMark) kind() pages.MarkKind {
	if l.note != nil {
		return pages.MarkThought
	}
	return KindOf(l.mark)
}

// KindOf is what a mark is on the list and in an export: its kind, with a
// question that is resolved held apart from one that is not.
func KindOf(m *machinemarks.Mark) pages.MarkKind {
	switch m.Kind {
	case machinemarks.Question:
		if m.Resolved.IsZero() {
			return pages.MarkQuestion
		}
		return pages.MarkResolved
	case machinemarks.Thought:
		return pages.MarkThought
	case machinemarks.Highlight:
		return pages.MarkHighlight
	default:
		panic("note: unknown mark Kind: " + string(m.Kind))
	}
}

// MarkCount is how many rows the marks page lists in this generation, which the
// sidebar's row for it states. Marks that cannot be read count for nothing here;
// the marks page is where that is said.
func MarkCount(snap *snapshot.Generation, marks func() ([]machinemarks.Mark, error)) int {
	drafts := len(snap.MarkItems(nil))
	if marks == nil {
		return drafts
	}
	kept, err := marks()
	if err != nil {
		return drafts
	}
	return drafts + len(kept)
}

// listedMarks is everything the list is made of, newest first; ties fall to the
// path, the section and the id, and a draft that declares no day stays after
// everything that has one. A mark is listed even when its note or its place is
// gone, because it is the reader's own record.
func (h *Handler) listedMarks(snap *snapshot.Generation) ([]listedMark, error) {
	var listed []listedMark
	for _, item := range snap.MarkItems(nil) {
		listed = append(listed, listedMark{note: item.Note, at: item.At, source: markSourceKey(snap, item.Note.RelPath)})
	}
	if h.sources.Marks == nil {
		return listed, nil
	}
	kept, err := h.sources.Marks()
	for i := range kept {
		listed = append(listed, listedMark{mark: &kept[i], at: kept[i].At, source: kept[i].Path})
	}
	slices.SortStableFunc(listed, func(a, b listedMark) int {
		aPath, aAnchor, aID := a.identity()
		bPath, bAnchor, bID := b.identity()
		return cmp.Or(b.at.Compare(a.at), vault.ComparePaths(aPath, bPath), strings.Compare(aAnchor, bAnchor), strings.Compare(aID, bID))
	})
	return listed, err
}

func (l *listedMark) identity() (rel, anchor, id string) {
	if l.note != nil {
		return l.note.RelPath, "", ""
	}
	return l.mark.Path, l.mark.Anchor, l.mark.ID
}

// markSourceKey is the note a thought came from, which is what groups it with
// the marks made in that note: the first source it declares, or itself when it
// declares none.
func markSourceKey(snap *snapshot.Generation, rel string) string {
	if sources := snap.BasedOn(rel); len(sources) > 0 {
		return cmp.Or(sources[0].RelPath, sources[0].Name)
	}
	return rel
}

// orderMarks puts listed, which arrives newest first, in the order asked for. The
// sorts are stable, so inside a note the newest still comes first, and a draft
// with no day stays last whichever way the dates run.
func orderMarks(listed []listedMark, order pages.MarkOrder) {
	switch order {
	case pages.MarksOldest:
		slices.SortStableFunc(listed, func(a, b listedMark) int {
			if a.at.IsZero() != b.at.IsZero() {
				if a.at.IsZero() {
					return 1
				}
				return -1
			}
			return a.at.Compare(b.at)
		})
	case pages.MarksByNote:
		slices.SortStableFunc(listed, func(a, b listedMark) int { return vault.ComparePaths(a.source, b.source) })
	case pages.MarksNewest:
	}
}

// markList is the page's list: every mark of kind, or of any kind when it is
// empty, in the order asked for.
//
// A vault whose rules declare a type for the reader's thoughts says so in the
// lede. A folder with no rules reads the built-in type, so there the lede names
// them only once such a note is there.
func (h *Handler) markList(snap *snapshot.Generation, authority schema.Authority, kind pages.MarkKind, order pages.MarkOrder, lang wording.Lang) pages.MarkList {
	list := pages.MarkList{Lede: wording.MarksLede.In(lang), Empty: wording.MarksNone.In(lang), Changeable: h.marksChangeable()}
	listed, err := h.listedMarks(snap)
	if err != nil {
		list.Fault = wording.QuestionUnavailable.In(lang)
	}
	drafts := slices.ContainsFunc(listed, func(l listedMark) bool { return l.note != nil })
	if snap.NavigationRoles().AnswerType() != "" && (authority.Governed() || drafts) {
		list.Lede = wording.MarksAndDraftsLede.In(lang)
	}
	if kind != "" {
		if len(listed) > 0 {
			list.Empty = wording.MarksNoneOfKind.In(lang)
		}
		listed = slices.DeleteFunc(listed, func(l listedMark) bool { return l.kind() != kind })
	}
	orderMarks(listed, order)
	drawer := h.markDrawer(snap, authority, lang)
	for i := range listed {
		item := drawer.item(&listed[i])
		list.Withheld = list.Withheld || !item.Copyable
		if order != pages.MarksByNote {
			if i == 0 {
				list.Groups = []pages.MarkGroup{{}}
			}
			list.Groups[0].Items = append(list.Groups[0].Items, item)
			continue
		}
		if i == 0 || listed[i].source != listed[i-1].source {
			list.Groups = append(list.Groups, drawer.group(listed[i].source))
		}
		if listed[i].mark != nil {
			nameUnderItsNote(&item, lang)
		}
		group := &list.Groups[len(list.Groups)-1]
		group.Items = append(group.Items, item)
	}
	return list
}

// nameUnderItsNote names a mark's row below the heading that has said which note
// it is in. A mark on the whole note has nothing else to be named by, so it says
// that.
func nameUnderItsNote(item *pages.MarkItem, lang wording.Lang) {
	item.Title = ""
	if item.Quote == "" && item.Place.Text == "" {
		item.Place = pages.RowPlace{Text: wording.WholeSource.In(lang), Language: lang.Tag()}
	}
}

// newestMarks is the desk's corner of the same list. Only the rows drawn are read
// for their place, so the desk costs a few notes however many marks there are.
func (h *Handler) newestMarks(snap *snapshot.Generation, authority schema.Authority, lang wording.Lang) pages.MarkList {
	var list pages.MarkList
	listed, err := h.listedMarks(snap)
	if err != nil {
		list.Fault = wording.QuestionUnavailable.In(lang)
	}
	if len(listed) == 0 {
		return list
	}
	drawer := h.markDrawer(snap, authority, lang)
	list.Groups = []pages.MarkGroup{{}}
	for i := range min(len(listed), pages.DeskMarks) {
		list.Groups[0].Items = append(list.Groups[0].Items, drawer.item(&listed[i]))
	}
	return list
}

// marksChangeable is whether a mark can be changed now: this process keeps marks
// and the reader's folder can be written to.
func (h *Handler) marksChangeable() bool {
	return h.sources.Kept != nil && h.sources.Kept.Writable() == mark.WritableOK
}

// markDrawer draws the rows of one request from one generation.
type markDrawer struct {
	snap     *snapshot.Generation
	places   *placeResolver
	copyable func(rel string) bool
	lang     wording.Lang
}

func (h *Handler) markDrawer(snap *snapshot.Generation, authority schema.Authority, lang wording.Lang) *markDrawer {
	return &markDrawer{
		snap: snap, places: newPlaceResolver(snap, lang), lang: lang,
		copyable: func(rel string) bool { return egress.Offered(snap.PrivacyPolicy(), authority.Governed(), rel) },
	}
}

func (d *markDrawer) group(source string) pages.MarkGroup {
	resolved := d.places.note(source)
	if !resolved.readable {
		return pages.MarkGroup{Note: source}
	}
	return pages.MarkGroup{
		Note: cmp.Or(resolved.reading.Title, source), Href: pages.ResumeHref(source, "", 0), Language: resolved.reading.Language,
	}
}

func (d *markDrawer) item(l *listedMark) pages.MarkItem {
	if l.note != nil {
		return d.draft(l.note)
	}
	return d.mark(l.mark)
}

// draft is a thought of the reader's own that is a note: what it is, the day it
// was written, its first sentence as it stands, and the notes it says it came
// from.
func (d *markDrawer) draft(reading *snapshot.Reading) pages.MarkItem {
	item := pages.MarkItem{
		Kind: pages.MarkThought, Draft: true,
		Title: cmp.Or(reading.Title, reading.RelPath), Href: pages.ResumeHref(reading.RelPath, "", 0), Language: reading.Language,
		Opening: render.OpeningSentence(reading.Body), Sources: markSources(d.snap, reading.RelPath, d.lang),
		Copyable: d.copyable(reading.RelPath),
	}
	if !reading.Created.IsZero() {
		item.When = reading.Created.Format(time.DateOnly)
	}
	return item
}

// mark is a mark made in a note, placed in the note as it is now. What is lost
// of its place is said and nothing is moved or removed: the reader's words are
// theirs whatever became of the note.
func (d *markDrawer) mark(m *machinemarks.Mark) pages.MarkItem {
	item := pages.MarkItem{
		ID: m.ID, Kind: KindOf(m), When: m.At.Format(time.DateOnly),
		Quote: m.Quote, Words: m.Body, Title: m.Path, Copyable: d.copyable(m.Path),
	}
	resolved := d.places.note(m.Path)
	if !resolved.readable {
		item.Lost = wording.NoteNotFound.In(d.lang)
		return item
	}
	item.Title, item.Language = cmp.Or(resolved.reading.Title, m.Path), resolved.reading.Language
	there := d.places.hasPlace(m.Path, m.Anchor)
	if there {
		item.Place = d.places.label(m.Path, m.Anchor)
	}
	if m.Quote != "" {
		if mark.Locate(d.places.text(m.Path), nil, m).Status == mark.Found {
			item.Href = pages.ResumeHref(m.Path, pages.MarkPassageID(m.ID), 0)
			return item
		}
		// The page draws a mark whose passage has changed as a note of its own.
		item.Lost, item.Href = wording.MarksChanged.In(d.lang), pages.ResumeHref(m.Path, pages.MarkNoteID(m.ID), 0)
		return item
	}
	if !there {
		// The anchor is all that tells two lost marks in one note apart.
		item.Lost, item.Href = wording.MarkPlaceNotFound.In(d.lang), pages.ResumeHref(m.Path, "", 0)
		item.Place = pages.RowPlace{Text: "#" + m.Anchor, Language: resolved.reading.Language}
		return item
	}
	item.Href, item.Opening = pages.ResumeHref(m.Path, m.Anchor, 0), d.places.opening(m.Path, m.Anchor)
	return item
}

// markSources are the notes a thought declares it came from, each as the place
// in it the author named when they named one, and the note alone when not.
func markSources(snap *snapshot.Generation, rel string, lang wording.Lang) []pages.MarkSource {
	groups, _ := snap.DeclaredSources(rel, lang)
	var sources []pages.MarkSource
	for i := range groups {
		group := &groups[i]
		language := ""
		if source, ok := snap.Note(group.RelPath); ok {
			language = source.Language
		}
		if group.RelPath == "" {
			sources = append(sources, pages.MarkSource{Text: group.Name})
			continue
		}
		if group.WholeFile || len(group.Locations) == 0 {
			sources = append(sources, pages.MarkSource{Text: group.Name, Href: pages.ResumeHref(group.RelPath, "", 0), Language: language})
		}
		for _, location := range group.Locations {
			sources = append(sources, pages.MarkSource{
				Text:     group.Name + " › " + location.Label,
				Href:     pages.ResumeHref(group.RelPath, location.Fragment, 0),
				Language: language,
			})
		}
	}
	return sources
}

// markRoutes is where a page keeps and changes a mark, and empty where it cannot:
// this process keeps none, or the reader folder cannot be written to. A page
// then offers no control that would answer nothing.
func (h *Handler) markRoutes() string {
	if !h.marksChangeable() {
		return ""
	}
	return mark.MarkPath
}
