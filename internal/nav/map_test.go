package nav

import (
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/vault"
)

// resolver knows notes by path alone, as the snapshot's resolver does.
func resolver(paths ...string) *graph.Index {
	notes := make([]graph.NoteInput, 0, len(paths))
	for _, p := range paths {
		notes = append(notes, graph.NoteInput{RelPath: p})
	}
	return graph.BuildFromNotes(notes, nil)
}

// TestAMapIsTheNotesUnderItsHeadings reads one map. A branch holds the notes
// its heading's section links to, wherever in the text the link stands; one with
// nothing under it leaves the tree and is named among the empty ones.
func TestAMapIsTheNotesUnderItsHeadings(t *testing.T) {
	t.Parallel()

	body := `# The map

[[A]] before any branch opens belongs to none.

## data | Data and hardware | 資料

Prose naming [[B]], then a row and a table:

1. [[Ghost]], [[Dup]] and [[Card]] lead nowhere a reader can go.

| work |
| --- |
| [[C\|The C book]] |

### low | Low

- [ ] a task naming [[A]]

%%
## Hidden
[[B]]
%%

[[C]] is still under Low.

Under [[D]]
-----------

#### 

> [[B]]

## Waiting | |

Nothing [[Ghost]] yet.

### Inner
`
	got := parseMap(&vault.Note{RelPath: "Maps/M.md", Domain: "golang", Frontmatter: map[string]any{"type": "moc"}, Body: body},
		resolver("A.md", "B.md", "C.md", "D.md", "x/Dup.md", "y/Dup.md", "System/templates/Card.md"),
		map[string]noteFacts{"B.md": {draft: true}}, testContract(t).ArtifactPolicy())

	entry := func(name string) MapEntry { return MapEntry{Name: name, Target: name, RelPath: name + ".md"} }
	draft := entry("B")
	draft.Draft = true
	want := Map{
		Title: "The map", RelPath: "Maps/M.md", Domain: "golang", Type: "moc",
		Branches: []Branch{
			{
				Heading: "Data and hardware", Level: 2,
				Entries:     []MapEntry{draft, {Name: "The C book", Target: "C", RelPath: "C.md"}},
				Subbranches: []Branch{{Heading: "Low", Level: 3, Entries: []MapEntry{entry("A"), entry("C")}}},
			},
			{
				Heading: "Under [[D]]", Level: 2,
				Entries:     []MapEntry{entry("D")},
				Subbranches: []Branch{{Level: 4, Entries: []MapEntry{draft}}},
			},
		},
		Empty: []EmptyBranch{{Heading: "Waiting | |", Level: 2}, {Heading: "Inner", Level: 3}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("parseMap (-want +got):\n%s", diff)
	}
}

func FuzzParseMap(f *testing.F) {
	for _, seed := range []string{
		"## part | Part | 部分\n- [[A]]",
		"## One\n### Two\n* [[深い|Lesson 1]]\n###not-a-heading\n",
		"## Fence\n```\n- [[A]]\n```\n%%\n## x\n",
		"## Table\n| col |\n| --- |\n| [[A\\|shown]] |\n[[A]]\n===\n",
		"## Controls\x00\n- [[目標\u0085名]] [[Dup]] [[Card]] [[None]]",
	} {
		f.Add(seed)
	}
	idx := resolver("A.md", "深い.md", "x/Dup.md", "y/Dup.md", "System/templates/Card.md")
	policy := testContract(f).ArtifactPolicy()
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 32<<10 {
			return
		}
		var walk func(branches []Branch, above int)
		walk = func(branches []Branch, above int) {
			for _, b := range branches {
				if b.Level <= above {
					t.Fatalf("branch %q of level %d sits beneath level %d", b.Heading, b.Level, above)
				}
				if len(b.Entries)+len(b.Subbranches) == 0 {
					t.Fatalf("branch %q was kept with nothing under it", b.Heading)
				}
				if slices.ContainsFunc(b.Entries, func(e MapEntry) bool { return e.Kind != EntryResolved || e.RelPath == "" }) {
					t.Fatalf("branch %q keeps a row that leads nowhere: %+v", b.Heading, b.Entries)
				}
				walk(b.Subbranches, b.Level)
			}
		}
		walk(parseMap(&vault.Note{RelPath: "Maps/M.md", Body: body}, idx, nil, policy).Branches, 1)
	})
}

// TestMapsAndPlacements holds the shelf of maps in domain, title and reading
// order, and where each one places a note.
func TestMapsAndPlacements(t *testing.T) {
	t.Parallel()

	const front = "---\ntype: moc\n---\n"
	f := folder{
		files: map[string]string{
			"Concepts/A.md":         "",
			"Maps/Untitled 2.md":    front + "# Shelf\n",
			"Maps/TODO.md":          front + "# Shelf\n",
			"Maps/index.md":         front + "# Shelf\n",
			"Maps/a-zeta.md":        "---\ntype: source-map\n---\n# Zeta\n## One\n### Low\n- [[A]]\n## Two\n- [[A]] [[Ghost]]\n",
			"Maps/a-last.md":        front + "# Alpha\n",
			"Maps/course.md":        "---\ntype: study-path\n---\n## Part\n### Main {sequence=primary}\n- [[A]]\n",
			"System/templates/m.md": front + "## One\n- [[A]]\n",
		},
		domains: map[string]string{"Maps/a-last.md": "japanese"},
	}
	m := f.model(t)
	want := []string{"Maps/index.md", "Maps/TODO.md", "Maps/Untitled 2.md", "Maps/a-zeta.md", "Maps/a-last.md"}
	if diff := cmp.Diff(want, relPaths(m.Maps(), func(m Map) string { return m.RelPath })); diff != "" {
		t.Errorf("Maps (-want +got):\n%s", diff)
	}
	wantPlacements := []Placement{
		{MapRelPath: "Maps/course.md", Headings: []string{"Part", "Main"}},
		{MapRelPath: "Maps/a-zeta.md", Headings: []string{"One", "Low"}},
		{MapRelPath: "Maps/a-zeta.md", Headings: []string{"Two"}},
	}
	if diff := cmp.Diff(wantPlacements, m.Placements("Concepts/A.md")); diff != "" {
		t.Errorf("Placements (-want +got):\n%s", diff)
	}
	if !m.IsMap("Maps/index.md") || m.IsMap("Maps/course.md") || !m.IsPath("Maps/course.md") || m.IsPath("Maps/index.md") {
		t.Error("a map and a course are taken for each other")
	}
	if m.Map("Maps/course.md") != nil || m.Path("Maps/index.md") != nil {
		t.Error("a note was found as what it is not")
	}
}
