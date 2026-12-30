package pages

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/sequence"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

// courseOf is the course a folder draws from this body, beside a handful of
// lessons it can name.
func courseOf(t *testing.T, body string) *nav.Course {
	t.Helper()
	course := modelOf(t, map[string]string{
		coursePath:                     "---\ntype: study-path\n---\n" + body,
		"Writing/Slices.md":            lesson("Slices", "lang: ja\n"),
		"Writing/Arrays.md":            lesson("Arrays", "draft: true\n"),
		"Writing/GC.md":                lesson("GC", ""),
		"Writing/Tuning.md":            lesson("Tuning", ""),
		"Writing/Routine.md":           lesson("Routine", ""),
		"System/templates/Template.md": lesson("Template", ""),
	}).Path(coursePath)
	if course == nil {
		t.Fatal("the folder holds no course")
	}
	return course
}

func drawCourse(t *testing.T, view *PathView) string {
	t.Helper()
	return draw(t, Syllabus(*view, layouts.Chrome{Lang: wording.En}))
}

const fullCourse = "## Data {sequence=primary}\n\n### Text {sequence=primary}\n\n- [[Slices|My slices]] (first of all)\n- [[Arrays]]\n\n" +
	"## Memory {sequence=primary}\n\n- [[GC]]\n\t- Optional {sequence=local}\n\t\t- [[Tuning]]\n- [[Template]]\n- [[Unwritten]]\n\n" +
	"## Daily {sequence=none}\n\n- [[Routine]]\n"

func TestACourseIsDrawnAsTheListItsAuthorWrote(t *testing.T) {
	t.Parallel()
	entry := func(name string, number int) PathEntryView {
		return PathEntryView{Name: name, RelPath: "Writing/" + name + ".md", Href: "/notes/Writing/" + name + ".md", Number: number}
	}
	slicesRow, arrays, gc, tuning, routine := entry("Slices", 1), entry("Arrays", 2), entry("GC", 3), entry("Tuning", 1), entry("Routine", 0)
	slicesRow.Name, slicesRow.Language, slicesRow.Gloss, slicesRow.GlossLanguage = "My slices", "ja", "(first of all)", "en"
	slicesRow.Finished, arrays.Draft, arrays.Kept, gc.Here = true, true, true, true
	gc.Branches = []PathBranchView{{Heading: "Optional", Depth: 1, Local: true, Items: []PathItemView{{Entry: &tuning}}}}
	want := PathView{
		Title: "Go path", RelPath: coursePath, GuideHref: "/notes/Maps/Go%20path.md", ListenHref: "/listen/Maps/Go%20path.md", OpeningLanguage: "en",
		Entries: 5, Branched: 1, Drafts: 1,
		Action: CourseAction{Href: "/notes/Writing/Arrays.md?at=4", Continuing: true, Lesson: "Arrays"},
		Branches: []PathBranchView{
			{Anchor: "part-1", Ordinal: "I", Num: 1, Heading: "Data", Items: []PathItemView{{Branch: &PathBranchView{Heading: "Text", Depth: 1, Items: []PathItemView{{Entry: &slicesRow}, {Entry: &arrays}}}}}},
			{Anchor: "part-2", Ordinal: "II", Num: 2, Heading: "Memory", Items: []PathItemView{{Entry: &gc}, {Entry: &PathEntryView{Name: "Template", Kind: nav.EntryNonInstance, Number: 4, GlossLanguage: "en"}}, {Entry: &PathEntryView{Name: "Unwritten", Kind: nav.EntryUnresolved, Number: 5, GlossLanguage: "en"}}}},
		},
		Appendix: []PathBranchView{{Heading: "Daily", Items: []PathItemView{{Entry: &routine}}}},
	}
	for _, row := range []*PathEntryView{&arrays, &gc, &tuning, &routine} {
		row.GlossLanguage = "en"
	}
	got := BuildPathView(courseOf(t, fullCourse), &CourseCover{
		OpeningLanguage: "en", Listenable: true, Here: "Writing/GC.md", Finished: map[string]bool{"Writing/Slices.md": true},
		KeptNote: "Writing/Arrays.md", KeptHref: "/notes/Writing/Arrays.md?at=4",
	})
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(PathView{}), cmp.FilterPath(func(p cmp.Path) bool { return p.String() == "Sidebar" }, cmp.Ignore())); diff != "" {
		t.Errorf("BuildPathView() (-want +got):\n%s", diff)
	}

	// Numbers run through the parts, a side branch stays inside the lesson it
	// hangs from, and a row nobody can open is no link.
	page := drawCourse(t, &got)
	inOrder(t, page, `<h1 class="y-title">Go path</h1>`, `data-course-action="continue"`, `href="/notes/Writing/Arrays.md?at=4"`, `href="/listen/Maps/Go%20path.md"`,
		`<h2 class="y-part" id="part-1">`, `<h3 class="y-module__label">`,
		`<ol class="y-lessons" aria-label="Main line">`, `<li value="1"><a class="y-lesson" href="/notes/Writing/Slices.md"`, `lang="ja">My slices<`, `lang="en">(first of all)<`,
		`<li value="2">`, `id="part-2"`, `<li value="3"><a class="y-lesson y-lesson--here" href="/notes/Writing/GC.md" aria-current="location">`,
		`<ol class="y-lessons" aria-label="`+wording.BranchPrefix.In(wording.En)+`Optional">`, `<li value="1"><a class="y-lesson" href="/notes/Writing/Tuning.md"`, `</ol></div></li>`,
		`<li value="4"><span class="y-lesson y-lesson--broken" data-resolution="non-instance"`, `<li value="5"><span class="y-lesson y-lesson--broken" data-resolution="unresolved"`,
		`Daily`, `<a class="y-ref" href="/notes/Writing/Routine.md"`, `href="/notes/Maps/Go%20path.md"`)
}

