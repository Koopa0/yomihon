package pages

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func drawHealth(t *testing.T, view *HealthView) string {
	t.Helper()
	return draw(t, Health(*view, layouts.Chrome{Lang: wording.En}))
}

// Every list the view holds reaches the page: a finding nobody draws lets the
// page call the folder healthy.
func TestEveryHealthFindingReachesThePage(t *testing.T) {
	t.Parallel()
	full := fullHealth()
	quiet := []string{"IslandCount", "UnmappedConcepts", "EmptyBranches", "Notices", "InstanceScopeUnknown", "SchemaScopeUnknown", "LastComplete", "Sort", "Page", "Sidebar"}
	for _, field := range reflect.VisibleFields(reflect.TypeFor[HealthView]()) {
		if slices.Contains(quiet, field.Name) {
			continue
		}
		view := HealthView{}
		reflect.ValueOf(&view).Elem().FieldByIndex(field.Index).Set(reflect.ValueOf(full).FieldByIndex(field.Index))
		if field.Name == "Islands" {
			view.IslandCount = full.IslandCount
		}
		page := drawHealth(t, &view)
		if strings.Contains(page, `data-nothing="health"`) || strings.Count(page, `<td class="y-findings__file"`) != 1 || strings.Contains(page, "></h2>") || strings.Contains(page, `about__text"></p>`) {
			t.Errorf("%s does not reach one row under a heading that explains it: %s", field.Name, shown(page))
		}
	}

	page := drawHealth(t, &full)
	inOrder(t, page, `<span class="y-healthshape__total">13 `, `y-severity--error`, "Sources/Raw.md", "permission denied",
		"Notes/Linked.md", "symbolic link", "navigation build failed", "Ghost", "Phantom", `href="/notes/Concepts/go/C02.md"`,
		`href="/notes/A/Repeat.md"`, `href="/notes/B/Repeat.md"`, `data-health-coverage="concepts"`, `data-health-coverage="branches"`, "Waiting")
	if got := strings.Count(page, "y-severity--unreadable"); got != 1 {
		t.Errorf("%d rows are marked unreadable, want the file that could not be read alone", got)
	}
}

func TestAHealthyFolderIsSaidToBeSoOnlyWhenAllWasSeen(t *testing.T) {
	t.Parallel()
	clean := HealthView{UnmappedConcepts: []nav.NoteRef{{Name: "C", RelPath: "C.md"}}}
	contains(t, drawHealth(t, &clean), `data-nothing="health"`, `data-health-coverage="concepts"`)

	unread, other := Fault{Quoted: "not built"}, Fault{Quoted: "not read"}
	for name, tt := range map[string]struct {
		view   HealthView
		titles int
	}{
		"both for one reason": {HealthView{InstanceScopeUnknown: unread, SchemaScopeUnknown: unread}, 1},
		"each for its own":    {HealthView{InstanceScopeUnknown: unread, SchemaScopeUnknown: other}, 2},
		"the first alone":     {HealthView{InstanceScopeUnknown: unread}, 1},
		"the second alone":    {HealthView{SchemaScopeUnknown: other}, 1},
		"a notice":            {HealthView{Notices: []FolderNotice{{Title: "T", Summary: "S", Detail: "D"}}}, 1},
	} {
		page := drawHealth(t, &tt.view)
		lacks(t, page, `data-nothing="health"`, "y-findings", "y-healthshape")
		if got := strings.Count(page, "y-healthsection__title"); got != tt.titles {
			t.Errorf("%s: %d headings, want %d", name, got, tt.titles)
		}
	}
}

func TestTheHealthPageSaysWhyAFileWasNotRead(t *testing.T) {
	t.Parallel()
	read, parse := HealthBlockedSource{Path: "a.md", Reason: "denied"}, HealthBlockedSource{Path: "b.md", Reason: "index out of range", ParsePanic: true}
	for want, blocked := range map[string][]HealthBlockedSource{
		wording.BlockedLede.In(wording.En):      {read},
		wording.ParseBlockedLede.In(wording.En): {parse},
		wording.MixedBlockedLede.In(wording.En): {read, parse},
	} {
		view := HealthView{Blocked: blocked}
		if got := view.kindLede(healthBlocked, wording.En); got != want {
			t.Errorf("%v are explained as %q, want %q", blocked, got, want)
		}
	}
	view := HealthView{Blocked: []HealthBlockedSource{parse}, LastComplete: "2026-11-01"}
	contains(t, drawHealth(t, &view), "index out of range", "2026-11-01")

	// A file over the reading limit is reached from its own page by address.
	large := HealthView{Skipped: []HealthSkippedSource{{Path: "big é.md", Size: 5 << 20, Says: "Too large."}}}
	_, id, _ := strings.Cut(sourceBoundHealthHref("big é.md"), "#")
	contains(t, drawHealth(t, &large), `id="`+id+`"`, "Too large.", "5.0 MiB")
	page := draw(t, File(FileView{Kind: FileInfo, RelPath: "big é.md", Size: 5 << 20, SourceLimit: 4 << 20, SourceLimitFinding: true}, layouts.Chrome{Lang: wording.En}))
	contains(t, page, `href="/health?page=all#`+id+`"`)
}

