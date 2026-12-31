package pages

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func drawRail(t *testing.T, s *Sidebar) string {
	t.Helper()
	return draw(t, sidebar(*s, layouts.Chrome{Lang: wording.En, Nonce: `"><script>alert(1)</script>`}))
}

// The column beside a note is the course that teaches it, else the index it
// is, else the folder it lies in.
func TestTheSidebarShowsWhereTheNoteStands(t *testing.T) {
	t.Parallel()
	shell := shellOf(library(t))
	for path, tt := range map[string]struct {
		mode      SidebarMode
		has, gone []string
	}{
		"Writing/lessons/go/L02.md": {SidebarCourse, []string{
			`data-book-path="Maps/Go path.md"`, `href="/courses/Maps/Go%20path.md?from=Writing%2Flessons%2Fgo%2FL02.md"`, `<details open data-book-branch=`,
			`class="ui-navitem is-active" href="/notes/Writing/lessons/go/L02.md" aria-current="page"`,
			wording.EntryNonInstanceTitle.In(wording.En), wording.EntryUnresolvedTitle.In(wording.En), wording.EntryAmbiguousTitle.In(wording.En),
		}, []string{"y-steps"}},
		"Maps/Reading map.md":                {SidebarIndex, []string{`href="/notes/Maps/Reading%20map.md" aria-current="page"`, `<span class="ui-navitem__count">1</span>`}, []string{"y-railbook"}},
		"Concepts/go/C01.md":                 {SidebarFolder, []string{`href="/folders/Concepts/go"`, `href="/notes/Concepts/go/C01.md" aria-current="page"`, `href="/notes/Concepts/go/C02.md"`}, []string{"/notes/Reading%20list.md"}},
		"Reading list.md":                    {SidebarFolder, []string{`href="/folders"`, `aria-current="page"`, wording.VaultRoot.In(wording.En)}, nil},
		"System/reports/2026-07-10 audit.md": {SidebarFolder, []string{`href="/reports"`, `aria-current="page"><span>Vault audit`}, nil},
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			rail := NewNoteSidebar(shell, path, "")
			if rail.Mode != tt.mode {
				t.Errorf("the sidebar is a %s, want a %s", rail.Mode, tt.mode)
			}
			page := drawRail(t, &rail)
			contains(t, page, append(tt.has, ">example-vault<")...)
			lacks(t, page, append(tt.gone, "<script>alert")...)
			if got := strings.Count(page, `aria-current="page"`); got != 1 {
				t.Errorf("%d rows are the current one, want 1", got)
			}
		})
	}
	// A name the disk spells in decomposed form is the same note.
	if rail := NewFolderSidebar(nav.Shell{Nav: modelOf(t, map[string]string{"Caf\u00e9/a.md": "x"})}, "Cafe\u0301/a.md"); len(rail.here) != 1 {
		t.Errorf("a decomposed path finds %d neighbours, want 1", len(rail.here))
	}
}

func TestTheSidebarMarksWhatTheReaderKeptAndFinished(t *testing.T) {
	t.Parallel()
	rail := NewNoteSidebar(shellOf(library(t)), "Writing/lessons/go/L02.md", "")
	rail.KeptNote, rail.Finished = lessonPath, map[string]bool{lessonPath: true}
	row := between(t, drawRail(t, &rail), `href="/notes/Writing/lessons/go/L01.md"`, "</a>")
	contains(t, row, `data-finished-note="`+lessonPath+`"`, "y-bookmark__ribbon", wording.Draft.In(wording.En))
}

// The contents of the note stand under its own row, in every column that has
// one.
func TestTheContentsStandUnderTheCurrentRow(t *testing.T) {
	t.Parallel()
	shell := shellOf(library(t))
	for _, path := range []string{"Writing/lessons/go/L02.md", "Concepts/go/C01.md"} {
		view := NoteView{Language: "ja", TOC: []render.TOCEntry{{Level: 2, Text: "Part", ID: "part"}}, Sidebar: NewNoteSidebar(shell, path, "")}
		inOrder(t, drawRail(t, new(view.sidebarWithContents())), `aria-current="page"`, `<nav class="y-railtoc"`, `lang="ja"`, `<a href="#part" data-level="2">Part</a>`, `</nav>`, `class="ui-navitem`)
	}
}

