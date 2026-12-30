package pages

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/a-h/templ"
	"golang.org/x/net/html"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/lexical"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

var now = time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)

func fullNote(model *nav.Model) NoteView {
	return NoteView{
		Title: "L01", RelPath: lessonPath, Language: "ja", Type: "lesson", Draft: true, Kind: KindTemplate,
		ObsidianHref: ObsidianHref("/vault", lessonPath), VerifiedOn: "2026-07-10", VerifiedAt: "2026-07-10",
		BodyHTML:      `<h2 id="first" data-level="2">First</h2><p><ruby>a<rt>b</rt></ruby></p><div class="y-reading"><button data-tts="a" aria-label="read"></button></div>`,
		TOC:           []render.TOCEntry{{ID: "first", Level: 2, Text: "First"}},
		Prerequisites: []nav.NoteRef{{Name: "L00", RelPath: "Writing/lessons/go/L00.md", Language: "ja"}, {Name: "not written yet"}},
		RenderDiagnostics: []render.Diagnostic{
			{Kind: render.DiagWikilinkBroken, Target: "Ghost", Section: "Part"},
			{Kind: render.DiagRenderFailed, Message: "boom"},
		},
		Diagnostic: "frontmatter is not valid YAML: yaml: line 2: mapping values are not allowed in this context",
		Stale:      true, FrontmatterUnclosed: true,
		Prev: nav.NoteRef{Name: "L00", RelPath: "Writing/lessons/go/L00.md"}, Next: nav.NoteRef{Name: "L02", RelPath: "Writing/lessons/go/L02.md"},
		StepsLabel: "Go path", StepsCourse: true, StepsPath: nav.NoteRef{Name: "Go path", RelPath: coursePath},
		CitedBy: []nav.NoteRef{{Name: "C01", RelPath: "Concepts/go/C01.md"}},
		BasedOn: []snapshot.DeclaredSource{{Name: "Book", RelPath: "Book.md", WholeFile: true, Locations: []render.SourceLocation{{Label: "Methods", Fragment: "methods"}}}},
		Pair:    nav.NoteRef{Name: "Other half", RelPath: "Notes/Other.md"},
		Sidebar: NewNoteSidebar(shellOf(model), lessonPath, "golang"), VaultID: "v1",
		ContentIdentity: "abc123", TranscludedIdentity: "def456", MarkAddress: "/bookmark", FinishedAddress: "/finished", ThoughtDoor: true,
		MarksOn: true, MarkRoutes: "/mark", Copyable: true,
		SchemaNotices: []SchemaNotice{{Says: []wording.SchemaPart{{Text: "type", Code: true}}, Field: "type", Known: []string{"concept"}}},
		Concepts:      []drill.ConceptDoc{{ID: "c1", Title: "Particle", HTML: "<p>concept</p>"}},
	}
}

func fullMarks() MarkList {
	return MarkList{Lede: "lede", Changeable: true, Withheld: true, Groups: []MarkGroup{{Items: []MarkItem{
		{ID: "0a", Kind: MarkThought, When: "2026-11-12", Href: "/notes/a.md#mark-0a", Copyable: true, Quote: "Reads everything.", Words: "It does not.", Title: "A", Place: RowPlace{Text: "Second look"}},
		{ID: "0b", Kind: MarkQuestion, When: "2026-11-10", Href: "/notes/a.md#b", Copyable: true, Title: "A", Opening: "The second pass."},
		{ID: "0c", Kind: MarkResolved, When: "2026-10-20", Title: "gone.md", Lost: "gone"},
		{Kind: MarkThought, Draft: true, When: "2026-10-01", Href: "/notes/t.md", Title: "On A", Sources: []MarkSource{{Text: "A", Href: "/notes/a.md"}, {Text: "unwritten"}}},
	}}}}
}

