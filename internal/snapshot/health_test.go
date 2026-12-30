package snapshot

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/nav"
)

// TestHealthSaysWhyALinkGoesNowhere holds each link to its own reason and so to
// its own repair: a name nothing has, a title that is no name, a name owed, and
// a name several notes have.
func TestHealthSaysWhyALinkGoesNowhere(t *testing.T) {
	t.Parallel()

	h := open(t, map[string]string{
		"C/10 nothing.md":          "[[none]], [[none|again]], ![[none.png]], ![](gone.png), [a](../gone.md), [b](../gone.md#x), [c](../../out.md), [d](.git/x.md), [e](Alpha)\n",
		"C/9 nothing.md":           "[[Many/Page]]\n",
		"C/owes.md":                "## Gaps\n\n- [[Owed here]]\n\n[[Owed there]]\n",
		"C/title.md":               "# Cites\n\n[[Shared]]\n",
		"M/ledger.md":              "## Gaps\n\n- Owed there\n",
		"A/quiet.md":               "# Shared\n",
		"B/quiet.md":               "# Shared\n",
		"A/cited.md":               "[[cited]], ![[shot.png]], [by path](../lab/a/out.txt)\n",
		"B/cited.md":               "",
		"A/Many/Page.md":           "",
		"B/Many/Page.md":           "",
		"img/shot.png":             "",
		"old/shot.png":             "",
		"lab/a/out.txt":            "",
		"lab/b/out.txt":            "",
		"System/templates/Card.md": "[[{{slot}}]]\n",
	}, shared(t, "[rules]\n", "[rules]\nplanned_gap_marks = [\"Gaps\"]\n")).Current().Health()

	nine, ten, title := ref("9 nothing", "C/9 nothing.md"), ref("10 nothing", "C/10 nothing.md"), ref("Cites", "C/title.md")
	wantUnwritten := []HealthLink{{nine, "Many/Page"}, {ten, "../gone.md"}, {ten, "none"}, {ten, "none.png"}}
	if diff := cmp.Diff(wantUnwritten, h.Unwritten); diff != "" {
		t.Errorf("Unwritten (-want +got):\n%s", diff)
	}
	wantTitles := []HealthTitleLink{{title, "Shared", ref("quiet", "A/quiet.md")}, {title, "Shared", ref("quiet", "B/quiet.md")}}
	if diff := cmp.Diff(wantTitles, h.TitleOnly); diff != "" {
		t.Errorf("TitleOnly (-want +got):\n%s", diff)
	}
	// Names nobody links by are left alone, however many files share one.
	wantCollisions := []HealthCollision{{"cited", []string{"A/cited.md", "B/cited.md"}}, {"shot.png", []string{"img/shot.png", "old/shot.png"}}}
	if diff := cmp.Diff(wantCollisions, h.Collisions); diff != "" {
		t.Errorf("Collisions (-want +got):\n%s", diff)
	}
}

// TestHealthIslands holds the notes nothing leads to, the fullest folder first:
// not a course, map or template, which lead elsewhere themselves, and not a note
// somebody cites by its title.
func TestHealthIslands(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"Sources/第10課.md": "", "Sources/第9課.md": "",
		"Writing/essay.md":         "see [[Known by title]]\n",
		"Writing/titled.md":        "# Known by title\n",
		"root.md":                  "# Root\n",
		"System/templates/Card.md": "",
		"Maps/Listed.md":           "",
	}
	for _, kind := range []string{"study-path", "moc", "topic-map", "MOC"} {
		files["Maps/a "+kind+".md"] = "---\ntype: \"" + kind + "\"\n---\n- [[Listed]]\n"
	}
	want := []HealthIslandGroup{
		{Dir: "Sources", Notes: []nav.NoteRef{ref("第9課", "Sources/第9課.md"), ref("第10課", "Sources/第10課.md")}},
		{Dir: "", Notes: []nav.NoteRef{ref("Root", "root.md")}},
		{Dir: "Maps", Notes: []nav.NoteRef{ref("a MOC", "Maps/a MOC.md")}},
		{Dir: "Writing", Notes: []nav.NoteRef{ref("essay", "Writing/essay.md")}},
	}
	if diff := cmp.Diff(want, open(t, files, shared(t)).Current().Health().Islands); diff != "" {
		t.Errorf("Islands (-want +got):\n%s", diff)
	}
}

