package snapshot

import (
	"errors"
	"testing"

	"github.com/koopa0/yomihon/internal/schema"
)

// Courses rest on the rules file; the list of notes does not.
func TestRulesThatCannotBeUsedCloseTheCoursesAndSayWhy(t *testing.T) {
	t.Parallel()
	notes := map[string]string{"Maps/P.md": "---\ntype: study-path\n---\n## A {sequence=primary}\n- [[L]]\n", "Writing/L.md": "---\ntype: lesson\n---\nwords\n"}
	usable, rejected := shared(t), shared(t, `["System/templates"]`, `["."]`)
	unreadable := schema.Unreadable(errors.New("toml: line 42"))
	for _, tt := range []struct {
		name     string
		contract func(root string) *schema.Contract
		now      *schema.Governance // what the rules file says now, where it is no longer what it said
		closed   bool
	}{
		{name: "usable rules", contract: usable},
		{name: "rules that cannot be read now", contract: usable, now: &unreadable, closed: true},
		{name: "rules that cannot tell a template", contract: rejected, closed: true},
		{name: "no rules"},
	} {
		h := open(t, notes, tt.contract)
		now := h.contract.Governance()
		if tt.now != nil {
			now = *tt.now
		}
		got := h.Current().Capture().Shell("folder", schema.CaptureAuthority(h.contract, now))
		closure := got.Nav.ArtifactClosure()
		if governed := tt.contract != nil; closure.Closed() != tt.closed || (closure.Claim().Diagnostic() != "") != tt.closed || got.Governed != governed {
			t.Errorf("%s: closed = %t (%q), governed = %t; want %t with a reason, %t", tt.name, closure.Closed(), closure.Claim().Diagnostic(), got.Governed, tt.closed, governed)
		}
		if courses := len(got.Nav.Paths()); tt.closed && courses != 0 || tt.name == "usable rules" && courses != 1 {
			t.Errorf("%s: %d courses are listed", tt.name, courses)
		}
		if len(got.Nav.KnowledgeNotes()) == 0 {
			t.Errorf("%s: no note is listed", tt.name)
		}
		// One of them could be a template, which is no writing of the reader's.
		if untold := tt.name == "rules that cannot tell a template"; (len(h.Current().NotesOfType("lesson")) == 0) != untold {
			t.Errorf("%s: the notes of a type are listed: %t", tt.name, untold)
		}
	}
}

func TestAFolderIsNamedByItsReadmeElseByItself(t *testing.T) {
	t.Parallel()
	for readme, want := range map[string]string{
		"Intro.\n\n# First\n\n# Second\n":           "First",
		"---\ntitle: Field Notes\n---\nWords.\n":    "Field Notes",
		"---\ntitle: Field Notes\n---\n# Heading\n": "Heading",
		"```\n# not a title\n```\n":                 "folder",
	} {
		if got := open(t, map[string]string{"README.md": readme}, nil).Current().VaultTitle("folder"); got != want {
			t.Errorf("a folder whose README is %q is named %q, want %q", readme, got, want)
		}
	}
	if got := open(t, map[string]string{"Notes/README.md": "# Deep\n"}, nil).Current().VaultTitle("folder"); got != "folder" {
		t.Errorf("a README below the top names the folder %q", got)
	}
}