func fullHealth() HealthView {
	ref := nav.NoteRef{Name: "L01", RelPath: lessonPath}
	other := nav.NoteRef{Name: "C02", RelPath: "Concepts/go/C02.md"}
	return HealthView{
		NavigationFaults:      []nav.CoreFault{{Note: ref, Reason: "navigation build failed"}},
		Unwritten:             []snapshot.HealthLink{{From: ref, Target: "Ghost"}, {From: ref, Target: "Phantom"}},
		TitleOnly:             []snapshot.HealthTitleLink{{From: ref, Target: "Second", Note: other}, {From: ref, Target: "Third", Note: other}},
		Islands:               []HealthIslandGroup{{Dir: "Concepts/go", Name: "Concepts/go", Notes: []nav.NoteRef{other}}},
		IslandCount:           1,
		Collisions:            []HealthCollision{{Name: "Repeat", Candidates: []nav.NoteRef{{Name: "A/Repeat.md", RelPath: "A/Repeat.md"}, {Name: "B/Repeat.md", RelPath: "B/Repeat.md"}}}},
		Blocked:               []HealthBlockedSource{{Path: "Sources/Raw.md", Reason: "permission denied"}},
		Skipped:               []HealthSkippedSource{{Path: "Notes/Linked.md", Reason: "symbolic link"}},
		FrontmatterUnreadable: []HealthNoteFindings{{Note: ref, Severity: judge.SeverityError, Count: 1}},
		SchemaFaults:          []HealthNoteFindings{{Note: ref, Severity: judge.SeverityWarn, Count: 3}},
		UnmappedConcepts:      []nav.NoteRef{other},
		EmptyBranches:         []snapshot.HealthEmptyBranch{{Map: nav.NoteRef{Name: "Reading map", RelPath: "Maps/Reading map.md"}, Heading: "Waiting", Level: 2}},
	}
}

func fullSearch() SearchView {
	choices := []SearchChoice{{Label: "All", Count: 2, Href: "/search?q=kafka", Active: true}, {Label: "Notes", Count: 1, Href: "/search?in=Notes&q=kafka"}}
	return SearchView{
		Query: "kafka", Total: 45, Shown: 2, More: SearchMore{Count: 20, Href: "/search?q=kafka&shown=40"},
		Results: []SearchResult{
			{RelPath: lessonPath, Title: "L01", TitleRuns: []SnippetRun{{Text: "L01"}}, Draft: true, Kind: "Unit", LandingBare: "kafka", Lead: []SnippetRun{{Text: "before "}, {Text: "kafka", Hit: true}}, WhereRuns: []SnippetRun{{Text: "go"}}, AliasRuns: []SnippetRun{{Text: "alias"}}},
			{RelPath: "Notes/Config.md", Title: "Config", Lead: []SnippetRun{{Text: "kafka.conf", Hit: true}}, LeadCode: true},
		},
		UnknownFilterKeys: []string{"tag", "kind"}, FilterKeys: lexical.FilterKeys(),
		StepBacks: []SearchStepBack{{Query: "kaf", Count: 2}},
		Sort:      choices, Kinds: choices, Locations: choices,
	}
}

type page struct {
	name string
	draw templ.Component
}