// Where the course opens: the place that was kept if it is one of its lessons,
// else the first lesson of the main line that can be read.
func TestACourseOpensWhereItCan(t *testing.T) {
	t.Parallel()
	const aside = "## A {sequence=primary}\n\n- [[Unwritten]]\n\t- Side {sequence=local}\n\t\t- [[Tuning]]\n"
	for name, tt := range map[string]struct {
		body  string
		cover CourseCover
		want  CourseAction
	}{
		"kept elsewhere":                        {fullCourse, CourseCover{KeptNote: "Writing/Other.md", KeptHref: "/x"}, CourseAction{Href: "/notes/Writing/Slices.md"}},
		"kept in a side branch":                 {fullCourse, CourseCover{KeptNote: "Writing/Tuning.md", KeptHref: "/x"}, CourseAction{Href: "/x", Continuing: true, Lesson: "Tuning"}},
		"a side branch does not begin a course": {aside, CourseCover{}, CourseAction{}},
		"first row unwritten":                   {aside + "- [[GC]]\n", CourseCover{}, CourseAction{Href: "/notes/Writing/GC.md"}},
	} {
		if got := BuildPathView(courseOf(t, tt.body), &tt.cover).Action; got != tt.want {
			t.Errorf("%s: Action = %+v, want %+v", name, got, tt.want)
		}
	}
}

// A branch the grammar refuses is not drawn, and does not cut the list it
// stands in or change what the rows after it are numbered.
func TestARefusedBranchLeavesTheRestOfTheCourseWhole(t *testing.T) {
	t.Parallel()
	view := BuildPathView(courseOf(t, "## Main {sequence=primary}\n\n- [[Slices]]\n\t- Side {sequence=local}\n\t\t- [[Tuning]]\n\t\t\t- Deeper {sequence=primary}\n\t\t\t\t- [[GC]]\n\t\t- [[Arrays]]\n"), &CourseCover{})
	if view.Entries != 1 || view.Branched != 2 {
		t.Errorf("the course counts %d lessons and %d beside them, want 1 and 2", view.Entries, view.Branched)
	}
	page := drawCourse(t, &view)
	lacks(t, page, "Deeper", "/notes/Writing/GC.md")
	contains(t, page, `<li value="2"><a class="y-lesson" href="/notes/Writing/Arrays.md"`)
	if got := strings.Count(page, "<ol "); got != 2 {
		t.Errorf("the page draws %d lists, want the main line and one side branch", got)
	}
}

