package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/schema"
)

func runVaultsCommand(t *testing.T, configDir string, isTerminal bool, args ...string) (exit int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	exit = runVaults(args, config{configDir: confdir.At(configDir)}, &out, &errOut, isTerminal)
	return exit, out.String(), errOut.String()
}

// folderNamed is a folder by its resolved path, which is how the list has it.
func folderNamed(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func namesListed(t *testing.T, configDir string) []vaultsLine {
	t.Helper()
	exit, stdout, stderr := runVaultsCommand(t, configDir, false)
	var got []vaultsLine
	if err := json.Unmarshal([]byte(stdout), &got); exit != 0 || err != nil {
		t.Fatalf("yomihon vaults = exit %d, stdout %q, stderr %q: %v", exit, stdout, stderr, err)
	}
	return got
}

func TestVaultsListsTheVaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	configDir := t.TempDir()
	if got := namesListed(t, configDir); got == nil || len(got) != 0 {
		t.Errorf("an empty list = %v, want an empty JSON list", got)
	}
	if exit, stdout, _ := runVaultsCommand(t, configDir, true); exit != 0 || !strings.Contains(stdout, "yomihon <dir>") {
		t.Errorf("an empty list at a terminal = exit %d, %q; want how a vault is added", exit, stdout)
	}

	notes := folderNamed(t, home, "notes")
	entry := addVault(t, configDir, notes, someFreePort(t))
	want := []vaultsLine{{Name: "notes", Path: notes, Address: addressOf(entry.Port)}}
	if diff := cmp.Diff(want, namesListed(t, configDir)); diff != "" {
		t.Errorf("the list (-want +got):\n%s", diff)
	}
	if exit, stdout, _ := runVaultsCommand(t, configDir, true); exit != 0 ||
		!strings.Contains(stdout, filepath.Join("~", "notes")) || !strings.Contains(stdout, want[0].Address) || strings.Contains(stdout, notes) {
		t.Errorf("the table = exit %d, %q; want the path spelled from home, and the address", exit, stdout)
	}
	if exit, stdout, _ := runVaultsCommand(t, configDir, true, "--format", "json"); exit != 0 || !strings.HasPrefix(stdout, "[") {
		t.Errorf("--format json at a terminal = exit %d, %q", exit, stdout)
	}

	file := filepath.Join(configDir, "yomihon", "vaults.json")
	raw, err := os.ReadFile(file) // #nosec G304 -- a file under t.TempDir
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, configDir, "yomihon/vaults.json", strings.Replace(string(raw), `"vaults": [`, `"vaults": [{"id":"x","path":"relative"},`, 1))
	exit, stdout, stderr := runVaultsCommand(t, configDir, false)
	if exit != 0 || !strings.Contains(stdout, want[0].Address) || !strings.Contains(stderr, "1 entry that could not be used") {
		t.Errorf("a list with one damaged entry = exit %d, stdout %q, stderr %q; want the rest and what was left out", exit, stdout, stderr)
	}
}

func TestVaultsRemoveTakesOneOutByNameOrPathAndKeepsItsMarks(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	byName, byPath := folderNamed(t, t.TempDir(), "alpha"), folderNamed(t, t.TempDir(), "beta")
	one, two := folderNamed(t, t.TempDir(), "notes"), folderNamed(t, t.TempDir(), "notes")
	entry := addVault(t, configDir, byName, start)
	for _, root := range []string{byPath, one, two} {
		addVault(t, configDir, root, start)
	}
	writeFile(t, configDir, "yomihon/"+entry.ID+"/progress.json", "{}")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(byPath, link); err != nil {
		link = byPath
	}
	for _, which := range []string{"alpha", link} {
		if exit, stdout, stderr := runVaultsCommand(t, configDir, true, "remove", which); exit != 0 || !strings.HasPrefix(stdout, "removed ") || stderr != "" {
			t.Fatalf("remove %s = exit %d, stdout %q, stderr %q", which, exit, stdout, stderr)
		}
	}
	assertListLength(t, configDir, 2)
	for _, kept := range []string{byName, filepath.Join(configDir, "yomihon", entry.ID, "progress.json")} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("removing the vault from the list touched %s: %v", kept, err)
		}
	}
	gone := addVault(t, configDir, folderNamed(t, t.TempDir(), "gamma"), start)
	want, err := json.Marshal(vaultsLine{Name: "gamma", Path: gone.Path, Address: addressOf(gone.Port)})
	if err != nil {
		t.Fatal(err)
	}
	if exit, stdout, stderr := runVaultsCommand(t, configDir, true, "--format", "json", "remove", "gamma"); exit != 0 || stdout != string(want)+"\n" || stderr != "" {
		t.Errorf("remove for a program = exit %d, %q, %q; want the vault as the list writes it, %s", exit, stdout, stderr, want)
	}
	if exit, _, stderr := runVaultsCommand(t, configDir, true, "remove", "notes"); exit != 2 || !strings.Contains(stderr, one) || !strings.Contains(stderr, two) {
		t.Errorf("a name two vaults share = exit %d, stderr %q; want 2, naming both paths", exit, stderr)
	}
	if exit, _, stderr := runVaultsCommand(t, configDir, true, "remove", "nothing"); exit != 2 || stderr == "" {
		t.Errorf("a vault that is not there = exit %d, stderr %q; want 2 and why", exit, stderr)
	}
	assertListLength(t, configDir, 2)
}