// everyPage is each page a reader can arrive at, holding everything it can
// hold, and the ones whose empty or refused state is a page of its own.
func everyPage(t *testing.T, settings *layouts.Chrome) []page {
	t.Helper()
	chrome := *settings
	model, withheld := library(t), withheldModel(t)
	lang, shell := chrome.Lang, shellOf(model)
	closure := nav.Close(schema.Rejected("the contract could not be read"))
	column := func(prefix string) NoteView {
		return NoteView{Title: "Cutover", RelPath: prefix + ".md", IDPrefix: prefix, BodyHTML: `<h2 id="` + prefix + `ledger">Ledger</h2>`, TOC: []render.TOCEntry{{Level: 1, Text: "Ledger", ID: prefix + "ledger"}}, CitedBy: []nav.NoteRef{{Name: "C", RelPath: "C.md"}}}
	}
	report := NewReportIndex(model.Reports(), lang, nil)
	report.Sidebar = NewDrawerSidebar(shell, LibraryReports)
	journal := NewJournalIndex(model.Journal(), MonthOf(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)), nav.Closure{}, lang, nil)
	journal.Sidebar = NewDrawerSidebar(shell, LibraryJournal)
	maps := NewMapIndex(nil, schema.NavigationRoles{}, closure, ContractGoverning, lang, nil)
	maps.Sidebar = NewIndexSidebar(nav.Shell{Nav: withheld})
	folder := NewFolderLevel(&FolderInput{Dir: "Writing", Name: "Writing", VaultName: "V", Notes: []nav.NoteRef{{Name: "L", RelPath: "Writing/L.md"}}, Subfolders: []nav.Folder{{Name: "go", RelPath: "Writing/go", Notes: []nav.NoteRef{{Name: "M", RelPath: "Writing/go/M.md"}}}}, Model: model, Now: now, Lang: lang})
	folder.Sidebar = NewLibrarySidebar(shell, LibraryNone, "Writing")
	folders := NewFolderIndexView(model, ContractGoverning, ListQuery{}, now, lang)
	folders.Sidebar = NewLibrarySidebar(shell, LibraryNone, "")
	course := BuildPathView(model.Path(coursePath), &CourseCover{Here: lessonPath, OpeningHTML: "<p>From bytes.</p>", KeptNote: "Writing/lessons/go/L02.md", KeptHref: "/notes/Writing/lessons/go/L02.md?at=6", Listenable: true})
	course.Sidebar = NewLibrarySidebar(shell, LibraryCourses, "")
	health, search := fullHealth(), fullSearch()
	health.Sidebar, search.Sidebar = NewDrawerSidebar(shell, LibraryNone), NewLibrarySidebar(shell, LibraryNone, "")
	marks := MarksView{List: fullMarks(), Order: MarksNewest, MarkRoutes: "/mark", Sidebar: NewLibrarySidebar(shell, LibraryMarks, "")}
	desk := HomeView{
		VaultName: "V", VaultPath: "/v", Marks: fullMarks(), PrivacyFault: Fault{Quoted: "x"}, Degraded: "one", DegradedDetail: "two", ReadmeMissing: true,
		Notices: []FolderNotice{{Title: "T", Summary: "S", Detail: "D"}, {Title: "T", Summary: "S"}},
		Blocks:  NewDeskBlocks(model, schema.NavigationRoles{}, ContractGoverning, lang, nil), Sidebar: NewLibrarySidebar(shell, LibraryDesk, ""),
		Continue: ContinueRow{Show: true, Title: "Alpha", Href: "/notes/a.md?at=40", Kicker: "Course", Section: RowPlace{Text: "Cancel"}, Age: "now", AgeAt: "2026-11-26T09:00:00+08:00"},
	}
	return []page{
		{"desk", Home(desk, chrome)},
		{"empty desk", Home(HomeView{Fault: Fault{Quoted: "x"}, Blocks: NewDeskBlocks(withheld, schema.NavigationRoles{}, ContractGoverning, lang, nil), Sidebar: NewLibrarySidebar(nav.Shell{Nav: withheld}, LibraryDesk, "")}, chrome)},
		{"note", Note(fullNote(model), chrome)},
		{"empty note", Note(NoteView{Sidebar: NewNoteSidebar(shell, "Maps/Reading map.md", "")}, chrome)},
		{"compare", Compare(CompareView{A: column("a-"), B: column("b-"), Sidebar: NewDrawerSidebar(shell, LibraryNone)}, chrome)},
		{"course", Syllabus(course, chrome)},
		{"course with nothing in it", Syllabus(PathView{Title: "P", GuideHref: "/notes/P.md"}, chrome)},
		{"listen", Listen(ListenView{Title: "P", PathHref: "/courses/P.md", Lessons: []ListenLesson{{Title: "L", Href: "/notes/L.md", Paragraphs: []string{"<p>a</p>"}}}}, chrome)},
		{"marks", Marks(marks, chrome)},
		{"health", Health(health, chrome)},
		{"file", File(FileView{Kind: FileInfo, Title: "n.csv", RelPath: "n.csv", Size: 1234567, ContentType: "text/csv", Sidebar: NewFolderSidebar(shell, "n.csv")}, chrome)},
		{"folder", Folder(folder, chrome)},
		{"folders", FolderIndex(folders, chrome)},
		{"indexes withheld", ListIndex(maps, chrome)},
		{"reports", ListIndex(report, chrome)},
		{"journal", JournalIndex(journal, chrome)},
		{"not found", NotFound(NotFoundView{Asked: "/notes/x.md", Sidebar: NewDrawerSidebar(shell, LibraryNone)}, chrome)},
		{"unreadable", NotFound(NotFoundView{Asked: "/notes/x.md", Unreadable: true}, chrome)},
		{"search", Search(search, chrome)},
		{"search unasked", Search(SearchView{FilterKeys: lexical.FilterKeys()}, chrome)},
		{"preferences", Preferences(PreferencesView{Settings: "/preferences", Fields: []PreferenceField{{Name: "theme", Legend: "Look", Group: "Reading", Note: "Why.", Options: []PreferenceOption{{Value: "light", Label: "Light", Checked: true, Stores: true}, {Value: "dark", Label: "Dark", Stores: true}}}}}, chrome)},
		{"scanning", Scanning(ScanningView{VaultName: "V", VaultPath: "/v", Done: 2, Total: 5}, chrome)},
		{"courses closed", CoursesClosed(Fault{Quoted: "x"}, chrome)},
		{"request refused", RequestRefused(RequestRefusedView{Title: "No", Lede: "Not that way.", Sidebar: NewDrawerSidebar(shell, LibraryNone)}, chrome)},
		{"vault unreadable", VaultUnreadable(VaultUnreadableView{VaultName: "V", VaultPath: "/v", Reason: "x"}, chrome)},
	}
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func words(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var out strings.Builder
	for child := range n.ChildNodes() {
		out.WriteString(words(child))
	}
	return strings.TrimSpace(out.String())
}

