package shell_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/shell"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/vault"
)

func project(t *testing.T, notes map[string]string, contract *schema.Contract, governance, now schema.Governance) nav.Shell {
	t.Helper()
	root := t.TempDir()
	for rel, content := range notes {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := source.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	store, err := snapshot.New(t.Context(), source, slog.New(slog.DiscardHandler), contract, governance)
	if err != nil {
		t.Fatal(err)
	}
	return shell.Project("folder", schema.CaptureAuthority(contract, now), store.Current().Capture())
}

// Courses rest on the rules file; the list of notes does not.
func TestRulesThatCannotBeUsedCloseTheCoursesAndSayWhy(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		t.Fatal(err)
	}
	load := func(text string) *schema.Contract {
		name := filepath.Join(t.TempDir(), "rules.toml")
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil { // #nosec G703 -- a file under this test's own folder
			t.Fatal(err)
		}
		contract, err := schema.LoadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return contract
	}
	usable, rejected := load(string(data)), load(strings.Replace(string(data), `["System/templates"]`, `["."]`, 1))
	notes := map[string]string{"Maps/P.md": "---\ntype: study-path\n---\n## A {sequence=primary}\n- [[L]]\n", "Writing/L.md": "---\ntype: lesson\n---\nwords\n"}
	for _, tt := range []struct {
		name            string
		contract        *schema.Contract
		now             schema.Governance
		governed, close bool
	}{
		{name: "usable rules", contract: usable, now: usable.Governance(), governed: true},
		{name: "rules that cannot be read now", contract: usable, now: schema.Unreadable(errors.New("toml: line 42")), governed: true, close: true},
		{name: "rules that cannot tell a template", contract: rejected, now: rejected.Governance(), governed: true, close: true},
		{name: "no rules", now: schema.Ungoverned()},
	} {
		governance := schema.Ungoverned()
		if tt.contract != nil {
			governance = tt.contract.Governance()
		}
		got := project(t, notes, tt.contract, governance, tt.now)
		closure := got.Nav.ArtifactClosure()
		if closure.Closed() != tt.close || (closure.Claim().Diagnostic() != "") != tt.close || got.Governed != tt.governed {
			t.Errorf("%s: closed = %v (%q), governed = %v; want %v with a reason, %v", tt.name, closure.Closed(), closure.Claim().Diagnostic(), got.Governed, tt.close, tt.governed)
		}
		if courses := len(got.Nav.Paths()); tt.close && courses != 0 || tt.name == "usable rules" && courses != 1 {
			t.Errorf("%s: %d courses are listed", tt.name, courses)
		}
		if got := len(got.Nav.KnowledgeNotes()); got == 0 {
			t.Errorf("%s: no note is listed", tt.name)
		}
	}
}

func TestAFolderIsNamedByItsReadmeElseByItself(t *testing.T) {
	for readme, want := range map[string]string{
		"Intro.\n\n# First\n\n# Second\n":           "First",
		"---\ntitle: Field Notes\n---\nWords.\n":    "Field Notes",
		"---\ntitle: Field Notes\n---\n# Heading\n": "Heading",
		"```\n# not a title\n```\n":                 "folder",
	} {
		if got := project(t, map[string]string{"README.md": readme}, nil, schema.Ungoverned(), schema.Ungoverned()).Vault.Name; got != want {
			t.Errorf("a folder whose README is %q is named %q, want %q", readme, got, want)
		}
	}
	if got := project(t, map[string]string{"Notes/README.md": "# Deep\n"}, nil, schema.Ungoverned(), schema.Ungoverned()).Vault.Name; got != "folder" {
		t.Errorf("a README below the top names the folder %q", got)
	}
}
