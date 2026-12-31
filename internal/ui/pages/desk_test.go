package pages

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func drawDesk(t *testing.T, view *HomeView) string {
	t.Helper()
	return draw(t, Home(*view, layouts.Chrome{Lang: wording.En}))
}

func deskOf(t *testing.T, state ContractState) []DeskBlock {
	t.Helper()
	return NewDeskBlocks(library(t), schema.NavigationRoles{}, state, wording.En, nil)
}

// The desk leads with the place that was kept, else with the courses, and
// the health page is one line away without a count it could get wrong.
func TestTheDeskLeadsWithWhatToReadNext(t *testing.T) {
	t.Parallel()
	view := HomeView{Blocks: deskOf(t, ContractGoverning), VaultName: "V", VaultPath: "/v", Marks: MarkList{Empty: "none"}}
	page := drawDesk(t, &view)
	inOrder(t, page, `y-modeblock--lead" data-home-block="courses"`, `href="/courses/Maps/Go%20path.md"`, `data-home-block="indexes"`, `data-home-block="reports"`, `data-home-block="folders"`,
		"data-home-vault", "<code>/v</code>", `href="/notes/README.md"`, `<a href="/health">`+wording.HealthTitle.In(wording.En)+`</a>`)
	lacks(t, page, "data-home-continue", `data-home-block="marks"`, `data-home-block="notice"`, "data-home-fault")

	view.Continue = ContinueRow{Show: true, Title: "Alpha", Language: "ja", Href: "/notes/a.md?at=40", Kicker: "Course", Section: RowPlace{Text: "Cancel", Language: "en"}, Age: "2 h ago", AgeAt: "2026-11-26T09:00:00Z", Endpoint: "/bookmark"}
	view.ReadmeMissing = true
	page = drawDesk(t, &view)
	inOrder(t, page, "data-home-continue", `<time datetime="2026-11-26T09:00:00Z">2 h ago</time>`, `lang="ja">Alpha</h2>`, `lang="en">Cancel</span>`, `href="/notes/a.md?at=40"`, "data-bookmark-remove", `data-bookmark-endpoint="/bookmark"`, `data-home-block="courses"`)
	lacks(t, page, "y-modeblock--lead", "data-home-readme")

	// A place that is gone still says what it was, and can still be let go.
	view.Continue.Href, view.Continue.Notice = "", "The note is gone."
	page = drawDesk(t, &view)
	contains(t, page, "The note is gone.", "data-bookmark-remove")
	lacks(t, page, "data-continue-link")
}

// Each shelf on the desk is the beginning of its own page.
func TestTheDeskShowsTheBeginningOfEachPage(t *testing.T) {
	t.Parallel()
	model := library(t)
	reports := NewReportIndex(model.Reports(), wording.En, nil)
	blocks := map[string]Shelf{}
	for _, block := range deskOf(t, ContractGoverning) {
		blocks[block.Mode] = block.Shelf
	}
	if diff := cmp.Diff(reports.Shelf.Rows, blocks[reportMode].Rows); diff != "" {
		t.Errorf("reports on the desk (-page +desk):\n%s", diff)
	}
	rows := Shelf{Rows: []Row{{Heading: true, Text: "H"}, {Text: "a", Href: "a"}, {Text: "broken", Fault: true}, {Text: "b", Href: "b"}}}
	if got := shelfRows(&rows, 2); len(got) != 2 || got[0].Text != "a" || got[1].Text != "broken" {
		t.Errorf("the first two rows are %+v, want the note and the fault, without the heading", got)
	}

	// Without rules the folders come first and an empty shelf is not drawn;
	// with them an empty shelf says why it is empty.
	bare := modelUnder(t, &schema.Contract{}, map[string]string{"A/a.md": "x", "B/a.md": "x", "B/b.md": "x"})
	alone := NewDeskBlocks(bare, schema.NavigationRoles{}, ContractAbsent, wording.En, nil)
	if len(alone) != 1 || alone[0].Mode != folderMode {
		t.Errorf("a folder without rules has the shelves %+v", alone)
	}
	page := drawDesk(t, &HomeView{Blocks: alone})
	inOrder(t, page, `href="/folders/B"`, `href="/folders/A"`)
	governed := NewDeskBlocks(modelOf(t, map[string]string{"Notes/a.md": "x"}), contractOf(t).NavigationRoles(), ContractGoverning, wording.En, nil)
	contains(t, drawDesk(t, &HomeView{Blocks: governed}), `data-nothing="shelf"`, "study-path")
}

func TestTheDeskSaysWhatIsWrong(t *testing.T) {
	t.Parallel()
	page := drawDesk(t, &HomeView{
		Fault: Fault{Quoted: "rules unread"}, PrivacyFault: Fault{Quoted: "privacy unread"}, Degraded: "Older content.", DegradedDetail: "permission denied",
		Notices: []FolderNotice{{Title: "Links", Summary: "A summary.", Detail: "x -> y"}}, Marks: MarkList{Fault: "marks unread"},
	})
	for kind, says := range map[string]string{"marks": "marks unread", "notice": "x -&gt; y", "faults": "rules unread", "privacy": "privacy unread", "degraded": "permission denied"} {
		contains(t, between(t, page, `data-home-block="`+kind+`"`, "</section>"), says)
	}
}

// What the folder's rules could not say is told in the reader's language when
// the reason is known, and quoted when it is not.
func TestAFaultIsExplainedOrQuoted(t *testing.T) {
	t.Parallel()
	if got := FaultOf(wording.En, schema.Rejected("no roles"), schema.Rejected("no roles"), schema.Rejected("no journal"), schema.Claim{}); got.Quoted != "no roles; no journal" || got.Said != "" {
		t.Errorf("FaultOf = %+v, want each reason once and nothing for what was not refused", got)
	}
	unread := schema.Unreadable(errors.New("line 24: unknown key")).Claim()
	if got := FaultOf(wording.En, unread, unread); got.Quoted != "line 24: unknown key" || !strings.Contains(got.Said, wording.RestartOnceMended.In(wording.En)) {
		t.Errorf("an unreadable rules file is told as %+v", got)
	}
	if got := FaultOf(wording.En); got.Stated() {
		t.Errorf("no claim is a fault: %+v", got)
	}
}

func TestRecentlyChangedNotesAreFiveOrNone(t *testing.T) {
	t.Parallel()
	summary := func(path string, ago time.Duration) nav.NoteSummary {
		return nav.NoteSummary{RelPath: path, Title: path, Modified: now.Add(-ago)}
	}
	hours := func(ages ...int) (notes []nav.NoteSummary) {
		for i, age := range ages {
			notes = append(notes, summary("N/"+string(rune('a'+i))+".md", time.Duration(age)*time.Hour))
		}
		return notes
	}
	for name, tt := range map[string]struct {
		notes []nav.NoteSummary
		want  string
	}{
		"six notes, latest first":                      {hours(5, 4, 3, 2, 1, 0), "f e d c b"},
		"too few to be a selection":                    {hours(1, 2, 3, 4, 5), ""},
		"written together with one left out":           {hours(1, 2, 3, 4, 4, 4), "a b c"},
		"a folder copied in one go says nothing of it": {hours(1, 1, 1, 1, 1, 1), ""},
	} {
		var got []string
		for _, row := range NewRecentShelf(tt.notes, now, wording.En, nil).Rows {
			got = append(got, strings.TrimSuffix(strings.TrimPrefix(row.Text, "N/"), ".md"))
		}
		if diff := cmp.Diff(tt.want, strings.Join(got, " ")); diff != "" {
			t.Errorf("%s (-want +got):\n%s", name, diff)
		}
	}
}
