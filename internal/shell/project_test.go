package shell

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/vault"
)

func authorityOf(t *testing.T, contract *schema.Contract) schema.Authority {
	t.Helper()
	return governedAuthority(t, contract, contract.Governance())
}

func governedAuthority(t *testing.T, contract *schema.Contract, governance schema.Governance) schema.Authority {
	t.Helper()
	return schema.CaptureAuthority(contract, governance)
}

func snapshotView(t *testing.T, contract *schema.Contract, notes map[string]string) *snapshot.Generation {
	t.Helper()
	return governedSnapshotView(t, contract, contract.Governance(), notes)
}

func governedSnapshotView(
	t *testing.T,
	contract *schema.Contract,
	governance schema.Governance,
	notes map[string]string,
) *snapshot.Generation {
	t.Helper()
	root := t.TempDir()
	for relPath, body := range notes {
		full := filepath.Join(root, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatalf("creating %q: %v", relPath, err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatalf("writing %q: %v", relPath, err)
		}
	}
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open(%q) error = %v", root, err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Errorf("Reader.Close() error = %v", closeErr)
		}
	})
	store, err := snapshot.New(t.Context(), reader, slog.New(slog.DiscardHandler), contract, governance)
	if err != nil {
		t.Fatalf("snapshot.New() error = %v", err)
	}
	return store.Current()
}

// TestProjectOpensInstanceStateOnAGovernedContract is the positive case the
// two closure tests below are measured against: a folder whose contract loads
// and whose notes are ordinary instances keeps both its governed answer and
// its instance projections. The notes are written across several statuses so
// the projection is exercised on a populated vault rather than an empty one.
func TestProjectOpensInstanceStateOnAGovernedContract(t *testing.T) {
	t.Parallel()

	contract, err := schema.LoadFile(filepath.Join("testdata", "contract.toml"))
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}
	counts := map[string]int{
		"imported": 2,
		"draft":    4,
		"ready":    3,
		"beyond":   9,
	}
	notes := make(map[string]string)
	for noteStatus, n := range counts {
		for i := range n {
			relPath := fmt.Sprintf("Writing/%s-%d.md", noteStatus, i)
			notes[relPath] = fmt.Sprintf("---\ntitle: %s\ntype: lesson\nstatus: %s\n---\n", relPath, noteStatus)
		}
	}
	snap := snapshotView(t, contract, notes)

	got := Project("example-vault", authorityOf(t, contract), snap)
	if got.Nav.ArtifactClosure().Closed() {
		t.Error("Project() closed instance projections on an open authority")
	}
	if !got.Governed {
		t.Error("Project() reports an open governed authority as ungoverned")
	}
}

func TestProjectClosesInstanceStateWithEitherUnavailableAuthority(t *testing.T) {
	t.Parallel()

	contract, err := schema.LoadFile(filepath.Join("testdata", "contract.toml"))
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}
	rejected, err := schema.LoadFile(filepath.Join("testdata", "rejected-artifacts.toml"))
	if err != nil {
		t.Fatalf("LoadFile(rejected-artifacts.toml) error = %v", err)
	}
	notes := map[string]string{"Writing/A.md": "---\ntitle: A\ntype: lesson\nstatus: draft\n---\n"}
	open := authorityOf(t, contract)
	// Two ways an authority refuses, sampled independently: a contract that
	// exists and cannot be read, and one that loaded with an artifact policy
	// yomihon had to reject.
	unreadable := governedAuthority(t, nil, schema.Unreadable(errors.New("toml: line 42: expected a key separator")))
	openSnapshot := snapshotView(t, contract, notes)
	rejectedSnapshot := snapshotView(t, rejected, notes)

	tests := []struct {
		name      string
		authority schema.Authority
		snap      *snapshot.Generation
	}{
		{name: "authority", authority: unreadable, snap: openSnapshot},
		{name: "artifact policy", authority: open, snap: rejectedSnapshot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Project("example-vault", tt.authority, tt.snap)
			// The recent-notes summary is plain reading and survives the
			// refusal; what the refusal removes is the knowledge-layer
			// citation, which is the refused contract's own claim.
			if len(got.Nav.KnowledgeNotes()) != 1 {
				t.Errorf("Project() KnowledgeNotes = %d, want 1: plain reading survives a refusing authority", len(got.Nav.KnowledgeNotes()))
			}
			if got.Nav.KnowledgeScoped() {
				t.Error("Project() kept the knowledge-layer citation under a refusing authority")
			}
			if len(got.Nav.Paths()) != 0 {
				t.Errorf("Project() retained %d study paths under a refusing authority", len(got.Nav.Paths()))
			}
			if !got.Nav.ArtifactClosure().Closed() {
				t.Error("Project() left instance projections open under a refusing authority")
			}
			// The closure carries the refusing authority's own sentence, so a
			// surface reading only this model still has something true to say.
			if got.Nav.ArtifactClosure().Claim().Diagnostic() == "" {
				t.Error("Project() closed the projection and gave no reason")
			}
		})
	}
}

