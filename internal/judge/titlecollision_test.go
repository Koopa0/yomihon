package judge

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestTitleCollisionWithholdsBeforeCounting holds that the holders of a shared
// title are filtered before they are counted or named: a withheld holder is
// absent from every byte, and a title left with one describable holder is no
// collision.
func TestTitleCollisionWithholdsBeforeCounting(t *testing.T) {
	t.Parallel()
	out := runCheck(t, judgeFixtureRootWithPrivacy(t, "testdata/vault-titlecollision", "Private"))
	if bytes.Contains(out, []byte("Private/")) {
		t.Errorf("a withheld holder leaked into the report:\n%s", out)
	}
	members := map[string][]string{}
	for _, f := range decodeFindings(t, out) {
		if f.RuleID == "link.title_not_alias" && f.Target != nil {
			members[*f.Target] = f.CollisionMembers
		}
	}
	want := map[string][]string{
		"Shared Title": {"Notes/one.md", "Notes/two.md"},
		"Half Private": nil,
	}
	if diff := cmp.Diff(want, members); diff != "" {
		t.Errorf("link.title_not_alias members by target (-want +got):\n%s", diff)
	}
}

// A note with no heading of level one is read by the title its frontmatter
// writes, so the commands know it by that title too: a link written to it names
// the note, and exists answers that the name is taken.
func TestAFrontmatterTitleIsTheTitleTheCommandsKnow(t *testing.T) {
	t.Parallel()
	root := noteVault(t, map[string]string{
		"Notes/T.md": "---\ntype: note\ntitle: My Own Title\n---\nwords\n",
		"Notes/Q.md": "---\ntype: note\n---\n[[My Own Title]]\n",
	})
	finding := findFinding(t, decodeFindings(t, runCheck(t, root)), RuleLinkTitleNotAlias, "Notes/Q.md", "My Own Title")
	if !strings.Contains(finding.Evidence, "Notes/T.md") {
		t.Errorf("the finding's evidence is %q, want it to name Notes/T.md", finding.Evidence)
	}
	out, exit, err := existsBytes(t.Context(), &ExistsOptions{Root: root, Name: "My Own Title", Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"path":"Notes/T.md","field":"title","value":"My Own Title"}`; exit != 0 || !bytes.Contains(out, []byte(want)) {
		t.Errorf("exists = %s with exit %d, want %s with exit 0", out, exit, want)
	}
}