func TestTheLibraryListsOnlyWhatTheFolderHolds(t *testing.T) {
	t.Parallel()
	page := drawRail(t, new(NewLibrarySidebar(shellOf(library(t)), LibraryMarks, "Concepts")))
	inOrder(t, page, `href="/"`, `href="/courses"`, `href="/indexes"`, `href="/journal"`, `href="/reports"`, `href="/marks" aria-current="page"`, `>2</span>`,
		`href="/folders"`, `href="/folders/Concepts" aria-current="page"`, `href="/folders/Maps"`)
	lacks(t, page, "navigation-diagnostics", "journal-diagnostics", "data-drawer-only")

	bare := drawRail(t, new(NewDrawerSidebar(nav.Shell{Nav: modelOf(t, map[string]string{"a.md": "x"})}, LibraryReports)))
	contains(t, bare, "data-drawer-only", `href="/reports" aria-current="page"`)
	lacks(t, bare, `"/courses"`, `"/indexes"`, `"/journal"`, `"/marks"`, `"/folders"`)
}

// What the rules withhold is said once, with its reason, unless the page
// itself says it.
func TestTheSidebarSaysWhatTheRulesWithhold(t *testing.T) {
	t.Parallel()
	rail := NewLibrarySidebar(nav.Shell{Nav: withheldModel(t)}, LibraryDesk, "")
	contains(t, drawRail(t, &rail), `data-sidebar-group="navigation-diagnostics"`, `data-sidebar-group="journal-diagnostics"`, "../escape")
	unread := (*schema.Contract)(nil).Capabilities(schema.Unreadable(errors.New("line 24")))
	if got := strings.Count(drawRail(t, new(NewLibrarySidebar(nav.Shell{Nav: emptyModel(&unread)}, LibraryDesk, ""))), "line 24"); got != 1 {
		t.Errorf("a rules file that closes everything gives its reason %d times", got)
	}
	rail.FaultsStated = true
	lacks(t, drawRail(t, &rail), "navigation-diagnostics", "journal-diagnostics", "../escape")
}

func manyNotes(t *testing.T, n int) *nav.Model {
	t.Helper()
	files := map[string]string{}
	for i := range n {
		files[fmt.Sprintf("Notes/N%02d.md", i)] = "x"
		files[fmt.Sprintf("F%02d/a.md", i)] = "x"
	}
	return modelUnder(t, &schema.Contract{}, files)
}

// A long column can be filtered, and one too long to draw shows the rows
// around the current one and says how many it left out.
func TestALongSidebarIsFilteredAndCut(t *testing.T) {
	t.Parallel()
	short := drawRail(t, new(NewFolderSidebar(nav.Shell{Nav: manyNotes(t, filterRows)}, "Notes/N00.md")))
	lacks(t, short, "<input", "initRailFilter", "data-rail-trimmed")

	shell := nav.Shell{Nav: manyNotes(t, 40)}
	long := drawRail(t, new(NewFolderSidebar(shell, "Notes/N20.md")))
	contains(t, long, "<input", "function initRailFilter(rail, input) {", "initRailFilter(rail, input);", `href="/notes/Notes/N08.md"`, `href="/notes/Notes/N31.md"`, `data-rail-trimmed="16" data-rail-dir="Notes"`)
	lacks(t, long, "N07.md", "N32.md", "<script>alert")
	contains(t, drawRail(t, new(NewLibrarySidebar(shell, LibraryDesk, ""))), `data-rail-trimmed="17"`)

	rows := make([]Row, 40)
	for i := range rows {
		rows[i].Text = strconv.Itoa(i)
	}
	for current, first := range map[int]string{-1: "0", 0: "0", 39: "16"} {
		here := Shelf{Rows: append([]Row(nil), rows...)}
		if current >= 0 {
			here.Rows[current].Current = true
		}
		if window, trimmed := railRows(&here, 24); len(window) != 24 || trimmed != 16 || window[0].Text != first {
			t.Errorf("with row %d current the column starts at %s with %d rows and leaves out %d, want %s, 24 and 16", current, window[0].Text, len(window), trimmed, first)
		}
	}
}

func TestTheNoteSidebarWiresTabsAndCarriesMarksCount(t *testing.T) {
	t.Parallel()
	shell := shellOf(library(t))
	for name, rail := range map[string]Sidebar{
		"course": NewNoteSidebar(shell, "Writing/lessons/go/L02.md", ""),
		"folder": NewFolderSidebar(shell, "Concepts/go/C01.md"),
		"index":  NewIndexSidebar(shell),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := drawRail(t, &rail)
			contains(t, page,
				`id="_y-railtab-context"`, `aria-controls="_y-railpane-context"`,
				`id="_y-railtab-library"`, `aria-controls="_y-railpane-library"`,
				`id="_y-railpane-context"`, `role="tabpanel"`, `aria-labelledby="_y-railtab-context"`,
				`id="_y-railpane-library"`, `aria-labelledby="_y-railtab-library"`,
				`href="/marks"`, `<span class="ui-navitem__count">2</span>`,
			)
		})
	}
}
