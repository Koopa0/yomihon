package nav

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/sequence"
	"github.com/koopa0/yomihon/internal/vault"
)

// readCourse builds one course whose lessons are the named notes in Writing.
func readCourse(t *testing.T, rel, body string, facts map[string]noteFacts, lessons ...string) Course {
	t.Helper()
	paths := []string{"System/templates/Card.md", "x/Dup.md", "y/Dup.md"}
	for _, name := range lessons {
		paths = append(paths, "Writing/"+name+".md")
	}
	note := &vault.Note{RelPath: rel, Frontmatter: map[string]any{"type": "study-path"}, Body: body, BodyLine: 1}
	return buildPath(note, resolver(paths...), facts, testContract(t).ArtifactPolicy())
}

// outline prints a course as its contents page lists it: a branch by its role
// and count, in brackets when no surface draws it, and a row by its number, with
// a star when it is one of the course's lessons.
func outline(groups []*PathGroup, indent string) string {
	var out strings.Builder
	for _, g := range groups {
		name := g.Name
		if !g.Drawn() {
			name = "(" + name + ")"
		}
		fmt.Fprintf(&out, "%s%s %v %d\n", indent, name, g.Role, g.Planned)
		for _, item := range g.Items {
			if item.Group != nil {
				out.WriteString(outline([]*PathGroup{item.Group}, indent+"  "))
				continue
			}
			e := item.Entry
			row := append([]string{e.Kind.String()}, e.Candidates...)
			if g.Teaches(e) {
				row = append(row, "*")
			}
			fmt.Fprintf(&out, "%s  %d %s: %s\n", indent, e.Number, e.Name, strings.Join(row, " "))
		}
	}
	return out.String()
}

// TestACourseIsReadAsDeclared holds one course with a branch of every kind.
// Only what is declared part of the course counts, is numbered, is taught and is
// walked: the main line runs on through its parts, a side branch keeps its own
// line, and a lesson planned and not written keeps its place in both.
func TestACourseIsReadAsDeclared(t *testing.T) {
	t.Parallel()

	const body = `# The course
## part | Part | 部
### A {sequence=primary}
- [[L1]]
- [[L2]] what it is about
	- side {sequence=local}
		- [[S1]]
			- deep {sequence=primary}
				- [[X1]]
		- [[Nobody wrote this]]
### B {sequence=primary}
- [[L3 unwritten]]
- [[Dup]]
- [[Card]]
- see [[L1]]
- [[L4]]
## Daily {sequence=none}
- [[R1]]
### Inside {sequence=primary}
- [[R2]]
## Undeclared
- [[U1]]
## Broken {sequence=primary} {sequence=local}
- [[V1]]
## Elective {sequence=local}
- [[E1]]
### Further {sequence=local}
- [[E2]]
`
	facts := map[string]noteFacts{}
	for _, name := range []string{"L4", "S1", "X1", "R1", "R2", "U1", "V1"} {
		facts["Writing/"+name+".md"] = noteFacts{draft: true}
	}
	course := readCourse(t, "Maps/C.md", body, facts, "L1", "L2", "L4", "S1", "X1", "R1", "R2", "U1", "V1", "E1", "E2")

	const want = `Part structural 6
  A primary 2
    1 L1: resolved *
    2 L2: resolved *
    side local 2
      1 S1: resolved *
      (deep) primary 0
        0 X1: resolved
      2 Nobody wrote this: unresolved *
  B primary 4
    3 L3 unwritten: unresolved *
    4 Dup: ambiguous x/Dup.md y/Dup.md *
    5 Card: non-instance *
    0 L1: resolved
    6 L4: resolved *
(Daily) none 0
  0 R1: resolved
  (Inside) primary 0
    0 R2: resolved
(Undeclared) unclassified 0
  0 U1: resolved
(Broken {sequence=primary} {sequence=local}) unclassified 0
  0 V1: resolved
Elective local 1
  1 E1: resolved *
  Further local 1
    0 E2: resolved *
`
	if diff := cmp.Diff(want, outline(course.Groups, "")); diff != "" {
		t.Errorf("the course (-want +got):\n%s", diff)
	}
	if course.Title != "The course" || course.Type != "study-path" {
		t.Errorf("course = %q of type %q", course.Title, course.Type)
	}
	if course.Planned != 6 || course.Branched != 4 || course.Drafts != 1 {
		t.Errorf("planned %d, on side branches %d, drafts %d, want 6, 4 and 1: L4 is the main line's one draft", course.Planned, course.Branched, course.Drafts)
	}
	if got := course.Groups[0].Items[0].Group.Items[1].Entry.Gloss; got != "what it is about" {
		t.Errorf("gloss = %q", got)
	}
	// A page tells an empty course from one it could not read by these.
	if !slices.ContainsFunc(course.Diagnostics, func(d sequence.Diagnostic) bool { return d.Rule == sequence.RuleRoleMissing }) {
		t.Errorf("diagnostics = %v, want the branch nobody declared", course.Diagnostics)
	}

	placed := map[string][]Placement{}
	pathPlacements(placed, &course)
	if diff := cmp.Diff([]string{"Writing/E1.md", "Writing/E2.md", "Writing/L1.md", "Writing/L2.md", "Writing/L4.md", "Writing/S1.md"}, slices.Sorted(maps.Keys(placed))); diff != "" {
		t.Errorf("notes the course places (-want +got):\n%s", diff)
	}
}

