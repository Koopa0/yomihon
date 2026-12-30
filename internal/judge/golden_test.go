package judge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/schema"
)

// goldens lists every recorded output under testdata/golden beside the run that
// produces it. TestGoldens compares the two; with YOMIHON_REGEN_GOLDENS set it
// writes the recordings instead.
var goldens = map[string]func(t *testing.T) string{
	"check.jsonl":           checked("vault"),
	"maps.jsonl":            checked("vault-maps"),
	"escapes.jsonl":         checked("vault-escapes"),
	"lines.jsonl":           checked("vault-lines"),
	"planned.jsonl":         checked("vault-planned"),
	"diskref.jsonl":         checked("vault-diskref"),
	"scope.jsonl":           checked("vault-scope"),
	"mapmismatch.jsonl":     checked("vault-mapmismatch"),
	"edges.jsonl":           checked("vault-edges"),
	"fragments.jsonl":       checked("vault-fragments"),
	"namecollision.jsonl":   checked("vault-namecollision"),
	"titlecollision.jsonl":  checked("vault-titlecollision"),
	"alias-based-on.jsonl":  checked("vault-alias-based-on"),
	"callout-title.jsonl":   checked("vault-callout-title"),
	"missing-images.jsonl":  checked("vault-missing-images"),
	"report.jsonl":          checked("vault-report"),
	"report-hidden.jsonl":   checked("vault-report-hidden"),
	"symlink.jsonl":         checked("vault-symlink"),
	"knowledge-scope.jsonl": checked("vault-knowledge-scope"),

	"unused-definitions.jsonl": checked("vault-unused-definitions"),
	// One course written every way the grammar refuses, so each rule has a line.
	"paths.jsonl": checked("vault-paths"),
	// A refused [navigation] table: the course findings give way to the one
	// saying the course rules could not run.
	"navigation-unavailable.jsonl": checked("vault-navigation-unavailable"),
	// The sealed note loses its permissions here, which a checked-out tree
	// cannot record.
	"unreadable.jsonl": func(t *testing.T) string {
		t.Helper()
		root := fixture(t, "vault-unreadable")
		seal(t, filepath.Join(root, filepath.FromSlash(sealedNote)))
		out, _ := check(t, &CheckOptions{Root: root})
		return out
	},

	"schema.jsonl":             linted("vault-schema"),
	"coercion.jsonl":           linted("vault-coercion"),
	"strictness.jsonl":         linted("vault-strictness"),
	"unclosed.jsonl":           linted("vault-unclosed"),
	"reference-sequence.jsonl": linted("vault-reference-sequence"),
	"type-dependent.jsonl":     linted("vault-type-dependent"),

	"report-human.golden":        reported("vault-report", FormatHuman),
	"report-md.golden":           reported("vault-report", FormatMarkdown),
	"report-hidden-human.golden": reported("vault-report-hidden", FormatHuman),
	"coverage.golden":            covered(FormatJSON),
	"coverage-human.golden":      covered(FormatHuman),

	// exists exits 0 when a name matches and 1 when none does.
	"exists-shared.golden":        existed("shared", FormatJSON, 0),
	"exists-shared-human.golden":  existed("shared", FormatHuman, 0),
	"exists-title.golden":         existed("Slices in Depth", FormatJSON, 0),
	"exists-missing.golden":       existed("Nonexistent Concept", FormatJSON, 1),
	"exists-missing-human.golden": existed("Nonexistent Concept", FormatHuman, 1),
}

func TestGoldens(t *testing.T) {
	t.Parallel()

	for name, produce := range goldens {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			golden, got := filepath.Join("testdata", "golden", name), produce(t)
			if os.Getenv("YOMIHON_REGEN_GOLDENS") != "" {
				if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
					t.Fatalf("write %s: %v", golden, err)
				}
				return
			}
			want, err := os.ReadFile(golden) // #nosec G304 -- a path from the table above
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s (-want +got):\n%s\ngot %q", golden, cmp.Diff(string(want), got), got)
			}
		})
	}
}

// TestEveryRuleIsShownToFire holds the list --deny accepts to the rules that
// fire: a rule missing from it could not be denied, and one no fixture trips
// has nothing to show it works.
func TestEveryRuleIsShownToFire(t *testing.T) {
	t.Parallel()

	paths, err := filepath.Glob(filepath.Join("testdata", "golden", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var fired []RuleID
	for _, path := range paths {
		data, err := os.ReadFile(path) // #nosec G304 -- a fixed testdata path
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range decode(t, string(data)) {
			fired = append(fired, f.RuleID)
		}
	}
	slices.Sort(fired)
	if diff := cmp.Diff(slices.Sorted(slices.Values(ruleIDs)), slices.Compact(fired)); diff != "" {
		t.Errorf("rules the goldens show (-accepted by --deny +fired):\n%s", diff)
	}
}

// fixture copies a vault out of testdata, giving it the shared contract, which
// judges the folders the vault holds, when it has none of its own.
func fixture(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", name))); err != nil {
		t.Fatalf("copy %s: %v", name, err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))); err == nil {
		return root
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, `"`+entry.Name()+`"`)
		}
	}
	write(t, root, schema.ContractRelPath, contractText(t, nil, everyFolder, "checked = ["+strings.Join(dirs, ", ")+"]"))
	return root
}

func checked(name string) func(t *testing.T) string { return reported(name, FormatJSON) }

func reported(name string, format Format) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		out, _ := check(t, &CheckOptions{Root: fixture(t, name), Format: format})
		return out
	}
}

// linted is what the reading server's linter says of every note in a vault,
// which has to be what check says of its frontmatter.
func linted(name string) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		t.Helper()
		root := fixture(t, name)
		contract, err := schema.Load(root)
		if err != nil {
			t.Fatalf("schema.Load: %v", err)
		}
		linter := NewFrontmatterLinter(contract)
		var all []Finding
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
				return err
			}
			data, err := os.ReadFile(path) // #nosec G304 G122 -- a file of this test's own copy
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			all = append(all, linter.Lint(filepath.ToSlash(rel), data)...)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		slices.SortStableFunc(all, func(a, b Finding) int { return strings.Compare(a.Path, b.Path) })
		inCheck := slices.DeleteFunc(findings(t, root), func(f Finding) bool {
			return !strings.HasPrefix(string(f.RuleID), "schema.") || f.RuleID == RuleSchemaUnmatchedKnowledgeDir
		})
		if diff := cmp.Diff(inCheck, all); diff != "" {
			t.Errorf("check and the linter differ on %s (-check +linter):\n%s", name, diff)
		}
		var out strings.Builder
		if err := writeJSONL(&out, all); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
}

func covered(format Format) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		return coverage(t, &CoverageOptions{Root: fixture(t, "vault-report"), Format: format})
	}
}

func existed(name string, format Format, wantExit int) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		out, exit := exists(t, &ExistsOptions{Root: fixture(t, "vault-report"), Name: name, Format: format})
		if exit != wantExit {
			t.Errorf("exists %q exits %d, want %d", name, exit, wantExit)
		}
		return out
	}
}