// Sorting moves rows within their kind, never between kinds, and says on the
// column which way it runs.
func TestHealthRowsAreOrderedWithinTheirKind(t *testing.T) {
	t.Parallel()
	note := func(name string) nav.NoteRef { return nav.NoteRef{Name: name, RelPath: name + ".md"} }
	view := HealthView{
		Unwritten:    []snapshot.HealthLink{{From: note("Z"), Target: "a"}, {From: note("Z"), Target: "b"}, {From: note("A"), Target: "c"}},
		SchemaFaults: []HealthNoteFindings{{Note: note("Z"), Severity: judge.SeverityWarn, Count: 1}, {Note: note("A"), Severity: judge.SeverityError, Count: 2}, {Note: note("M"), Severity: judge.SeverityError, Count: 5}},
	}
	for column, want := range map[string]struct{ order, sorted string }{
		"finding":  {"Z A Z A M", "other"},
		"file":     {"A Z A M Z", "ascending"},
		"severity": {"Z A A M Z", "descending"},
		"count":    {"Z A M A Z", "descending"},
		"../x":     {"Z A Z A M", "other"},
	} {
		view.Sort = ParseHealthColumn(column)
		var order []string
		for _, row := range view.rows(wording.En) {
			order = append(order, row.subject())
		}
		if got := strings.Join(order, " "); got != want.order {
			t.Errorf("by %s the rows are %s, want %s", column, got, want.order)
		}
		contains(t, drawHealth(t, &view), `y-findings__head--`+string(view.Sort)+`" aria-sort="`+want.sorted+`"`)
	}
}

func TestALongHealthListIsPaged(t *testing.T) {
	t.Parallel()
	view := HealthView{Sort: HealthByFile, EmptyBranches: fullHealth().EmptyBranches}
	for i := range 2*healthPageSize + 3 {
		view.Skipped = append(view.Skipped, HealthSkippedSource{Path: fmt.Sprintf("N%02d.md", i)})
	}
	var walked []string
	for _, number := range []PageNumber{1, 2, 3} {
		view.Page = number
		window, _ := view.divide(view.rows(wording.En))
		for _, row := range window {
			walked = append(walked, row.FilePath)
		}
		page := drawHealth(t, &view)
		if strings.Contains(page, ">"+wording.PagerPrevious.In(wording.En)+"<") == (number == 1) || strings.Contains(page, ">"+wording.PagerNext.In(wording.En)+"<") == (number == 3) || strings.Contains(page, "data-health-coverage") != (number == 3) {
			t.Errorf("page %v offers the wrong ways on, or the coverage before the end", number)
		}
	}
	if !slices.IsSorted(walked) || len(slices.Compact(slices.Clone(walked))) != len(view.Skipped) {
		t.Errorf("the pages show %d rows, want each of %d once and in order", len(walked), len(view.Skipped))
	}
	for value, want := range map[string]PageNumber{"": 1, "0": 1, "-1": 1, "x": 1, "99999999999": 1, "2": 2, "all": AllPages} {
		if got := ParsePageNumber(value); got != want {
			t.Errorf("ParsePageNumber(%q) = %v, want %v", value, got, want)
		}
	}
	view.Page = 9
	if window, strip := view.divide(view.rows(wording.En)); strip.Number != 1 || len(window) != healthPageSize {
		t.Errorf("a page past the end shows %d rows of page %d", len(window), strip.Number)
	}
	view.Page = AllPages
	page := drawHealth(t, &view)
	if got := strings.Count(page, `<td class="y-findings__file"`); got != len(view.Skipped) || strings.Contains(page, "y-pager") {
		t.Errorf("the whole list shows %d rows, want %d and no pager", got, len(view.Skipped))
	}
	contains(t, page, `href="?sort=count"`)

	address := func(n PageNumber) string { return n.String() }
	got := NewPager(4, 10, 95, address)
	want := Pager{First: 30, Last: 40, Total: 95, Number: 4, Count: 10, Previous: "3", Next: "5", Whole: "all", Numbers: []PagerPage{{2, "2", false}, {3, "3", false}, {4, "4", true}, {5, "5", false}, {6, "6", false}}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("NewPager(4) (-want +got):\n%s", diff)
	}
}

// A finding weighs the same on the health page and in the answer the check
// command gives a program.
func TestTheHealthPageWeighsAFindingAsTheCheckDoes(t *testing.T) {
	t.Parallel()
	root := folderOf(t, map[string]string{
		schema.ContractRelPath: string(contractText(t)) + "\n[privacy]\nnever_egress_dirs = []\n",
		"Notes/a.md":           "# Titled\n\n[[Nowhere]] [[Second title]] [[Same]]\n",
		"Notes/b.md":           "# Second title\n",
		"Concepts/Same.md":     "x\n",
		"Writing/Same.md":      "x\n",
		"Notes/shut.md":        "x\n",
	})
	if err := os.Symlink("a.md", filepath.Join(root, "Notes", "link.md")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	check := func() {
		payload, _, err := judge.RunCheck(t.Context(), &judge.CheckOptions{Root: root, All: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := payload.WriteTo(&out); err != nil {
			t.Fatal(err)
		}
	}
	check()
	// With one file unreadable the rules about the whole folder are withheld.
	if err := os.Chmod(filepath.Join(root, "Notes", "shut.md"), 0); err != nil {
		t.Fatal(err)
	}
	check()
	for _, rule := range healthRules {
		if rule.id == judge.RuleScanUnreadable && os.Geteuid() == 0 {
			continue // Every file opens for root.
		}
		if want := `"rule_id":"` + string(rule.id) + `","severity":"` + rule.severity.String() + `"`; !strings.Contains(out.String(), want) {
			t.Errorf("the check does not answer %s: %s", want, out.String())
		}
	}
}
