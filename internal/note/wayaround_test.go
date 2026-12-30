package note_test

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const lessonNote = "---\ntype: lesson\n---\nbody\n"

// sidebarOf is the left rail, with the mode it is in.
func sidebarOf(t *testing.T, body string) (rail, mode string) {
	t.Helper()
	rail = between(t, body, `<aside class="y-rail-left"`, "</aside>")
	mode, _, _ = strings.Cut(between(t, rail, `data-sidebar-mode="`, ">"), " ")
	return rail, strings.TrimSuffix(strings.TrimPrefix(mode, `data-sidebar-mode="`), `"`)
}

// footOf is where the foot of the page leads, by what each link is.
func footOf(t *testing.T, body string) map[string]string {
	t.Helper()
	got := map[string]string{}
	foot := between(t, body, `<nav class="y-steps`, "</nav>")
	for _, m := range regexp.MustCompile(`<a class="[^"]*?(path|asidelink|next|prev)" href="([^"]*)"`).FindAllStringSubmatch(foot, -1) {
		got[m[1]] = m[2]
	}
	return got
}

func TestEachPageHasTheSidebarOfItsKind(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"README.md":              "# Vault\n",
		"Writing/Slices.md":      "---\ntype: lesson\ndraft: true\n---\nbody\n",
		"Writing/Maps lesson.md": lessonNote,
		"Maps/Go path.md":        "---\ntype: study-path\n---\n# Go path\n\n## data | Data | 資料 {sequence=primary}\n\n- [[Slices]]\n- [[Maps lesson]]\n",
		"Maps/atlas.md":          "---\ntype: topic-map\n---\n## Themes\n\n- [[linked]]\n- [[Ghost Essay]]\n",
		"Concepts/linked.md":     "---\ntype: concept\n---\nprose\n",
		"Diary/2026-07-31.md":    "today\n",
		"Notes/c.txt":            "plain\n",
	}), rules(t))
	drawerOnly := regexp.MustCompile(`^<aside[^>]* data-drawer-only\b`)
	for _, tt := range []struct {
		target, mode string
		drawer       bool
	}{
		{target: "/notes/Writing/Slices.md", mode: "course"},
		{target: "/notes/Maps/Go path.md", mode: "course"},
		{target: "/notes/Maps/atlas.md", mode: "index"},
		{target: "/notes/Concepts/linked.md", mode: "folder"},
		{target: "/notes/Diary/2026-07-31.md", mode: "folder"},
		{target: "/notes/Notes/c.txt", mode: "folder"},
		{target: "/", mode: "library"},
		{target: "/folders", mode: "library"},
		{target: "/folders/Notes", mode: "library"},
		{target: "/marks", mode: "library"},
		{target: "/indexes", mode: "index"},
		{target: "/journal", mode: "library", drawer: true},
		{target: "/health", mode: "library", drawer: true},
		{target: "/compare/Maps/atlas.md?with=Diary%2F2026-07-31.md", mode: "library", drawer: true},
	} {
		rail, mode := sidebarOf(t, page(t, h, strings.ReplaceAll(tt.target, " ", "%20")))
		if got := drawerOnly.MatchString(rail); mode != tt.mode || got != tt.drawer {
			t.Errorf("GET %s has the sidebar %q, only in the drawer = %v; want %q, %v", tt.target, mode, got, tt.mode, tt.drawer)
		}
	}
	book, _ := sidebarOf(t, page(t, h, "/notes/Writing/Maps%20lesson.md"))
	if got := strings.Count(book, `<span class="ui-navitem__count">草稿</span>`); got != 1 {
		t.Errorf("the book marks %d lessons as drafts, want the one that is", got)
	}
	index, _ := sidebarOf(t, page(t, h, "/notes/Maps/atlas.md"))
	lacks(t, "the index's sidebar", index, "Ghost Essay")
}

