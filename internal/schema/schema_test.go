package schema

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/vault"
)

// writeFiles writes each body at its slash-separated path below root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func openReader(t *testing.T, root string) *vault.Reader {
	t.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open(%q) error = %v", root, err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Errorf("Reader.Close() error = %v", closeErr)
		}
	})
	return reader
}

func loadFrom(t *testing.T, root string) *Contract {
	t.Helper()
	contract, err := LoadReader(t.Context(), openReader(t, root))
	if err != nil {
		t.Fatalf("LoadReader(%q) error = %v", root, err)
	}
	return contract
}

// The privacy policy, the artifact policy and the journal read a path one way:
// composed, cleaned, folded a whole component at a time, and refused where it
// leaves the vault.
func TestEveryDeclaredDirectoryReadsAPathOneWay(t *testing.T) {
	t.Parallel()
	contract := decode(t, `[folders]
templates = [".//Stra\u00dfe/./Cafe\u0301/"]
journal = ".//Stra\u00dfe/./Cafe\u0301/"

[privacy]
never_egress_dirs = [".//Stra\u00dfe/./Cafe\u0301/"]
`)
	privacy, artifact, journal := contract.PrivacyPolicy(), contract.ArtifactPolicy(), contract.JournalDir()
	for path, in := range map[string]bool{
		"Stra\u00dfe/Caf\u00e9":           true,
		"Stra\u00dfe/Caf\u00e9/x.md":      true,
		"Stra\u00dfe/Cafe\u0301/x.md":     true,
		"STRA\u1e9eE/CAF\u00c9/x.md":      true,
		"A/../Stra\u00dfe/Caf\u00e9/x.md": true,
		"Strasse/Caf\u00e9/x.md":          false,
		"Stra\u00dfe/Caf\u00e9-old/x.md":  false,
		"Stra\u00dfe/x.md":                false,
		"Stra\u00dfe/Caf\u00e9/../x.md":   false,
	} {
		got := [3]bool{!privacy.EgressAllowed(path), artifact.IsNonInstance(path), journal.Contains(path)}
		if want := [3]bool{in, in, in}; got != want {
			t.Errorf("%+q: (withheld, artifact, journal) = %v, want %v", path, got, want)
		}
	}
	for _, path := range []string{"", ".", "../Notes/x.md", "/Notes/x.md", `Notes\x.md`} {
		if privacy.EgressAllowed(path) || artifact.IsNonInstance(path) || journal.Contains(path) {
			t.Errorf("%q leaves the vault and was let out or placed in a folder", path)
		}
	}
	if got := privacy.WithheldDirs(); !slices.Equal(got, []string{"Stra\u00dfe/Caf\u00e9"}) {
		t.Errorf("WithheldDirs() = %+q", got)
	}
}

// A directory no list can hold closes its own capability, names itself, and
// leaves the rest of the contract read.
func TestAnUnusableDirectoryClosesItsOwnCapability(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"", ".", "..", "a/..", "../Private", "Private/../Notes", "/Private", `Private\Journal`} {
		quoted := "'" + dir + "'"
		contract := decode(t, "[folders]\ntemplates = [\"Good\", "+quoted+"]\njournal = "+quoted+"\n[privacy]\nnever_egress_dirs = ["+quoted+"]\n")
		privacy, artifact, journal := contract.PrivacyPolicy(), contract.ArtifactPolicy(), contract.JournalDir()
		if privacy.Available() || privacy.EgressAllowed("Notes/a.md") || privacy.Undeclared() || !strings.Contains(privacy.Diagnostic(), "never_egress_dirs") {
			t.Errorf("%q: the privacy policy stayed open, or said %q", dir, privacy.Diagnostic())
		}
		if artifact.Trustworthy() || !strings.Contains(artifact.Diagnostic(), "templates") || !artifact.IsNonInstance("Good/card.md") {
			t.Errorf("%q: the artifact policy stayed open, forgot the folder beside it, or said %q", dir, artifact.Diagnostic())
		}
		if journal.Available() || journal.Contains("Notes/a.md") || !strings.Contains(journal.Claim().Diagnostic(), "journal") {
			t.Errorf("%q: the journal stayed open, or said %q", dir, journal.Claim().Diagnostic())
		}
		if !contract.NavigationRoles().Available() {
			t.Errorf("%q: the navigation roles closed too", dir)
		}
	}
}