// What has to be true of every page, whatever it shows: a reader can skip to
// its text, a control that names another element names one that is there, a
// control says what it is, a script is one the browser will run, and nothing on
// it reaches another machine.
func TestEveryPageStandsOnItsOwn(t *testing.T) {
	t.Parallel()
	const nonce = "response-nonce"
	for _, lang := range []wording.Lang{wording.ZhHant, wording.En} {
		for _, page := range everyPage(t, &layouts.Chrome{Title: "T", Vault: "V", Nonce: nonce, Lang: lang, Rail: "open"}) {
			t.Run(string(lang)+"/"+page.name, func(t *testing.T) {
				t.Parallel()
				document, err := html.Parse(strings.NewReader(draw(t, page.draw)))
				if err != nil {
					t.Fatal(err)
				}
				ids := map[string]int{}
				h1 := 0
				for n := range document.Descendants() {
					if id := attr(n, "id"); id != "" {
						ids[id]++
					}
					if n.Data == "h1" {
						h1++
					}
				}
				for id, count := range ids {
					if count != 1 {
						t.Errorf("the id %q is given to %d elements", id, count)
					}
				}
				if h1 != 1 {
					t.Errorf("the page has %d first-level headings, want 1", h1)
				}
				for n := range document.Descendants() {
					if n.Type != html.ElementNode {
						continue
					}
					checkElement(t, n, ids, nonce)
					if n.Data == "main" && (attr(n, "id") != "_y-main" || attr(n, "tabindex") != "-1") {
						t.Errorf("main is %v, so the skip link does not reach it", n.Attr)
					}
				}
				if ids["_y-main"] != 1 {
					t.Error("there is nothing for the skip link to reach")
				}
				if lang == wording.En {
					checkEnglish(t, document)
				}
			})
		}
	}
}