// A page with no course says whether its author wrote no marker or wrote one
// that could not be read.
func TestACourseWithNothingInItSaysWhy(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]wording.Phrase{
		"## Part\n\n- [[Slices]]\n":                   wording.NoCourseIntro,
		"## Part {sequence=primry}\n\n- [[Slices]]\n": wording.NoCourseMarkerFaultIntro,
	} {
		view := BuildPathView(courseOf(t, body), &CourseCover{})
		page := drawCourse(t, &view)
		contains(t, page, strings.SplitN(want.In(wording.En), "'", 2)[0])
		lacks(t, page, "y-cover__ways", "y-cover__note")
	}
	for _, rule := range sequence.Rules() {
		if markerVerdictFor(rule) == markerUnknownRule {
			t.Errorf("%s is a rule the page has no explanation for", rule)
		}
	}
}

func TestPartsAreNumberedInTheReadersScript(t *testing.T) {
	t.Parallel()
	for n, want := range map[int][2]string{1: {"I", "一"}, 4: {"IV", "四"}, 10: {"X", "十"}, 19: {"XIX", "十九"}, 20: {"XX", "二十"}, 42: {"XLII", "四十二"}, 100: {"C", "100"}} {
		if got := [2]string{partNumeral(n, wording.En), partNumeral(n, wording.ZhHant)}; got != want {
			t.Errorf("part %d is %q, want %q", n, got, want)
		}
	}
}

// footModel has a note two courses teach, a course with side branches of one
// lesson, of two, and at its end, and a course of a single lesson.
func footModel(t *testing.T) *nav.Model {
	t.Helper()
	files := map[string]string{
		"Maps/Course.md": "---\ntype: study-path\n---\n## Main {sequence=primary}\n\n- [[C1]]\n- [[C2]]\n\t- One {sequence=local}\n\t\t- [[X1]]\n\t- Two {sequence=local}\n\t\t- [[S1]]\n\t\t- [[S2]]\n- [[C3]]\n\t- End {sequence=local}\n\t\t- [[E1]]\n",
		"Maps/Second.md": "---\ntype: study-path\n---\n## Main {sequence=primary}\n\n- [[C1]]\n",
		"Maps/Solo.md":   "---\ntype: study-path\n---\n## Main {sequence=primary}\n\n- [[Only]]\n",
		"L/Note.md":      "body\n",
	}
	for _, name := range []string{"C1", "C2", "C3", "E1", "Only", "S1", "S2", "X1"} {
		files["L/"+name+".md"] = lesson(name, "")
	}
	return modelOf(t, files)
}

// The way on from a note is the course's where one course teaches it, and the
// folder's everywhere else. A side branch says how to leave it.
func TestTheWayOnFromANote(t *testing.T) {
	t.Parallel()
	model := footModel(t)
	for name, want := range map[string]struct {
		prev, next, back, onward, asides string
		course, contents                 bool
	}{
		"C1":   {next: "C2"}, // Two courses teach it: the folder's order.
		"C2":   {course: true, prev: "C1", next: "C3", asides: "X1 S1"},
		"X1":   {course: true, back: "C2", onward: "C3"},
		"S1":   {course: true, next: "S2", back: "C2"},
		"S2":   {course: true, prev: "S1", onward: "C3"},
		"C3":   {course: true, prev: "C2", asides: "E1"},
		"E1":   {course: true, back: "C3", contents: true},
		"Only": {course: true},
		"Note": {prev: "E1", next: "Only"},
	} {
		rail := NewNoteSidebar(nav.Shell{Nav: model}, "L/"+name+".md", "")
		got := FooterSequence(&rail, wording.En)
		var asides []string
		for _, aside := range got.Asides {
			asides = append(asides, aside.Name)
		}
		have := want
		have.prev, have.next, have.back, have.onward = got.Prev.Name, got.Next.Name, got.Back.Name, got.Onward.Name
		have.asides, have.course, have.contents = strings.Join(asides, " "), got.Course, got.ToContents
		if have != want {
			t.Errorf("the way on from %s is %+v, want %+v", name, have, want)
		}
		if got.Course == (got.Label == wording.FolderAdjacency.In(wording.En)) || got.Course == (got.Path.RelPath == "") {
			t.Errorf("the way on from %s is named %q for %q", name, got.Label, got.Path.RelPath)
		}
	}
}
