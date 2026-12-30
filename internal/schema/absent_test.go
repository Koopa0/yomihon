package schema

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A folder with no rules file withholds nothing. Every way a rules file can be
// missing for a wrong reason keeps the closed answer, since that vault may have
// withheld ground this process never learned.
func TestLoadForAgents(t *testing.T) {
	t.Parallel()
	const rules = "# rules\n"
	for _, tt := range []struct {
		name  string
		files map[string]string
		open  string
		// withoutRules is a folder known to have no rules file; nearby, one
		// refused for lying inside or above a vault.
		withoutRules, nearby, refused bool
	}{
		{name: "no rules file", files: map[string]string{"System/notes.md": "", "Notes/System/schemas/other.toml": ""}, withoutRules: true},
		{name: "a key nothing reads", files: map[string]string{ContractRelPath: "unknown = true\n"}, refused: true},
		{name: "not TOML", files: map[string]string{ContractRelPath: "this is = = not toml"}, refused: true},
		{name: "a folder at the rules path", files: map[string]string{ContractRelPath + "/a.md": ""}, refused: true},
		{name: "rules that declare no privacy", files: map[string]string{ContractRelPath: rules}},
		{name: "inside a vault", files: map[string]string{"v/" + ContractRelPath: rules, "v/Diary/2026/Plan.md": ""}, open: "v/Diary/2026", nearby: true},
		{name: "above a vault", files: map[string]string{"p/a/b/v/" + ContractRelPath: rules, "p/a/b/v/Diary/Plan.md": ""}, open: "p", nearby: true},
		{name: "above a vault spelled in another case", files: map[string]string{"p/v/system/SCHEMAS/Vault-Schema.toml": rules}, open: "p", nearby: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, tt.files)
			contract, policy, err := LoadForAgents(t.Context(), openReader(t, filepath.Join(root, filepath.FromSlash(tt.open))))
			if (err != nil) != (tt.refused || tt.nearby) || ContractAbsent(err) {
				t.Fatalf("LoadForAgents() error = %v, want one: %t, and never one that says absent", err, tt.refused || tt.nearby)
			}
			if _, nearby := errors.AsType[*RulesFileNearbyError](err); nearby != tt.nearby {
				t.Errorf("LoadForAgents() error = %v, want a *RulesFileNearbyError: %t", err, tt.nearby)
			}
			if err != nil && contract != nil {
				t.Error("a refused rules file left a contract")
			}
			if policy.WithoutRules() != tt.withoutRules || policy.EgressAllowed("Diary/Plan.md") != tt.withoutRules {
				t.Errorf("WithoutRules() = %t, EgressAllowed() = %t, want both %t", policy.WithoutRules(), policy.EgressAllowed("Diary/Plan.md"), tt.withoutRules)
			}
			if policy.EgressAllowed("../outside.md") {
				t.Error("a path outside the vault was let out")
			}
		})
	}
}

// The rules path in another letter case is the rules file on a disk that
// ignores case and an unrelated file on one that does not. Either way the
// folder is not known to have no rules.
func TestARulesPathInAnotherLetterCaseIsNeverTakenForNoRulesFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"system/schemas/vault-schema.toml": "# rules\n"})
	if _, policy, err := LoadForAgents(t.Context(), openReader(t, root)); policy.WithoutRules() || policy.Available() {
		t.Errorf("LoadForAgents() error = %v with a policy that withholds nothing", err)
	}
}

// A save by rename leaves a gap between the lookup that finds the rules file
// and the read of it.
func TestARulesFileThatWentMissingAfterItWasFoundIsNotAbsent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{ContractRelPath: "# rules\n"})
	reader := openReader(t, root)
	entry, err := reader.Lookup(ContractRelPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(ContractRelPath))); err != nil {
		t.Fatal(err)
	}
	if _, err := loadEntry(t.Context(), reader, entry); err == nil || ContractAbsent(err) {
		t.Errorf("loadEntry() error = %v, want a refusal that is not absence", err)
	}
}

// The policy of a folder with no rules file is withdrawn by one that appears at
// the root, or in a folder a walk entered: that walk is what the output was
// read from. A folder no walk entered gave the output nothing.
func TestARulesFileThatAppearsWithdrawsAnAbsentPolicy(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		appears   string
		scan      bool
		withdrawn bool
		nearby    string
	}{
		{name: "at the root", appears: ContractRelPath, withdrawn: true},
		{name: "a folder at the rules path", appears: ContractRelPath + "/a.md", withdrawn: true},
		{name: "in a folder a walk entered", appears: "Later/" + ContractRelPath, scan: true, withdrawn: true, nearby: "Later"},
		{name: "in a folder no walk entered", appears: "Later/" + ContractRelPath},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"Notes/a.md": "# a\n"})
			reader := openReader(t, root)
			_, policy, err := LoadForAgents(t.Context(), reader)
			if err != nil || !policy.ValidateSource().Available() {
				t.Fatalf("LoadForAgents() error = %v, want an open policy", err)
			}
			writeFiles(t, root, map[string]string{tt.appears: "# rules\n"})
			if tt.scan {
				if _, err := reader.ScanComplete(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			got := policy.ValidateSource()
			if got.Available() == tt.withdrawn || got.EgressAllowed("Notes/a.md") == tt.withdrawn {
				t.Errorf("Available() = %t, EgressAllowed() = %t, want withdrawn: %t", got.Available(), got.EgressAllowed("Notes/a.md"), tt.withdrawn)
			}
			want := ""
			if tt.nearby != "" {
				want = filepath.Join(reader.Name(), tt.nearby)
			}
			if got.RulesFileNearby() != want {
				t.Errorf("RulesFileNearby() = %q, want %q", got.RulesFileNearby(), want)
			}
		})
	}
}