// TestARowIsNamedByAliasThenTitleThenLinkText holds the one rule courses and
// maps share. A link to a heading or block keeps its text, so two rows to one
// note name two places.
func TestARowIsNamedByAliasThenTitleThenLinkText(t *testing.T) {
	t.Parallel()

	rows := []struct{ link, want string }{
		{"titled|My words", "My words"},
		{"titled|titled", "titled"},
		{"titled|", "Its title"},
		{"titled", "Its title"},
		{"titled#Part A", "titled#Part A"},
		{"titled#^block-b", "titled#^block-b"},
		{"Writing/untitled", "Writing/untitled"},
		{"Writing/untitled|", "Writing/untitled"},
	}
	lines := []string{"## Lessons {sequence=primary}"}
	var want []string
	for _, row := range rows {
		lines = append(lines, "- [["+row.link+"]]")
		want = append(want, row.want)
	}
	body := strings.Join(lines, "\n")
	facts := map[string]noteFacts{"Writing/titled.md": {title: "Its title", language: "ja"}}

	course := readCourse(t, "Maps/C.md", body, facts, "titled", "untitled")
	names := relPaths(course.Groups[0].Items, func(i PathItem) string { return i.Entry.Name })
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("course rows (-want +got):\n%s", diff)
	}
	branch := parseMap(&vault.Note{RelPath: "Maps/M.md", Body: body}, resolver("Writing/titled.md", "Writing/untitled.md"), facts, testContract(t).ArtifactPolicy()).Branches[0]
	names = relPaths(branch.Entries, func(e MapEntry) string { return e.Name })
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("map rows (-want +got):\n%s", diff)
	}
	if course.Groups[0].Items[0].Entry.Language != "ja" || branch.Entries[0].Language != "ja" {
		t.Error("a row lost the language its note declares")
	}
}

// walked is a course with a side branch hung from every kind of row.
const walked = `## One {sequence=primary}
- [[G1]]
- [[G2]]
	- a {sequence=local}
		- [[S1]]
		- [[S2]]
		- [[S3]]
	- b {sequence=local}
		- [[T1]]
- [[Nobody wrote this]]
	- c {sequence=local}
		- [[U1]]
- [[Card]]
- [[G3]]
- [[G3]]
	- d {sequence=local}
		- [[V1]]
### Rest {sequence=primary}
- [[G5]]
## Two
### Module {sequence=primary}
- [[G4]]
- [[Nor this]]
	- e {sequence=local}
		- [[W1]]
### Elective {sequence=local}
- [[X1]]
`

func lesson(name string) NoteRef {
	return NoteRef{Name: name, RelPath: "Writing/" + name + ".md"}
}

