package pages

import (
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func day(value string) time.Time {
	at, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return at
}

// outline is a list as its headings and titles, one group to a line.
func outline(groups []ListGroup) string {
	var out strings.Builder
	for i := range groups {
		fmt.Fprintf(&out, "%s:", groups[i].Heading)
		rows := groups[i].Rows
		for j := range rows {
			row := &rows[j]
			out.WriteString(" " + row.Title)
			if row.Fact != "" {
				out.WriteString("(" + row.Fact + ")")
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}

func TestNotesAreListedInTheOrderAsked(t *testing.T) {
	t.Parallel()
	notes := []ListNote{
		{Title: "筆", RelPath: "10-a.md", Modified: day("2026-11-10")}, {Title: "一", RelPath: "2-b.md", Modified: day("2026-11-17")},
		{Title: "N10", RelPath: "x.md", Modified: day("2025-03-01")}, {Title: "N9", RelPath: "009-c.md"}, {Title: "二", RelPath: "y.md", Modified: day("2026-11-17")},
	}
	for sort, want := range map[ListSort]string{
		SortByName:   ": N9 N10(2025-03-01) 一(11-17) 二(11-17) 筆(11-10)\n",
		SortByOrder:  ": 一(11-17) N9 筆(11-10) N10(2025-03-01) 二(11-17)\n",
		SortByRecent: ": 一(11-17) 二(11-17) 筆(11-10) N10(2025-03-01) N9\n",
	} {
		if diff := cmp.Diff(want, outline(NoteRows(notes, sort, now, wording.En))); diff != "" {
			t.Errorf("by %s (-want +got):\n%s", sort, diff)
		}
	}
	for want, paths := range map[bool][]string{true: {"1-a.md", "2 b.md", "c.md"}, false: {"1-a.md", "2b.md", "c.md"}} {
		var numbered []ListNote
		for _, p := range paths {
			numbered = append(numbered, ListNote{RelPath: p})
		}
		if got := hasAuthorOrder(numbered); got != want || hasAuthorOrder(numbered[:2]) {
			t.Errorf("hasAuthorOrder(%v) = %v, want %v, and never for two notes", paths, got, want)
		}
	}
}

// Titles that share a prefix are gathered under it once there are three, and
// a long list by date is broken by month.
func TestALongListIsBrokenWhereItsNotesAre(t *testing.T) {
	t.Parallel()
	var titled []ListNote
	for _, title := range []string{"Go: slices", "Go: maps", "Go: gc", "Rust: a", "Rust: b", "Alone:", "：x"} {
		titled = append(titled, ListNote{Title: title, RelPath: title})
	}
	if diff := cmp.Diff(": ：x Alone: Rust: a Rust: b\nGo: gc maps slices\n", outline(NoteRows(titled, SortByName, now, wording.En))); diff != "" {
		t.Errorf("prefixes (-want +got):\n%s", diff)
	}

	var dated []ListNote
	for i := range manyRows + 1 {
		dated = append(dated, ListNote{Title: fmt.Sprintf("N%02d", i), RelPath: "n", Modified: day("2026-11-18")})
	}
	dated[0].Modified, dated[1].Modified, dated[2].Modified = day("2026-10-01"), day("2025-10-01"), time.Time{}
	var headings []string
	for _, group := range NoteRows(dated, SortByRecent, now, wording.En) {
		headings = append(headings, fmt.Sprintf("%s %d", group.Heading, len(group.Rows)))
	}
	if diff := cmp.Diff([]string{"November 18", "October 1", "2025-10 1", " 1"}, headings); diff != "" {
		t.Errorf("months (-want +got):\n%s", diff)
	}
	if got := strings.Count(outline(NoteRows(dated[3:], SortByName, now, wording.En)), "("); got != 0 {
		t.Errorf("%d rows of one day show the date all of them share", got)
	}
}

func TestAnAgeIsSaidAsAReaderWouldSayIt(t *testing.T) {
	t.Parallel()
	for ago, want := range map[time.Duration]string{
		0:                    "1 min ago",
		59 * time.Minute:     "59 min ago",
		11 * time.Hour:       "11 h ago",
		13 * time.Hour:       "Yesterday",
		48 * time.Hour:       "11-16",
		-time.Hour:           "11-18",
		365 * 24 * time.Hour: "2025-11-18",
	} {
		if got := Ago(now.Add(-ago).In(time.FixedZone("elsewhere", 9*3600)), now, wording.En); got != want {
			t.Errorf("Ago(%v) = %q, want %q", ago, got, want)
		}
	}
	for n, want := range map[int]string{999: "999", 1000: "1,000", 1234567: "1,234,567"} {
		if got := Thousands(n); got != want {
			t.Errorf("Thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTheAddressOfAListIsReadBack(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("字", maxFilterRunes)
	for address, want := range map[string]ListQuery{
		"":                                {},
		"sort=recent&filter=+a+&expand=1": {Sort: SortByRecent, Filter: "a", Expand: true},
		"sort=size&expand=yes":            {},
		"filter=" + long + "more":         {Filter: long},
	} {
		values, err := url.ParseQuery(address)
		if err != nil {
			t.Fatal(err)
		}
		got := ParseListQuery(values)
		if got != want {
			t.Errorf("ParseListQuery(%q) = %+v, want %+v", address, got, want)
		}
	}
	q := ListQuery{}.Resolved(SortByOrder)
	if got := q.Address(SortByOrder, "", false); got != "" {
		t.Errorf("a list as it opens has the query %q", got)
	}
	if got := q.Address(SortByName, "a&b", true); got != "?expand=1&filter=a%26b&sort=name" {
		t.Errorf("Address = %q", got)
	}
}

func drawFolder(t *testing.T, model *nav.Model, dir string, q ListQuery) string {
	t.Helper()
	in := FolderInput{Dir: dir, Name: dir, VaultName: "V", Model: model, Query: q, Now: now, Lang: wording.En, ArticleLang: func(string) string { return "ja" }}
	if dir == "" {
		return draw(t, FolderIndex(NewFolderIndexView(model, ContractGoverning, q, now, wording.En), layouts.Chrome{Lang: wording.En}))
	}
	folders := model.ShelfFolders()
	for i := range folders {
		if folders[i].RelPath == dir {
			in.Notes, in.Subfolders = folders[i].Notes, folders[i].Subfolders
			return draw(t, Folder(NewFolderLevel(&in), layouts.Chrome{Lang: wording.En}))
		}
	}
	t.Fatalf("the folder holds no %s", dir)
	return ""
}

func TestAFolderListsWhatLiesInIt(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"Writing/one.md": lesson("One", "draft: true\n"), "Writing/data.csv": "x", "Writing/sub/two.md": "x", "Writing/sub/deep/three one.md": "x", "Writing/sub/deep/er/four one.md": "x", "Writing/pictures/p.png": "x",
		"Maps/x.md": "x", "README.md": "x", "Alpha.md": "x", "System/s.md": "x",
	}
	model := modelOf(t, files)

	level := drawFolder(t, model, "Writing", ListQuery{})
	inOrder(t, level, `<a href="/">V</a>`, `<h1 class="y-title">Writing</h1>`, "4 notes", `href="/folders/Writing?expand=1"`, `href="/folders/Writing/sub"`, "3 notes",
		`href="/notes/Writing/one.md"`, `lang="ja"`, `<span class="y-lrow__tag">Draft</span>`, wording.OtherFiles.In(wording.En), `href="/notes/Writing/data.csv"`)
	lacks(t, level, "/folders/Writing/pictures", "data-list-filter", "data-index-empty")

	expanded := drawFolder(t, model, "Writing", ListQuery{Expand: true})
	inOrder(t, expanded, `href="/folders/Writing"`, "/notes/Writing/one.md", `y-lgroup__link" href="/folders/Writing/sub"`, "/notes/Writing/sub/two.md", `y-lrow--folder" href="/folders/Writing/sub/deep"`)
	lacks(t, expanded, "four", "data-list-filter")

	found := drawFolder(t, model, "Writing", ListQuery{Filter: "ONE"})
	inOrder(t, found, `<span class="y-lrow__hit">One</span>`, `href="/folders/Writing/sub/deep"`, `three <span class="y-lrow__hit">one</span>`, `href="/folders/Writing/sub/deep/er"`, "deep › er", "four ")
	lacks(t, found, "data.csv", "two.md")
	none := drawFolder(t, model, "Writing", ListQuery{Filter: "<zzz>", Sort: SortByRecent})
	contains(t, none, "&lt;zzz&gt;", `href="/folders/Writing?sort=recent"`)

	top := drawFolder(t, model, "", ListQuery{})
	inOrder(t, top, `href="/folders?sort=recent"`, `href="/folders/Maps"`, `href="/folders/Writing"`, `href="/folders/Writing/sub"`, "/notes/README.md", "/notes/Alpha.md")
	lacks(t, top, "/folders/System", "/folders/Writing/pictures")
	contains(t, drawFolder(t, modelOf(t, nil), "", ListQuery{}), "data-index-empty")

	// One heading over the whole list says how many there are once.
	course := drawFolder(t, modelOf(t, map[string]string{"Writing/a.md": lesson("'Go: a'", ""), "Writing/b.md": lesson("'Go: b'", ""), "Writing/c.md": lesson("'Go: c'", "")}), "Writing", ListQuery{})
	inOrder(t, course, `y-lgroup__name--authored">Go</h2>`, ">3</span>", `">a</span>`)
	lacks(t, course, "3 notes")

	recent := FolderRows([]ListFolder{{Name: "Old", RelPath: "Old", Latest: day("2025-01-01")}, {Name: "None", RelPath: "None", Notes: 1}, {Name: "New", RelPath: "New", Latest: day("2026-11-01")}}, SortByRecent, now, wording.En)
	if got := outline([]ListGroup{{Rows: recent}}); got != ": New(11-01) Old(2025-01-01) None(1 note)\n" {
		t.Errorf("folders by latest change: %s", got)
	}

	// A long folder is filtered, and searching it keeps the order asked for.
	long := map[string]string{}
	for i := range manyRows + 1 {
		long[fmt.Sprintf("Writing/%02d-n.md", i)] = "x"
	}
	model = modelOf(t, long)
	page := drawFolder(t, model, "Writing", ListQuery{Sort: SortByName})
	contains(t, page, "data-list-filter", `<input type="hidden" name="sort" value="name">`, `href="/folders/Writing" data-list-link>`, `href="/folders/Writing?sort=name" data-list-link aria-current="true">`)
	// What is left is said aloud, and so is that nothing is.
	contains(t, drawFolder(t, model, "Writing", ListQuery{Filter: "03"}), `data-list-said="1 note"`)
	contains(t, drawFolder(t, model, "Writing", ListQuery{Filter: "zzz"}), `data-list-said="No note matches`)
}

// A list the rules withhold claims nothing: not that it is empty, nor how
// many it holds.
func TestAnIndexWithheldClaimsNothing(t *testing.T) {
	t.Parallel()
	model := withheldModel(t)
	closed := model.DeclaredClosure()
	if !closed.Closed() {
		t.Fatal("the fixture withholds nothing")
	}
	for name, view := range map[string]ListIndexView{
		"courses": NewPathIndex(nil, schema.NavigationRoles{}, closed, ContractGoverning, wording.En, nil),
		"indexes": NewMapIndex(nil, schema.NavigationRoles{}, closed, ContractGoverning, wording.En, nil),
	} {
		page := draw(t, ListIndex(view, layouts.Chrome{Lang: wording.En}))
		if view.Count != "" || view.Shelf.Empty != "" || strings.Contains(page, "data-index-empty") || !strings.Contains(page, "data-home-fault") {
			t.Errorf("the %s index says %q and %q", name, view.Count, view.Shelf.Empty)
		}
	}
	journal := NewJournalIndex(nil, MonthOf(now), model.JournalClosure(), wording.En, nil)
	page := draw(t, JournalIndex(journal, layouts.Chrome{Lang: wording.En}))
	contains(t, page, "data-home-fault")
	lacks(t, page, "data-index-empty", "y-month__caption", "y-indexcount")
	for _, block := range NewDeskBlocks(model, schema.NavigationRoles{}, ContractGoverning, wording.En, nil)[:2] {
		if block.Shelf.Count != "" || block.Shelf.Empty != "" {
			t.Errorf("the desk says %q and %q of the %s", block.Shelf.Count, block.Shelf.Empty, block.Mode)
		}
	}
}

// Why a list is empty depends on whether there are rules, whether they were
// read, and what they name.
func TestAnEmptyIndexSaysWhy(t *testing.T) {
	t.Parallel()
	roles := contractOf(t).NavigationRoles()
	empty := func(state ContractState) string {
		return NewMapIndex(nil, roles, nav.Closure{}, state, wording.En, nil).Shelf.Empty
	}
	contains(t, empty(ContractGoverning), "moc", "source-map", "topic-map")
	contains(t, empty(ContractUnloaded), wording.RestartYomihon.In(wording.En))
	for state, want := range map[ContractState]string{
		ContractGoverning: wording.IndexDeclaredEmptyNext.In(wording.En),
		ContractAbsent:    wording.FolderIndexUngovernedNext.In(wording.En),
		ContractUnloaded:  wording.RestartYomihon.In(wording.En),
	} {
		contains(t, NewFolderIndex(modelOf(t, nil), state, wording.En, nil).Shelf.Empty, want)
		contains(t, NewFolderIndexView(modelOf(t, nil), state, ListQuery{}, now, wording.En).List.Empty, want)
	}
}

func TestTheIndexesNameWhatTheyLeadTo(t *testing.T) {
	t.Parallel()
	model := library(t)
	language := func(path string) string { return map[string]string{coursePath: "ja"}[path] }
	courses := NewPathIndex(model.Paths(), schema.NavigationRoles{}, nav.Closure{}, ContractGoverning, wording.En, language)
	want := []Row{{Text: "Go path", Href: "/courses/Maps/Go%20path.md", Mark: "6 units", Language: "ja"}}
	if diff := cmp.Diff(want, courses.Shelf.Rows); diff != "" {
		t.Errorf("courses (-want +got):\n%s", diff)
	}
	maps := NewMapIndex(model.Maps(), schema.NavigationRoles{}, nav.Closure{}, ContractGoverning, wording.En, nil)
	if diff := cmp.Diff([]Row{{Text: "Reading map", Href: "/notes/Maps/Reading%20map.md", Mark: "1 branch"}}, maps.Shelf.Rows); diff != "" {
		t.Errorf("indexes (-want +got):\n%s", diff)
	}

	// A course whose structure could not be read says so rather than "0".
	unread := modelOf(t, map[string]string{coursePath: "---\ntype: study-path\n---\n## Part {sequence=primry}\n\n- [[A]]\n"})
	row := NewPathIndex(unread.Paths(), schema.NavigationRoles{}, nav.Closure{}, ContractGoverning, wording.En, nil).Shelf.Rows[0]
	if !row.Fault || !strings.Contains(row.Mark, wording.NoStructureRead.In(wording.En)) {
		t.Errorf("an unreadable course is listed as %+v", row)
	}

	reports := NewReportIndex([]nav.Report{
		{RelPath: "System/reports/a.md", Title: "Audit", Date: "2026-07-10", Qualifier: "2026-07-10", Opening: "All well."},
		{RelPath: "System/reports/b.md", Title: "Audit", Qualifier: "second"},
	}, wording.En, nil)
	wantReports := []Row{
		{Text: "Audit", Href: "/notes/System/reports/a.md", When: "2026-07-10", ByTitle: true, Opening: "All well."},
		{Text: "Audit · second", Href: "/notes/System/reports/b.md", When: wording.ReportUndated.In(wording.En), ByTitle: true},
	}
	if diff := cmp.Diff(wantReports, reports.Shelf.Rows); diff != "" {
		t.Errorf("reports (-want +got):\n%s", diff)
	}
	inOrder(t, draw(t, ListIndex(reports, layouts.Chrome{Lang: wording.En})), `data-index="reports"`, `href="/notes/System/reports/a.md"`, "All well.", "2026-07-10")
}

func TestTheRulesOfAFolderAreAbsentUnloadedOrInForce(t *testing.T) {
	t.Parallel()
	for want, files := range map[ContractState]map[string]string{
		ContractAbsent:   {"a.md": "x"},
		ContractUnloaded: {"a.md": "x", schema.ContractRelPath: string(contractText(t))},
	} {
		store, err := snapshot.New(t.Context(), openFolder(t, files), slog.New(slog.DiscardHandler), nil, schema.Ungoverned(), nil)
		if err != nil {
			t.Fatal(err)
		}
		generation := store.Current().Capture()
		if ungoverned, governed := ContractStateFrom(false, generation), ContractStateFrom(true, generation); ungoverned != want || governed != ContractGoverning {
			t.Errorf("a folder of %d files is in state %d, and %d once its rules are loaded", len(files), ungoverned, governed)
		}
	}
}

func month(t *testing.T, value string) Month {
	t.Helper()
	m, ok := ParseMonth(value)
	if !ok {
		t.Fatalf("ParseMonth(%q) refused it", value)
	}
	return m
}

func TestTheJournalIsReadByMonth(t *testing.T) {
	t.Parallel()
	entries := []nav.JournalEntry{
		{RelPath: "Diary/2026-07-31 walk.md", Title: "2026-07-31 — walk", Date: "2026-07-31"}, {RelPath: "Diary/2026-07-01.md", Title: "2026-07-01", Date: "2026-07-01"},
		{RelPath: "Diary/2026-03-02.md", Title: "2026-03-02", Date: "2026-03-02"}, {RelPath: "Diary/2025-01-02.md", Title: "2025-01-02", Date: "2025-01-02"},
		{RelPath: "Diary/loose.md", Title: "loose"},
	}
	journal := func(value string) JournalView {
		return NewJournalIndex(entries, month(t, value), nav.Closure{}, wording.En, func(string) string { return "ja" })
	}
	july := journal("2026-07")
	page := draw(t, JournalIndex(july, layouts.Chrome{Lang: wording.En}))
	// July 2026 begins on a Wednesday: two empty cells, then the first.
	inOrder(t, page, `rel="prev" href="/journal?month=2026-03"`, `<tbody><tr><td class="y-month__cell y-month__cell--outside"></td><td class="y-month__cell y-month__cell--outside"></td><td class="y-month__cell y-month__cell--written" data-journal-day="2026-07-01">`,
		`href="/notes/Diary/2026-07-01.md" aria-label="2026-07-01" data-journal-entry>1</a>`, `data-journal-day="2026-07-31"`, `data-journal-entry lang="ja">walk</a>`,
		`href="/notes/Diary/2026-07-31%20walk.md" data-index-row>`, `lang="ja">walk</span>`, "data-journal-undated", "/notes/Diary/loose.md")
	lacks(t, page, `rel="next"`, "data-index-empty")
	for _, week := range july.Grid.Weeks {
		if len(week) != 7 {
			t.Errorf("a week has %d days", len(week))
		}
	}
	may := draw(t, JournalIndex(journal("2026-05"), layouts.Chrome{Lang: wording.En}))
	contains(t, may, `rel="prev" href="/journal?month=2026-03"`, `rel="next" href="/journal?month=2026-07"`, "data-index-empty")

	for current, want := range map[string]string{"2026-03": "2026-03", "2026-05": "2026-07"} {
		if got := JournalOpensAt(entries, month(t, current)); got.String() != want {
			t.Errorf("in %s the journal opens on %s, want %s", current, got, want)
		}
	}
	if got := JournalOpensAt(entries[4:], month(t, "2026-05")); got.String() != "2026-05" {
		t.Errorf("a journal with no dated entry opens on %s", got)
	}

	for value, days := range map[string]int{"2026-02": 28, "2028-02": 29, "2026-12": 31} {
		if got := month(t, value).days(); got != days {
			t.Errorf("%s has %d days, want %d", value, got, days)
		}
	}
	for _, value := range []string{"", "2026-13", "2026-7", "2026-07-01", "x"} {
		if m, ok := ParseMonth(value); ok {
			t.Errorf("ParseMonth(%q) = %v", value, m)
		}
	}
}
