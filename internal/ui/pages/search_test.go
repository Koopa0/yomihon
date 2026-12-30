package pages

import (
	"testing"

	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func drawResults(t *testing.T, view *SearchView) string {
	t.Helper()
	return draw(t, SearchResults(*view, wording.En))
}

func TestSearchShowsWhatWasFound(t *testing.T) {
	t.Parallel()
	view := fullSearch()
	view.Results[0].Language = "ja"
	view.Results[0].LeadNear = []SnippetRun{{Text: "near"}}
	view.Results[0].TagRuns = []SnippetRun{{Text: "tagged", Hit: true}}
	view.Results[1].Changed, view.Now, view.ByDate = day("2026-11-02"), now, true
	view.Results[1].Lead = []SnippetRun{{Text: "old", Deleted: true}, {Text: "conf", Hit: true, Deleted: true}}
	page := draw(t, Search(view, layouts.Chrome{Lang: wording.En}))
	inOrder(t, page, `<input type="search" name="q" value="kafka"`, `data-live-search-status`, `data-result-count="45"`, `<h1 `, "kafka", `data-live-search-stale="kafka" hidden`,
		"45 notes", `aria-pressed="true">All</a>`, `<option value="/search?in=Notes&amp;q=kafka">`,
		`href="/notes/Writing/lessons/go/L01.md#:~:text=kafka"`, `lang="ja">L01`, `y-found__wide">before <mark>kafka</mark></span>`, `y-found__narrow">near</span>`,
		"Unit", ">go<", ">Draft<", "<mark>tagged</mark>", "alias",
		`href="/notes/Notes/Config.md"`, `y-found__lead--code`, "<del>old</del><del><mark>conf</mark></del>", ">11-02<",
		`href="/search?q=kafka&amp;shown=40" data-search-choice`, "2 of 45")
	lacks(t, page, "data-search-none")
}

// Nothing found offers a way on; a search that could not run does not say
// that nothing was found.
func TestSearchThatFindsNothingOffersAWayOn(t *testing.T) {
	t.Parallel()
	none := drawResults(t, &SearchView{Query: "a b", Near: SearchNear{Word: "ab", Href: "/search?q=ab"}})
	inOrder(t, none, `data-search-none`, `href="/search?q=ab">ab</a>`, `href="/folders"`)

	down := drawResults(t, &SearchView{Query: "a", Unavailable: "Being built.", Fault: Fault{Quoted: "why"}})
	contains(t, down, "data-search-diagnostic", "Being built.", "why")
	lacks(t, down, "data-search-none", "0 notes")

	contains(t, drawResults(t, &SearchView{}), "data-recent-searches")
}

func TestTheSearchPanelLeadsToWhatItNames(t *testing.T) {
	t.Parallel()
	panel := func(v SearchPanelView) string { return draw(t, SearchPanel(v, wording.En)) }
	inOrder(t, panel(SearchPanelView{
		Query: "go", Total: 1234, AllHref: "/search?q=go",
		Notes:   []SearchPanelNote{{TitleRuns: []SnippetRun{{Text: "Go", Hit: true}}, Folder: "Notes", Href: "/notes/Go.md", Language: "ja"}},
		Folders: []SearchPanelFolder{{NameRuns: []SnippetRun{{Text: "go", Hit: true}}, Parent: "Writing", Count: 2, Href: "/folders/Writing/go"}},
	}), `role="listbox"`, `role="option" href="/notes/Go.md"`, `lang="ja"><mark>Go</mark>`, "Notes", `href="/folders/Writing/go"`, "Writing", "2 notes", `href="/search?q=go"`, "1,234")
	contains(t, panel(SearchPanelView{}), "data-recent-searches")
	contains(t, panel(SearchPanelView{Query: "x", Near: SearchNear{Word: "y", Href: "/search?q=y"}}), "data-search-none", `href="/search?q=y"`)
	down := panel(SearchPanelView{Query: "x", Unavailable: "Being built."})
	contains(t, down, "data-search-diagnostic", "Being built.")
	lacks(t, down, "data-search-none")
}

func TestAPathIsWrittenIntoAnAddressWhole(t *testing.T) {
	t.Parallel()
	const rel = "A b/C#1?&日%2F.md"
	const escaped = "A%20b/C%231%3F&%E6%97%A5%252F.md"
	for want, got := range map[string]string{
		"/notes/" + escaped:           notesHref(rel),
		"/notes/a.md":                 PlaceHref("a.md", ""),
		"/notes/a.md?at=12#%E6%97%A5": ResumeHref("a.md", "日", 12),
		"/notes/a.md?at=0#b":          ResumeHref("a.md", "b", 0),
		"/courses/c.md":               courseHrefFrom("c.md", ""),
		"/search?in=Notes&kind=unit&q=a%26b&shown=40&sort=recent": SearchState{Query: "a&b", Sort: "recent", Kind: "unit", In: "Notes", Shown: 40}.Address(),
		"/search?q=a": SearchState{Query: "a", Shown: SearchStep}.Address(),
		"obsidian://open?path=/v%20a/A%20b/C%231%3F%26%E6%97%A5%252F.md": ObsidianHref("/v a", rel),
	} {
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	if got := ObsidianHref("", "a.md") + ObsidianHref("/v", ""); got != "" {
		t.Errorf("an address of half a place: %s", got)
	}
}