// TestPathNeighbors holds the step through a course: from lesson to lesson that
// can be opened, never onto a side branch nor off one, one answer per course.
func TestPathNeighbors(t *testing.T) {
	t.Parallel()

	first := readCourse(t, "Maps/first.md", walked, nil, "G1", "G2", "G3", "G4", "G5", "S1", "S2", "S3", "T1", "U1", "V1", "W1", "X1")
	second := readCourse(t, "Maps/second.md", "# Second\n## All {sequence=primary}\n- [[Z1]]\n- [[G1]]\n", nil, "Z1", "G1")
	m := &Model{paths: []Course{first, second}}

	type step struct{ course, prev, next string }
	for name, want := range map[string][]step{
		"G1": {{"first", "", "G2"}, {"Second", "Z1", ""}},
		"G2": {{"first", "G1", "G3"}},
		"S1": {{"first", "", "S2"}},
		"S3": {{"first", "S2", ""}},
		"T1": {{"first", "", ""}},
		"G4": {{"first", "G5", ""}},
		"no": nil,
	} {
		var got []step
		for _, n := range m.PathNeighbors("Writing/" + name + ".md") {
			got = append(got, step{n.PathTitle, n.Prev.Name, n.Next.Name})
		}
		if diff := cmp.Diff(want, got, cmp.AllowUnexported(step{})); diff != "" {
			t.Errorf("steps from %s (-want +got):\n%s", name, diff)
		}
	}
}

// TestPathPlace holds what a lesson page says of where it is: its part, the
// branches hanging from it, and at a branch's two ends the way back and the way
// on, which pass over a lesson nobody wrote.
func TestPathPlace(t *testing.T) {
	t.Parallel()

	m := &Model{paths: []Course{readCourse(t, "Maps/C.md", walked, nil, "G1", "G2", "G3", "G4", "G5", "S1", "S2", "S3", "T1", "U1", "V1", "W1", "X1")}}
	for name, want := range map[string]Place{
		"G1": {Part: "One"},
		"G2": {Part: "One", Asides: []NoteRef{lesson("S1"), lesson("T1")}},
		"G3": {Part: "One", Asides: []NoteRef{lesson("V1")}},
		"G4": {Part: "Two"},
		"S1": {Part: "One", OnBranch: true, Back: lesson("G2")},
		"S2": {Part: "One", OnBranch: true},
		"S3": {Part: "One", OnBranch: true, Onward: lesson("G3")},
		"T1": {Part: "One", OnBranch: true, Back: lesson("G2"), Onward: lesson("G3")},
		"U1": {Part: "One", OnBranch: true, Onward: lesson("G3")},
		"V1": {Part: "One", OnBranch: true, Back: lesson("G3"), Onward: lesson("G5")},
		"W1": {Part: "Two", OnBranch: true, ToContents: true},
		"X1": {Part: "Two", OnBranch: true, ToContents: true},
	} {
		got, found := m.PathPlace("Writing/"+name+".md", "Maps/C.md")
		if diff := cmp.Diff(want, got); !found || diff != "" {
			t.Errorf("PathPlace(%s), found %t (-want +got):\n%s", name, found, diff)
		}
	}
	if _, found := m.PathPlace("Writing/none.md", "Maps/C.md"); found {
		t.Error("a note the course does not list has a place in it")
	}
	if _, found := m.PathPlace("Writing/G1.md", "Maps/none.md"); found {
		t.Error("a course that is not there placed a note")
	}
}

// TestTeachingPath holds which course a lesson opens beside: its only one, else
// the only one of the lesson's own domain, else none.
func TestTeachingPath(t *testing.T) {
	t.Parallel()

	const head = "---\ntype: study-path\n---\n## All {sequence=primary}\n"
	m := folder{
		files: map[string]string{
			"Concepts/shared.md": "", "Concepts/own.md": "", "Concepts/none.md": "",
			"Maps/go.md":     head + "- [[own]]\n- [[shared]]\n",
			"Maps/go two.md": head + "- [[shared]]\n",
			"Maps/jp.md":     head + "- [[shared]]\n",
		},
		domains: map[string]string{"Maps/go.md": "golang", "Maps/go two.md": "golang", "Maps/jp.md": "japanese"},
	}.model(t)
	for _, tt := range []struct{ note, domain, want string }{
		{"Maps/go.md", "japanese", "Maps/go.md"},
		{"Concepts/own.md", "japanese", "Maps/go.md"},
		{"Concepts/none.md", "golang", ""},
		{"Concepts/shared.md", "japanese", "Maps/jp.md"},
		{"Concepts/shared.md", "golang", ""},
		{"Concepts/shared.md", "meta", ""},
		{"Concepts/shared.md", "", ""},
	} {
		got := ""
		if course := m.TeachingPath(tt.note, tt.domain); course != nil {
			got = course.RelPath
		}
		if got != tt.want {
			t.Errorf("TeachingPath(%s, %q) = %q, want %q", tt.note, tt.domain, got, tt.want)
		}
	}
}