func TestAPrivacySectionThatCannotBeHonouredWithholdsEverything(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, text, named string
		undeclared        bool
	}{
		{"no section", "", "declares no privacy policy", true},
		{"no list", "[privacy]\n", `"never_egress_dirs"`, false},
		{"a section of another type", "privacy = 1\n", `"privacy"`, false},
		{"a list of another type", "[privacy]\nnever_egress_dirs = \"Private\"\n", `"privacy.never_egress_dirs"`, false},
		{"unknown keys", "[privacy]\nnever_egress_dirs = []\nzeta = 1\nalpha = 1\n", `"privacy.alpha", "privacy.zeta"`, false},
	} {
		contract := decode(t, tt.text)
		policy := contract.PrivacyPolicy()
		if policy.Available() || policy.Trustworthy() || policy.EgressAllowed("Notes/a.md") || policy.WithheldDirs() != nil {
			t.Errorf("%s: the policy is open", tt.name)
		}
		if policy.Undeclared() != tt.undeclared || !strings.Contains(policy.Diagnostic(), tt.named) {
			t.Errorf("%s: undeclared %t, diagnostic %q, want %t and %s named", tt.name, policy.Undeclared(), policy.Diagnostic(), tt.undeclared, tt.named)
		}
		if !contract.Governance().Governed() || !contract.ArtifactPolicy().Available() {
			t.Errorf("%s: closed more than its own section", tt.name)
		}
	}
}

// Only the first path segment is consulted.
func TestKnowledgeScope(t *testing.T) {
	t.Parallel()
	scope := decode(t, validContract).KnowledgeScope()
	for path, want := range map[string]bool{
		"WRITING/lessons/L05.md": true,
		"Cafe\u0301/note.md":     true,
		"Writings/L05.md":        false,
		"Other/Writing/L05.md":   false,
	} {
		if got := scope.Includes(path); got != want {
			t.Errorf("Includes(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestDomainsOf(t *testing.T) {
	t.Parallel()
	domains := decode(t, validContract).Domains()
	for path, want := range map[string]string{
		"writing/LESSONS/japanese/drills/D1.md": "japanese",
		"Cafe\u0301/Re\u0301sume\u0301/A.md":    "R\u00e9sum\u00e9",
		"Writing/lessons/Overview.md":           "",
		"Writing/lessons-extra/golang/L1.md":    "",
		"Writing/golang/L1.md":                  "",
	} {
		if got := domains.Of(path); got != want {
			t.Errorf("Of(%q) = %q, want %q", path, got, want)
		}
	}
}

// sourceBound is each capability that answers only while the contract's bytes
// are the ones it was derived from, as its availability and claim.
var sourceBound = map[string]func(*Contract) (bool, Claim){
	"artifact policy": func(c *Contract) (bool, Claim) {
		p := c.ArtifactPolicy().ValidateSource()
		return p.Available(), p.Claim()
	},
	"privacy policy": func(c *Contract) (bool, Claim) {
		p := c.PrivacyPolicy().ValidateSource()
		return p.Available() && p.EgressAllowed("Notes/a.md"), p.Claim()
	},
}

func TestAChangedSourceClosesACapabilityUntilRestart(t *testing.T) {
	t.Parallel()
	for name, check := range sourceBound {
		root := t.TempDir()
		original := map[string]string{ContractRelPath: validContract}
		writeFiles(t, root, original)
		contract := loadFrom(t, root)
		captured := contract.ArtifactPolicy().Capture()

		// The bytes decide, not the time: a checkout or a restored backup moves it.
		moved := time.Now().Add(2 * time.Hour)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(ContractRelPath)), moved, moved); err != nil {
			t.Fatal(err)
		}
		if open, claim := check(contract); !open {
			t.Fatalf("%s closed over a file whose bytes did not change: %s", name, claim.Diagnostic())
		}
		writeFiles(t, root, map[string]string{ContractRelPath: validContract + "\n"})
		if open, _ := check(contract); open {
			t.Errorf("%s stayed open after its source changed", name)
		}
		writeFiles(t, root, original)
		if open, claim := check(contract); open || claim.Reason() != ReasonContractChanged || claim.Diagnostic() == "" {
			t.Errorf("%s after the bytes were put back = %t, %v, %q; want it closed until restart", name, open, claim.Reason(), claim.Diagnostic())
		}
		if !captured.ValidateSource().Available() || !captured.IsNonInstance("System/templates/a.md") {
			t.Error("a policy captured for one request changed under it")
		}
		if open, claim := check(loadFrom(t, root)); !open {
			t.Errorf("%s of a fresh load is closed: %s", name, claim.Diagnostic())
		}
	}
}

// A save by rename leaves the name absent for an instant, which refuses the
// request that meets it and no other.
func TestAnUnreadableSourceRefusesOneRequest(t *testing.T) {
	t.Parallel()
	for name, check := range sourceBound {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{ContractRelPath: validContract})
		contract := loadFrom(t, root)
		path := filepath.Join(root, filepath.FromSlash(ContractRelPath))
		if err := os.Rename(path, path+".away"); err != nil {
			t.Fatal(err)
		}
		if open, claim := check(contract); open || claim.Trustworthy() || claim.Reason() != ReasonContractOutOfReach || claim.Cause() == nil {
			t.Errorf("%s of a source that cannot be read = %t, %v, %v", name, open, claim.Reason(), claim.Cause())
		}
		if !contract.ArtifactPolicy().ValidateSource().IsNonInstance("System/templates/a.md") {
			t.Error("a template became a note while its rules file could not be read")
		}
		if err := os.Rename(path+".away", path); err != nil {
			t.Fatal(err)
		}
		if open, claim := check(contract); !open {
			t.Errorf("%s stayed shut after the same file came back: %s", name, claim.Diagnostic())
		}
	}
}