func TestVaultsRefusesWhatItDoesNotTake(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"remove"}, {"remove", "a", "b"}, {"unexpected"}, {"--root", "x"}, {"--format", "md"}} {
		if exit, stdout, stderr := runVaultsCommand(t, t.TempDir(), true, args...); exit != 2 || stdout != "" || stderr == "" {
			t.Errorf("yomihon vaults %v = exit %d, stdout %q, stderr %q; want 2 and why", args, exit, stdout, stderr)
		}
	}
	var out, errOut bytes.Buffer
	if exit := runVaults(nil, config{noConfigDir: "no home"}, &out, &errOut, false); exit != 2 || !strings.Contains(errOut.String(), "no home") {
		t.Errorf("with no configuration directory = exit %d, stderr %q; want 2 saying why", exit, errOut.String())
	}
}

// TestTheListNeverNamesAVaultByATitleTheRulesWithhold holds what a program is
// told a vault is called: its README's title, unless its rules keep that file
// from programs.
func TestTheListNeverNamesAVaultByATitleTheRulesWithhold(t *testing.T) {
	t.Parallel()
	skipping := fixtureRules(t)
	reading := strings.Replace(skipping, `skipped_files = ["README.md"]`, "", 1)
	const secret = "Secret Plans"
	for _, tt := range []struct {
		name, rules string
		named       bool
	}{
		{"no rules file", "", true},
		{"something else withheld", reading + "\n[privacy]\nnever_egress_dirs = [\"Private\"]\n", true},
		{"the README skipped", skipping + "\n[privacy]\nnever_egress_dirs = []\n", false},
		{"the README withheld", reading + "\n[privacy]\nnever_egress_dirs = [\"README.md\"]\n", false},
		{"no privacy declared", reading, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			configDir, root := t.TempDir(), t.TempDir()
			writeFile(t, root, "README.md", "# "+secret+"\n")
			if tt.rules != "" {
				writeFile(t, root, schema.ContractRelPath, tt.rules)
			}
			r := startRunning(t, configDir, root, someFreePort(t))
			r.address(t)
			entry := listed(t, configDir, root)
			eventually(t, "the vault to be read", func() bool { return r.wasRead(&entry) })
			m := r.host.find(entry.ID)
			// record names the vault again, as a page loaded a minute later does.
			record := func() string {
				eventually(t, "the record being made to end", func() bool { return m.touching.CompareAndSwap(false, true) })
				defer m.touching.Store(false)
				m.namedAt = m.namedAt.Add(-nameEvery)
				r.host.recordRead(t.Context(), m)
				return namesListed(t, configDir)[0].Name
			}
			want := filepath.Base(entry.Path)
			if tt.named {
				want = secret
			}
			if got := record(); got != want {
				t.Errorf("the list names the vault %q, want %q", got, want)
			}
			if tt.rules != "" {
				return
			}
			writeFile(t, root, "inner/"+schema.ContractRelPath, "x = 1\n")
			if got := record(); got != filepath.Base(entry.Path) {
				t.Errorf("with a rules file now inside the folder the list names the vault %q, want its folder's name", got)
			}
		})
	}
}