func checkElement(t *testing.T, n *html.Node, ids map[string]int, nonce string) {
	t.Helper()
	for _, a := range n.Attr {
		switch a.Key {
		case "aria-controls", "aria-labelledby", "aria-describedby", "commandfor", "popovertarget", "for":
			for id := range strings.FieldsSeq(a.Val) {
				// The sidebar's button stands on the pages that draw no column too.
				if ids[id] != 1 && id != "_y-nav-rail" {
					t.Errorf("<%s %s=%q> names nothing on the page", n.Data, a.Key, id)
				}
			}
		case "href", "src", "action", "formaction", "srcset", "poster":
			u, err := url.Parse(a.Val)
			if err != nil || a.Val == "" || u.Scheme != "obsidian" && (u.Host != "" || u.Scheme != "") {
				t.Errorf("<%s %s=%q> is not an address of this server", n.Data, a.Key, a.Val)
			}
			if id, inPage := strings.CutPrefix(a.Val, "#"); inPage && ids[id] != 1 {
				t.Errorf("<%s %s=%q> leads nowhere on the page", n.Data, a.Key, a.Val)
			}
		}
		if strings.HasPrefix(a.Key, "on") {
			t.Errorf("<%s> does something in its %s attribute, which the page's policy refuses", n.Data, a.Key)
		}
	}
	switch n.Data {
	case "script":
		if attr(n, "nonce") != nonce {
			t.Errorf("a script without the response's nonce: %.80q", words(n))
		}
	case "button", "a", "dialog":
		hidden := slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "hidden" })
		if !hidden && attr(n, "aria-label")+attr(n, "aria-labelledby")+attr(n, "title")+words(n) == "" {
			t.Errorf("<%s> has no name: %v", n.Data, n.Attr)
		}
	}
}

// checkEnglish finds the interface speaking Chinese on an English page: the
// text and the names a listener hears, outside what declares its own language.
func checkEnglish(t *testing.T, n *html.Node) {
	t.Helper()
	if n.Data == "script" || strings.HasPrefix(attr(n, "lang"), "zh") {
		return
	}
	said := []string{attr(n, "aria-label"), attr(n, "title"), attr(n, "placeholder"), attr(n, "aria-description")}
	if n.Type == html.TextNode {
		said = append(said, n.Data)
	}
	for _, text := range said {
		if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Errorf("an English page says %q", text)
		}
	}
	for child := range n.ChildNodes() {
		checkEnglish(t, child)
	}
}

// A heading an author writes becomes an id of the same page. The interface's
// own ids are ones no heading can be given.
func TestNoAuthoredHeadingCanTakeAnIDOfTheInterface(t *testing.T) {
	t.Parallel()
	view := fullNote(library(t))
	view.BodyHTML, view.TOC = "<p>body</p>", nil
	document, err := html.Parse(strings.NewReader(draw(t, Note(view, layouts.Chrome{}))))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for n := range document.Descendants() {
		if id := attr(n, "id"); id != "" {
			found++
			if graph.SectionID(id) == id {
				t.Errorf("the interface uses the id %q, which a heading can also be given", id)
			}
		}
	}
	if found == 0 {
		t.Error("the page has no ids to look at")
	}
}