// Two courses teach B and two teach C. Only the one filed under C's own domain
// can speak for it, and B has none.
func TestTheFootWalksTheCourseOfTheNotesOwnDomainElseTheFolder(t *testing.T) {
	const dir, course = "/notes/Writing/golang/", "/courses/Maps/golang/Go.md?from=Writing%2Fgolang%2F"
	syllabus := func(rows string) string {
		return "---\ntype: study-path\n---\n## start | Start | 開始 {sequence=primary}\n\n" + rows
	}
	files := map[string]string{
		"Maps/golang/Go.md":      syllabus("- [[A]]\n- [[M]]\n\t- 選修 {sequence=local}\n\t\t- [[Extra]]\n- [[C]]\n"),
		"Maps/japanese/Other.md": syllabus("- [[C]]\n- [[B]]\n"),
		"Maps/meta/Third.md":     syllabus("- [[B]]\n"),
	}
	for _, name := range []string{"A", "B", "C", "Extra", "M"} {
		files["Writing/golang/"+name+".md"] = lessonNote
	}
	h := open(t, writeNotes(t, files), rules(t, `domain_from = ["Concepts"]`, `domain_from = ["Writing", "Maps"]`))
	for name, want := range map[string]map[string]string{
		"M": {"path": course + "M.md", "prev": dir + "A.md", "next": dir + "C.md", "asidelink": dir + "Extra.md"},
		"C": {"path": course + "C.md", "prev": dir + "M.md"},
		"B": {"prev": dir + "A.md", "next": dir + "C.md"},
	} {
		if diff := cmp.Diff(want, footOf(t, page(t, h, dir+name+".md"))); diff != "" {
			t.Errorf("the foot of %s leads to (-want +got):\n%s", name, diff)
		}
	}
}

func TestAFolderOfManyNotesIsTrimmedAroundTheOneBeingRead(t *testing.T) {
	files := map[string]string{}
	for i := 1; i <= 40; i++ {
		files[fmt.Sprintf("Diary/第%d課.md", i)] = "words\n"
	}
	rail, _ := sidebarOf(t, page(t, open(t, writeNotes(t, files), nil), "/notes/Diary/第9課.md"))
	var rows []string
	for _, m := range regexp.MustCompile(`href="/notes/Diary/[^"]*"[^>]*>\s*<?[^>]*>?(第\d+課)`).FindAllStringSubmatch(rail, -1) {
		rows = append(rows, m[1])
	}
	if len(rows) > 30 || !strings.Contains(strings.Join(rows, " "), "第8課 第9課 第10課") {
		t.Errorf("the rail lists %v, want part of the folder in reading order around 第9課", rows)
	}
	holds(t, "the rail", rail, `href="/folders/Diary"`, "data-rail-trimmed=", "data-filter-partial")
}

// A note related in several ways stands once, under the strongest, and the
// course's own steps are not repeated for linking here.
func TestTheEndOfANoteListsEachRelatedNoteOnce(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"Maps/path.md": "---\ntype: study-path\n---\n# Path\n\n## Part {sequence=primary}\n\n- [[One]]\n- [[Two]]\n",
		"One.md":       "---\ntype: lesson\nlang: en\nbased_on: \"[[Book]]\"\nprerequisites: [\"[[Book]]\", \"[[Basics]]\"]\n---\nSee [[Book]].\n",
		"One zh.md":    "---\nlang: zh-Hant\n---\n[[One]]\n",
		"Two.md":       "---\ntype: lesson\n---\n[[One]]\n",
		"Book.md":      "[[One]]\n", "Basics.md": "words\n", "Claim.md": "---\nbased_on: \"[[One]]\"\n---\n[[One]]\n", "Diary.md": "[[One]]\n",
	}), rules(t))
	var got []string
	for _, m := range regexp.MustCompile(`<ul class="y-related__list" role="list" aria-label="([^"]*)"|class="y-related__name" href="/notes/([^"]*)"|class="y-related__(beside)"`).FindAllStringSubmatch(page(t, h, "/notes/One.md"), -1) {
		got = append(got, m[1]+m[2]+m[3])
	}
	want := []string{"出自", "Book.md", "先備知識", "Basics.md", "出自這篇", "Claim.md", "連到這篇", "Diary.md", "One%20zh.md"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the end of the note lists (-want +got):\n%s", diff)
	}
	lacks(t, "a note nothing relates to", page(t, h, "/notes/Diary.md"), "y-related")
}

func TestWhatIsNotThereAnswersAsAPageAndMissingBytesDoNot(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{"微積分/極限.md": "words\n", "Folder.md/in.md": "words\n"}), nil)
	for target, isPage := range map[string]bool{
		"/notes/沒寫過.md": true, "/notes/微積分": true, "/notes/Folder.md": true, "/folders/none": true, "/folders/..%2f": true, "/wat": true,
		"/raw/沒寫過.md": false,
	} {
		got := serve(t, h, target)
		body := got.Body.String()
		if gotPage := strings.Contains(body, `href="/search"`); got.Code != http.StatusNotFound || gotPage != isPage || strings.Contains(body, "404 page not found") {
			t.Errorf("GET %s = %d, a page with a way on = %v; want 404, %v", target, got.Code, gotPage, isPage)
		}
	}
}