func TestLoadReaderStaysWithTheVaultItOpened(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "vault")
	writeFiles(t, root, map[string]string{ContractRelPath: validContract})
	contract := loadFrom(t, root)
	if err := os.Rename(root, root+"-moved"); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, root, map[string]string{ContractRelPath: "another contract"})
	if !contract.PrivacyPolicy().ValidateSource().Available() {
		t.Error("a folder put at the vault's old path changed the policy")
	}
	writeFiles(t, root+"-moved", map[string]string{ContractRelPath: validContract + "\n"})
	if contract.PrivacyPolicy().ValidateSource().Available() {
		t.Error("the policy outlived a change to the contract it was read from")
	}
}

func TestLoadReaderRefusesASymlinkedContract(t *testing.T) {
	t.Parallel()
	root, outside := t.TempDir(), t.TempDir()
	writeFiles(t, outside, map[string]string{"contract.toml": validContract})
	path := filepath.Join(root, filepath.FromSlash(ContractRelPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "contract.toml"), path); err != nil {
		t.Fatal(err)
	}
	if contract, err := LoadReader(t.Context(), openReader(t, root)); err == nil || contract != nil || ContractAbsent(err) {
		t.Errorf("LoadReader() = %v, %v, want a refusal that is not absence", contract, err)
	}
}

// A folder with no rules file hands every caller a nil contract: nothing is
// declared, and notes are read by the built-in type names. One whose rules file
// could not be read hands over the same nil and closes what it might have said.
func TestANilContractIsAFolderWithNoRulesOrAnUnreadableOne(t *testing.T) {
	t.Parallel()
	var none *Contract
	if none.EnumValues(FieldType) != nil || none.RequiredFields("lesson") != nil || none.FieldStanding("lesson", "slug") != FieldUnknown ||
		none.DeclaresType("lesson") || none.RequiresFrontmatter() || none.SkipsBasename("README.md") ||
		none.ScanBoundary().OutsideScan("a/b.md") || none.Domains().Of("a/b/c.md") != "" || none.PrivacyPolicy().EgressAllowed("a.md") {
		t.Error("a nil contract declares something")
	}
	if _, ok := none.SlugPattern("lesson"); ok {
		t.Error("a nil contract states a slug pattern")
	}

	silent := none.Capabilities(Ungoverned())
	roles := silent.Navigation
	for word, is := range map[string]func(string) bool{
		"course": roles.IsPathType, "study-path": roles.IsPathType,
		"index": roles.IsMapType, "moc": roles.IsMapType, "map": roles.IsMapType,
		"unit": roles.IsLessonType, "lesson": roles.IsLessonType,
	} {
		if !is(word) || is("note") {
			t.Errorf("the built-in type %q lost its role, or an ordinary note has it", word)
		}
	}
	if roles.AnswerType() != "thought" || !silent.Artifacts.Available() || silent.Journal.Contains("Diary/a.md") || silent.Dated.Declared() || silent.Language.Declared() {
		t.Error("a folder with no rules file is not read by the built-in names alone")
	}
	absent := CaptureAuthority(nil, Ungoverned())
	if absent.Closed() || absent.Governed() || !absent.IsLessonType("unit") || absent.IsLessonType("note") {
		t.Error("CaptureAuthority() of a folder with no rules file holds its notes back or misses its units")
	}

	fault := errors.New("toml: line 42")
	unread := none.Capabilities(Unreadable(fault))
	for name, claim := range map[string]Claim{
		"navigation": unread.Navigation.Claim(), "artifacts": unread.Artifacts.Claim(), "journal": unread.Journal.Claim(),
		"authority": CaptureAuthority(nil, Unreadable(fault)).Claim(),
	} {
		if claim.Trustworthy() || claim.Reason() != ReasonContractUnreadable || !errors.Is(claim.Cause(), fault) || !strings.Contains(claim.Diagnostic(), "line 42") {
			t.Errorf("%s of a rules file that could not be read: %+v", name, claim)
		}
	}
	if unread.Navigation.IsPathType("course") || unread.Navigation.AnswerType() != "" || unread.Artifacts.Available() {
		t.Error("the built-in names stand in for a rules file that could not be read")
	}
	if broken := CaptureAuthority(nil, Unreadable(fault)); !broken.Closed() || !broken.Governed() || broken.IsLessonType("unit") {
		t.Error("CaptureAuthority() of a rules file that could not be read is open")
	}
}