// TestProjectNamesTheVaultByItsReadmeTitleElseItsFolder holds the name every
// page shows for the folder: what the README at its root wrote as its title, and
// the directory's own name when it wrote none.
func TestProjectNamesTheVaultByItsReadmeTitleElseItsFolder(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		notes map[string]string
		want  string
	}{
		{"a README with a heading", map[string]string{"README.md": "# 技術自學\n\nWords.\n", "A.md": "# A\n"}, "技術自學"},
		{"the first heading wins", map[string]string{"README.md": "Intro.\n\n# First\n\n# Second\n"}, "First"},
		{"a README with no heading", map[string]string{"README.md": "Only words.\n"}, "example-vault"},
		{"a README whose title is in its frontmatter", map[string]string{"README.md": "---\ntitle: Field Notes\n---\nWords.\n"}, "Field Notes"},
		{"a heading outranks the frontmatter title", map[string]string{"README.md": "---\ntitle: Field Notes\n---\n# Heading\n"}, "Heading"},
		{"a heading that is only inside a fence", map[string]string{"README.md": "```\n# not a title\n```\n"}, "example-vault"},
		{"a heading in a README that is not at the root", map[string]string{"Notes/README.md": "# Deep\n"}, "example-vault"},
		{"no README", map[string]string{"A.md": "# A\n"}, "example-vault"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			view := governedAuthority(t, nil, schema.Ungoverned())
			snap := governedSnapshotView(t, nil, schema.Ungoverned(), tt.notes)
			if got := Project("example-vault", view, snap).Vault.Name; got != tt.want {
				t.Errorf("Project().Vault.Name = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestProjectKeepsProjectionsOpenForAnUngovernedFolder is the case the old
// closure conflated with a failure. Nothing declared an exclusion here, so the
// instance projections are answerable and stay open; what is absent is the
// authority vocabulary, so nothing is offered from it and no fault is
// reported.
func TestProjectKeepsProjectionsOpenForAnUngovernedFolder(t *testing.T) {
	t.Parallel()

	notes := map[string]string{"Writing/A.md": "---\ntitle: A\ntype: lesson\nstatus: draft\n---\n"}
	view := governedAuthority(t, nil, schema.Ungoverned())
	snap := governedSnapshotView(t, nil, schema.Ungoverned(), notes)

	got := Project("example-vault", view, snap)
	if got.Governed {
		t.Error("Project() reports an ungoverned folder as governed")
	}
	if got.Nav.ArtifactClosure().Closed() {
		t.Error("Project() closed instance projections for a folder that declared no exclusions")
	}
	if got.Nav.ArtifactClosure().Claim().Diagnostic() != "" || got.Nav.NavigationClosure().Claim().Diagnostic() != "" {
		t.Errorf("Project() reported a fault on an ungoverned folder: artifact %q navigation %q",
			got.Nav.ArtifactClosure().Claim().Diagnostic(), got.Nav.NavigationClosure().Claim().Diagnostic())
	}
	if len(got.Nav.KnowledgeNotes()) != 1 {
		t.Errorf("Project() KnowledgeNotes = %d, want 1: nothing was excluded", len(got.Nav.KnowledgeNotes()))
	}
}
