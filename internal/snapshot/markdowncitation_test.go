package snapshot

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/nav"
)

// A folder written for a code host links its notes by path. Such a link is a
// citation of the note it opens, and one no file is at is a broken link.
func TestAMarkdownLinkToANoteIsACitation(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeNote(t, root, "lab/README.md", "# Home lab\n\n[Backups](./backups.md), [network](net%20work.md), [again](backups.md)\n")
	writeNote(t, root, "lab/backups.md", "[Home lab][lab] and [[net work]]\n\n[lab]: README.md\n")
	writeNote(t, root, "lab/net work.md", "[restore](backups.md#restore-test) and [here](#here)\n")
	writeNote(t, root, "work/Indexes.md", "[gone](../nowhere.md), [gone](../nowhere.md#part), [outside](../../else.md), [hidden](.git/x.md), "+
		"[a page](https://example.com/a.md), [a file](gone.pdf), `[quoted](quoted.md)`\n\n<!-- [taken back](taken.md) -->\n\n[here](Indexes.md)\n")
	store, _ := newTestStore(t, root, nil)
	view := store.Current()

	ref := func(name, relPath string) nav.NoteRef { return nav.NoteRef{Name: name, RelPath: relPath} }
	lab, backups, network := ref("Home lab", "lab/README.md"), ref("backups", "lab/backups.md"), ref("net work", "lab/net work.md")
	for relPath, want := range map[string][]nav.NoteRef{
		"lab/README.md":   {backups},
		"lab/backups.md":  {lab, network},
		"lab/net work.md": {backups, lab},
		"work/Indexes.md": nil,
	} {
		if diff := cmp.Diff(want, view.CitedBy(relPath)); diff != "" {
			t.Errorf("the notes citing %s (-want +got):\n%s", relPath, diff)
		}
	}
	indexes := ref("Indexes", "work/Indexes.md")
	health := view.Health()
	if diff := cmp.Diff([]HealthIslandGroup{{Dir: "work", Notes: []nav.NoteRef{indexes}}}, health.Islands); diff != "" {
		t.Errorf("the notes nothing links to (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]HealthLink{{From: indexes, Target: "../nowhere.md"}}, health.Unwritten); diff != "" {
		t.Errorf("the links to nothing (-want +got):\n%s", diff)
	}
}
