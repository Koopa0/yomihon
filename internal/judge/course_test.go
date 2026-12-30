package judge

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// lessons is where the course and its lessons lie in the tables below.
const lessons = "Writing/lessons/golang/"

// TestCourses holds a course to the lessons beside it. A lesson is listed by the
// one link of an accepted row, on the main line or a side branch, and nowhere
// else; what a row names and nobody wrote is the course rule's to report, once,
// and every other link stays an ordinary one.
func TestCourses(t *testing.T) {
	t.Parallel()

	contract := contractText(t, nil, everyFolder, "checked = []", `domain_from = ["Concepts"]`, `domain_from = ["Writing/lessons"]`,
		"[types.study-path]", "[types.syllabus]", `required = ["type", "created"]`, `required = ["type"]`)
	const main = "## Main {sequence=primary}\n\n"
	for body, want := range map[string][]string{
		main + "- [[One]]\n- **[[Two]]** what it says\n":                                 nil,
		main + "- [[golang/One]]\n\t- side {sequence=local}\n\t\t- [[Two]]\n":            nil,
		"## Part\n\n### Module {sequence=primary}\n\n- [[One]]\n- [[Two]]\n- [[Gone]]\n": {"course.disk_mismatch Gone"},
		main + "- [[One]] ![[Two]]\n":                                                    {"course.disk_unlisted Two"},
		main + "- [[One]] ![[Gone]] [[#part]]\n":                                         {"course.disk_unlisted Two", "link.broken Gone"},
		main + "- ![[Gone]] [[One]]\n- [[Two]]\n":                                        {"course.disk_unlisted One", "course.entry_noncanonical", "link.broken Gone"},
		main + "- [[Gone]] and [[Two]]\n- [[Gone]]\n- [[One]]\n":                         {"course.disk_mismatch Gone", "course.disk_unlisted Two", "course.entry_multi_target", "link.broken Gone"},
		main + "Of [[Gone]] and [[Two]].\n\n- [[One]]\n- [[Gone]]\n":                     {"course.disk_mismatch Gone", "course.disk_unlisted Two", "link.broken Gone"},
		main + "- [[One]]\n\n## Aside {sequence=none}\n\n- [[Two]]\n":                    {"course.disk_unlisted Two"},
		main + "- [[One]]\n- [[Two]]\n- [[Shared/Twin]]\n":                               {"course.disk_mismatch Shared/Twin"},
		"## 缺口 {sequence=primary}\n\n- [[One]]\n- [[Two]]\n- [[Gone]]\n\n## Later {sequence=primary}\n\n- [[Gone too]]\n": {
			"course.disk_mismatch Gone (info)", "course.disk_mismatch Gone too",
		},
		// Planned in another note does not soften the course's own row.
		main + "- [[One]]\n- [[Two]]\n- [[Planned]]\n": {"course.disk_mismatch Planned"},
	} {
		root := folder{contract: contract, files: map[string]string{
			lessons + "Course.md": "---\ntype: syllabus\n---\n" + body,
			lessons + "One.md":    "---\ntype: lesson\nslug: one\n---\n",
			lessons + "Two.md":    "---\ntype: lesson\nslug: two\ndraft: false\n---\n",
			lessons + "Draft.md":  "---\ntype: lesson\nslug: draft\ndraft: true\n---\n",
			"Notes/Plan.md":       "## 缺口\n- Planned\n",
			"A/Shared/Twin.md":    "", "B/Shared/Twin.md": "",
		}}.write(t)
		got := said(findings(t, root), "course.", "link.")
		for i := range got {
			got[i] = strings.TrimSuffix(strings.ReplaceAll(got[i], lessons, ""), ".md")
		}
		if diff := cmp.Diff(want, got, sorted); diff != "" {
			t.Errorf("%s\n(-want +got):\n%s", body, diff)
		}
	}
}

// TestCoursesOfOneDomain holds a lesson to being listed by any course beside it,
// and to one finding, naming the first of them, when none lists it. A map lists
// nothing: its links are ordinary ones.
func TestCoursesOfOneDomain(t *testing.T) {
	t.Parallel()

	const course, lesson = "---\ntype: study-path\n---\n## Main {sequence=primary}\n\n- ", "---\ntype: lesson\nslug: a\n---\n"
	all := findings(t, folder{
		contract: contractText(t, nil, everyFolder, "checked = []", `domain_from = ["Concepts"]`, `domain_from = ["Writing/lessons"]`),
		files: map[string]string{
			lessons + "Path A.md": course + "[[One]]\n", lessons + "Path B.md": course + "[[Two]]\n",
			lessons + "One.md": lesson, lessons + "Two.md": lesson, lessons + "Left out.md": lesson,
			lessons + "Shelf.md": "---\ntype: topic-map\n---\n## Main {sequence=primary}\n\n- [[Left out]]\n- [[Gone]]\n",
		},
	}.write(t))
	if diff := cmp.Diff([]string{"course.disk_unlisted " + lessons + "Left out.md", "link.broken Gone"}, said(all, "course.", "link.")); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
	for _, f := range all {
		if f.RuleID == RuleCourseDiskUnlisted && *f.ResolvedTo != lessons+"Path A.md" {
			t.Errorf("the lesson is held against %q, want the first course", *f.ResolvedTo)
		}
	}
}