// TestHealthCoverage holds what the maps leave out: a concept of the knowledge
// layer no map cites, and a heading with no note under it.
func TestHealthCoverage(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"Concepts/Mapped.md": concept, "Concepts/Drawn on.md": concept, "Concepts/Essay only.md": concept, "Concepts/Alone.md": concept,
		"Outside/X.md": concept, "System/templates/Card.md": concept,
		"Writing/Essay.md": "[[Essay only]]\n",
		"Maps/Go.md":       "---\ntype: moc\nbased_on: \"[[Drawn on]]\"\n---\n# Go\n\n## Held\n- [[Mapped]]\n\n## Waiting\n",
	}
	h := open(t, files, shared(t)).Current().Health()
	if diff := cmp.Diff([]nav.NoteRef{ref("Alone", "Concepts/Alone.md"), ref("Essay only", "Concepts/Essay only.md")}, h.UnmappedConcepts); diff != "" {
		t.Errorf("UnmappedConcepts (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]HealthEmptyBranch{{Map: ref("Go", "Maps/Go.md"), Heading: "Waiting", Level: 2}}, h.EmptyBranches); diff != "" {
		t.Errorf("EmptyBranches (-want +got):\n%s", diff)
	}
	if got := open(t, files, nil).Current().Health().UnmappedConcepts; got != nil {
		t.Errorf("a folder that names no concept type misses %v", got)
	}
}

// TestHealthSchemaFaults holds the rows to the folder's order and to the verdict
// the check gives on the same bytes.
func TestHealthSchemaFaults(t *testing.T) {
	t.Parallel()

	const faulty = "---\ntype: concept\ndraft: maybe\ncreated: 2026-06-01\nextra: 1\n---\n"
	h := open(t, map[string]string{
		"Concepts/10.md": faulty, "Concepts/9.md": "---\ntype: concept\ndraft: maybe\n---\n# Nine\n", "Concepts/broken.md": "---\ntype: [\n---\n",
		"Concepts/fine.md": "---\ntype: note\ncreated: 2026-06-01\n---\n",
	}, shared(t))
	gen := h.Current()
	found := judge.NewFrontmatterLinter(h.contract).Lint("Concepts/10.md", []byte(faulty))
	if diff := cmp.Diff(found, gen.SchemaFindings("Concepts/10.md")); len(found) < 2 || diff != "" {
		t.Errorf("SchemaFindings (-check +generation):\n%s", diff)
	}
	health := gen.Health()
	want := []HealthNoteFindings{
		{Note: ref("10", "Concepts/10.md"), Severity: judge.SeverityError},
		{Note: ref("Nine", "Concepts/9.md"), Severity: judge.SeverityError},
	}
	if diff := cmp.Diff(want, health.SchemaFaults, cmpopts.IgnoreFields(HealthNoteFindings{}, "Count")); diff != "" {
		t.Errorf("SchemaFaults (-want +got):\n%s", diff)
	}
	if len(health.SchemaFaults) == 2 && health.SchemaFaults[0].Count != len(found) {
		t.Errorf("the row counts %d findings, want %d", health.SchemaFaults[0].Count, len(found))
	}
	if got := health.FrontmatterUnreadable; len(got) != 1 || got[0].Note != ref("broken", "Concepts/broken.md") {
		t.Errorf("FrontmatterUnreadable = %+v, want the note whose block does not parse", got)
	}
}

// TestHealthIsEmptyOnlyWithNothingToRepair holds the page's word that a folder
// needs nothing: any one of these lists takes it back.
func TestHealthIsEmptyOnlyWithNothingToRepair(t *testing.T) {
	t.Parallel()

	if !new(Health).Empty() {
		t.Error("a folder with nothing to repair is not called healthy")
	}
	for i, h := range []Health{
		{NavigationFaults: make([]nav.CoreFault, 1)}, {Unwritten: make([]HealthLink, 1)}, {TitleOnly: make([]HealthTitleLink, 1)},
		{Islands: make([]HealthIslandGroup, 1)}, {Collisions: make([]HealthCollision, 1)},
	} {
		if h.Empty() {
			t.Errorf("case %d: a folder with something to repair is called healthy", i)
		}
	}
}