// What the vault or the parser wrote is text on a page, never markup of it.
func TestWhatTheVaultSaysIsWrittenAsText(t *testing.T) {
	t.Parallel()
	const hostile = `"><script>alert(1)</script>`
	ref := nav.NoteRef{Name: hostile, RelPath: hostile, Language: hostile}
	runs := []SnippetRun{{Text: hostile, Hit: true}, {Text: hostile}}
	note := NoteView{
		Title: hostile, RelPath: hostile, Language: hostile, Type: hostile, FilePath: hostile, Diagnostic: hostile, ParsePanic: true, ParseReason: hostile,
		VerifiedOn: hostile, VerifiedAt: hostile, Prerequisites: []nav.NoteRef{ref, {Name: hostile}}, TitleThoughts: []ThoughtLine{{Href: "/x", Opening: hostile, Language: hostile}},
		TitleAnchor: hostile, RenderDiagnostics: []render.Diagnostic{{Kind: hostile, Target: hostile, Section: hostile, Message: hostile}},
		Prev: ref, Next: ref, StepsLabel: hostile, StepsCourse: true, StepsPath: ref, StepsAsides: []nav.NoteRef{ref}, CitedBy: []nav.NoteRef{ref},
		BasedOn:    []snapshot.DeclaredSource{{Name: hostile}, {Name: hostile, RelPath: hostile, WholeFile: true, Locations: []render.SourceLocation{{Label: hostile, Fragment: hostile, Reason: hostile}}}},
		DeclaredBy: []DeclaringNoteView{{Note: ref}}, Pair: ref, TOC: []render.TOCEntry{{Level: 2, Text: hostile, ID: hostile}},
		ContentIdentity: hostile, MarkAddress: "/bookmark", VaultID: hostile, ThoughtDoor: true, MarksOn: true, MarkRoutes: "/mark",
		SchemaNotices: []SchemaNotice{{Says: []wording.SchemaPart{{Text: hostile}, {Text: hostile, Code: true}}, Field: hostile, Known: []string{hostile}}},
		Concepts:      []drill.ConceptDoc{{ID: hostile, Title: hostile}},
	}
	other := note
	other.IDPrefix = "b-"
	marks := MarkList{Lede: hostile, Changeable: true, Groups: []MarkGroup{{Note: hostile, Href: hostile, Language: hostile, Items: []MarkItem{
		{ID: hostile, Kind: MarkThought, When: hostile, Href: hostile, Quote: hostile, Title: hostile, Place: RowPlace{Text: hostile, Language: hostile}, Opening: hostile, Words: hostile, Sources: []MarkSource{{Text: hostile, Href: hostile, Language: hostile}}, Language: hostile},
		{ID: hostile, Kind: MarkHighlight, Title: hostile, Lost: hostile},
	}}}}
	shelf := Shelf{Title: hostile, Href: hostile, Rows: []Row{{Text: hostile, Href: hostile, When: hostile, Opening: hostile, Where: hostile, Mark: hostile, Language: hostile}, {Text: hostile, Mark: hostile, Fault: true}}}
	fault := Fault{Said: hostile, Quoted: hostile}
	entry := PathEntryView{Name: hostile, RelPath: hostile, Href: hostile, Language: hostile, Gloss: hostile, GlossLanguage: hostile}
	health := HealthView{
		NavigationFaults: []nav.CoreFault{{Note: ref, Reason: hostile}}, Unwritten: []snapshot.HealthLink{{From: ref, Target: hostile}}, TitleOnly: []snapshot.HealthTitleLink{{From: ref, Target: hostile, Note: ref}},
		Collisions: []HealthCollision{{Name: hostile, Candidates: []nav.NoteRef{ref}}}, Blocked: []HealthBlockedSource{{Path: hostile, Reason: hostile, ParsePanic: true}}, Skipped: []HealthSkippedSource{{Path: hostile, Reason: hostile}},
		EmptyBranches: []snapshot.HealthEmptyBranch{{Map: ref, Heading: hostile}}, Notices: []FolderNotice{{Title: hostile, Summary: hostile, Detail: hostile}}, InstanceScopeUnknown: fault, SchemaScopeUnknown: fault,
	}
	slot := &drill.Sidecar{Patterns: []drill.Pattern{{ID: hostile, Template: "{A}" + hostile, GlossZH: hostile, Slots: map[string]drill.Position{"A": {LabelZH: hostile, Color: hostile, Fills: []drill.Fill{{JP: hostile, Reading: hostile, ZH: hostile}}}}}}}
	chrome := layouts.Chrome{Title: hostile, Vault: hostile, Nonce: "n", SearchQuery: hostile, ReturnTo: hostile, Path: hostile}
	for name, c := range map[string]templ.Component{
		"note":        Note(note, chrome),
		"compare":     Compare(CompareView{A: note, B: other}, chrome),
		"desk":        Home(HomeView{VaultName: hostile, VaultPath: hostile, Marks: marks, Fault: fault, PrivacyFault: fault, Degraded: hostile, DegradedDetail: hostile, Notices: health.Notices, Blocks: []DeskBlock{{Mode: courseMode, Shelf: shelf}}, Recent: shelf, Continue: ContinueRow{Show: true, Title: hostile, Href: hostile, Kicker: hostile, Section: RowPlace{Text: hostile}, Age: hostile, AgeAt: hostile}}, chrome),
		"marks":       Marks(MarksView{List: marks, MarkRoutes: "/mark"}, chrome),
		"health":      Health(health, chrome),
		"search":      Search(SearchView{Query: hostile, Total: 1, Results: []SearchResult{{RelPath: hostile, Title: hostile, Language: hostile, TitleRuns: runs, Lead: runs, WhereRuns: runs, AliasRuns: runs, TagRuns: runs, Kind: hostile}}, UnknownFilterKeys: []string{hostile}, StepBacks: []SearchStepBack{{Query: hostile}}, Near: SearchNear{Word: hostile, Href: hostile}, Fault: fault, Unavailable: hostile}, chrome),
		"panel":       SearchPanel(SearchPanelView{Query: hostile, Total: 1, Notes: []SearchPanelNote{{TitleRuns: runs, Folder: hostile, Href: hostile}}, Folders: []SearchPanelFolder{{NameRuns: runs, Parent: hostile, Href: hostile}}}, wording.En),
		"course":      Syllabus(PathView{Title: hostile, RelPath: hostile, GuideHref: hostile, Entries: 1, Branches: []PathBranchView{{Heading: hostile, Anchor: hostile, Items: []PathItemView{{Entry: &entry}}}}, Action: CourseAction{Href: hostile, Lesson: hostile}}, chrome),
		"file":        File(FileView{Kind: FileInfo, Title: hostile, RelPath: hostile, ContentType: hostile}, chrome),
		"folder":      Folder(FolderView{Title: hostile, Crumbs: []nav.NoteRef{ref}, List: List{Label: hostile, Filter: &ListFilter{Hint: hostile, Value: hostile, Action: hostile}, Groups: []ListGroup{{Heading: hostile, Rows: []ListRow{{Title: hostile, Href: hostile, Fact: hostile, Before: hostile, Match: hostile, After: hostile}}}}}}, chrome),
		"index":       ListIndex(ListIndexView{Shelf: shelf, Fault: fault}, chrome),
		"not found":   NotFound(NotFoundView{Asked: hostile, Unreadable: true, ParsePanic: true, Reason: hostile}, chrome),
		"unreadable":  VaultUnreadable(VaultUnreadableView{VaultName: hostile, VaultPath: hostile, Reason: hostile}, chrome),
		"scanning":    Scanning(ScanningView{VaultName: hostile, VaultPath: hostile, Folder: hostile}, chrome),
		"refused":     RequestRefused(RequestRefusedView{Title: hostile, Lede: hostile}, chrome),
		"closed":      CoursesClosed(fault, chrome),
		"thought":     Thought(ThoughtView{SourceTitle: hostile, SourceHref: hostile, Markdown: hostile, EditorHref: hostile}, chrome),
		"preview":     PreviewFragment(PreviewView{RelPath: hostile, Language: hostile, Title: hostile, Section: hostile, Notice: hostile}),
		"listen":      Listen(ListenView{Title: hostile, PathHref: hostile, Lessons: []ListenLesson{{Title: hostile, Href: hostile}}}, chrome),
		"slot":        SlotMachine(slot, hostile, wording.En),
		"preferences": Preferences(PreferencesView{ReturnTo: hostile, Settings: hostile, Reading: hostile}, chrome),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := draw(t, c)
			if strings.Contains(page, "<script>alert") {
				t.Errorf("a value left its place: %s", between(t, page, "<script>alert", "</script>"))
			}
			if !strings.Contains(page, "alert(1)") {
				t.Error("the page shows none of the values, so this looked at nothing")
			}
		})
	}
}
