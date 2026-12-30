package judge

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/schema/schematest"
	"github.com/koopa0/yomihon/internal/vault"
)

// sorted compares two lists whose order is not the point.
var sorted = cmpopts.SortSlices(strings.Compare)

func loaded(t *testing.T, edits ...string) *schema.Contract {
	t.Helper()
	root := t.TempDir()
	write(t, root, schema.ContractRelPath, contractText(t, nil, append([]string{everyFolder, "checked = []"}, edits...)...))
	return schematest.Load(t, root)
}

// TestFrontmatter holds a note's frontmatter to the rules file. Rows under one
// contract share it; every note is also given the created date it requires.
func TestFrontmatter(t *testing.T) {
	t.Parallel()

	const composed, decomposed = "\u304c\u3044", "\u304b\u3099\u3044"
	type rows map[string][]string
	for _, tt := range []struct {
		edits []string
		rows  rows
	}{
		{nil, rows{
			"type: note\naliases: [O]\ntags: [a]\ncssclasses: [w]\ndraft: true\n": nil,
			// Every key nobody declared, however YAML would read it.
			"type: note\ntitle: P\nstatus: x\nNull: x\n2024-01-01: x\n1_000: x\n~: x\n": {
				"schema.unknown_key 1_000", "schema.unknown_key 2024-01-01", "schema.unknown_key Null",
				"schema.unknown_key status", "schema.unknown_key title", "schema.unknown_key ~",
			},
			// A field of some type waits for a type that can be judged.
			"type: Lesson\nslug: x\nextra: y\n":         {"schema.enum type Lesson", "schema.type_dependent type Lesson", "schema.unknown_key extra"},
			"type: 7\nslug: x\nlevel: fundamental\n":    {"schema.enum type 7", "schema.type_dependent type 7"},
			"type: Lesson\nextra: y\n":                  {"schema.enum type Lesson", "schema.unknown_key extra"},
			"type: note\nslug: x\n":                     {"schema.unknown_key slug"},
			"slug: x\n":                                 {"schema.required type", "schema.unknown_key slug"},
			"type: ''\n":                                {"schema.required type"},
			"type: [Lesson]\nslug: x\n":                 {"schema.enum type [Lesson]", "schema.type_dependent type [Lesson]"},
			"type: lesson\n":                            {"schema.required slug"},
			"type: lesson\nslug: Not Kebab\nlevel: x\n": {"schema.slug slug Not Kebab", "schema.enum level x"},
			// Where a concept came from.
			"type: concept\n":                       {"schema.provenance based_on, source_locator"},
			"type: concept\nsource_locator: p. 1\n": nil,
			"type: note\nsource_locator: p. 1\n":    {"schema.unknown_key source_locator"},
			// Values that are not what they look like.
			"type: note\ndraft: \"true\"\n":  {"schema.draft draft true"},
			"type: note\ndraft: yes\n":       {"schema.draft draft yes"},
			"type: note\ndraft: [true]\n":    {"schema.draft draft"},
			"type: note\ndraft:\n":           {"schema.draft draft"},
			"type: note\nlang: ja\n":         nil,
			"type: note\nlang: not_a_tag\n":  {"schema.language lang not_a_tag"},
			"type: note\nlang: 2024-01-01\n": {"schema.language lang 2024-01-01"},
			"type: note\nlang: [ja]\n":       {"schema.language lang"},
			"type: note\nlang:\n":            {"schema.language lang"},
			// A reference written without quotes is a list in a list.
			"type: note\nbased_on: [[Note]]\nrelated: [\"[[Good]]\", [Bad], [Bad]]\n": {
				"schema.reference_nested_sequence based_on", "schema.reference_nested_sequence related", "schema.unknown_key related",
			},
			"type: concept\nsource_locator: &n [Note]\nbased_on: [*n]\n":                             {"schema.reference_nested_sequence based_on"},
			"type: concept\nsource_locator: [[Note]]\nbased_on: [\"[[Note]]\", One, {name: Note}]\n": nil,
		}},
		{[]string{"[types.concept]\n", ""}, rows{"type: concept\n": {"schema.enum type concept"}}},
		// A field no type lists waits for nothing.
		{[]string{`"slug", "level"]`, `"slug"]`, "level = [\"fundamental\"]\n", ""}, rows{
			"type: Lesson\nlevel: x\n": {"schema.enum type Lesson", "schema.unknown_key level"},
		}},
		{[]string{`concept_requires_provenance = ["based_on", "source_locator"]`, `concept_requires_provenance = ["based_on", "page"]`}, rows{
			"type: concept\npage: 3\n": nil,
			"type: concept\n":          {"schema.provenance based_on, page"},
		}},
		{[]string{`level = ["fundamental"]`, `level = ["` + composed + `"]`, "[types.inbox]", "[types." + `"` + composed + `"]` + "\nfields = [\"level\"]\nrequired = [\"level\"]\n[types.\"1\"]"}, rows{
			"type: " + decomposed + "\nlevel: " + decomposed + "\n": nil,
			"type: " + decomposed + "\n":                            {"schema.required level"},
			"type: " + composed + "\nlevel: \u304c\n":               {"schema.enum level \u304c"},
			"type: 1\n": nil,
		}},
		{[]string{`level = ["fundamental"]`, "level = []"}, rows{"type: lesson\nslug: a\nlevel: anything\n": nil}},
	} {
		linter := NewFrontmatterLinter(loaded(t, tt.edits...))
		for fields, want := range tt.rows {
			got := said(linter.Lint("Notes/P.md", []byte("---\ncreated: 2026-01-01\n"+fields+"---\nBody.\n")))
			if diff := cmp.Diff(want, got, sorted); diff != "" {
				t.Errorf("contract edits %q\n%s(-want +got):\n%s", tt.edits, fields, diff)
			}
		}
	}
}

// TestFrontmatterThatCannotBeRead holds each way a block fails to its own
// reason. A folder with no rules is told only of a block that is broken.
func TestFrontmatterThatCannotBeRead(t *testing.T) {
	t.Parallel()

	const noBlock, bad, unclosed, toml = "body\n", "---\ntype: [\n---\n", "---\ntype: note\n--\n\nbody\n", "+++\ntype = 1\n+++\n"
	strict := loaded(t, "frontmatter_optional = true", "frontmatter_optional = false")
	for _, tt := range []struct {
		contract *schema.Contract
		want     map[string]string
	}{
		{nil, map[string]string{noBlock: "", bad: "is not valid YAML", unclosed: "opens on line 1 and never closes", toml: "", "---\ntype: bogus\n---\n": ""}},
		{loaded(t), map[string]string{noBlock: "", toml: ""}},
		{strict, map[string]string{noBlock: "is missing", bad: "is not valid YAML", unclosed: "opens on line 1 and never closes", toml: "is TOML between +++ lines, and only YAML between --- lines is read"}},
	} {
		for data, want := range tt.want {
			var got string
			all := NewFrontmatterLinter(tt.contract).Lint("N.md", []byte(data))
			if len(all) == 1 {
				got = strings.TrimPrefix(all[0].Message, "frontmatter ")
			}
			if got != want || len(all) > 1 {
				t.Errorf("%q says %q in %d findings, want %q", data, got, len(all), want)
			}
		}
	}
}

// TestTheDomainIsTheFolder holds a note's domain to the first folder under a
// declared root, however its name is composed.
func TestTheDomainIsTheFolder(t *testing.T) {
	t.Parallel()

	const composed, decomposed, other = "\u304c\u3044", "\u304b\u3099\u3044", "\u304e\u3099"
	linter := NewFrontmatterLinter(loaded(t, `domain_from = ["Concepts"]`, `domain_from = ["Concepts", "Writing/lessons"]`,
		`domain = ["golang", "japanese", "meta"]`, `domain = ["golang", "`+composed+`"]`))
	for path, want := range map[string][]string{
		"Concepts/golang/A.md":             nil,
		"Concepts/rust/A.md":               {"schema.enum domain rust"},
		"Writing/lessons/rust/deep/A.md":   {"schema.enum domain rust"},
		"Writing/lessons/Overview.md":      nil,
		"Writing/essays/rust/A.md":         nil,
		"Concepts/" + decomposed + "/A.md": nil,
		"Concepts/" + other + "/A.md":      {"schema.enum domain " + other},
	} {
		if diff := cmp.Diff(want, said(linter.Lint(path, []byte("---\ntype: note\ncreated: 2026-01-01\n---\n")))); diff != "" {
			t.Errorf("%s (-want +got):\n%s", path, diff)
		}
	}
	if got := NewFrontmatterLinter(loaded(t, "domain = [\"golang\", \"japanese\", \"meta\"]\n", "")).Lint("Concepts/rust/A.md", []byte("---\ntype: note\ncreated: 2026-01-01\n---\n")); len(got) != 0 {
		t.Errorf("a folder that lists no domains is told %v", said(got))
	}
}

// TestAliasesReadAsThePageReadsThem holds the two readers of one block to one
// answer: a name the check resolves and the page does not would be reported as
// a working link.
func TestAliasesReadAsThePageReadsThem(t *testing.T) {
	t.Parallel()

	for _, written := range []string{
		"Solo Name", `"Solo Name"`, "'Solo Name'", "[Solo Name]", "\n  - First\n  - Second", "First, Second", "[First, 7, true, Second]",
		"\n  - [Inner]", "[]", "", "null", "NULL", "2026-11-27", "1_000", "0b101", "0x-1", "7", "true", "yes", "\n  key: value",
		">\n  Folded name", "|\n  Literal name",
	} {
		data := []byte("---\naliases: " + written + "\n---\nbody\n")
		if diff := cmp.Diff(vault.Parse("a.md", data).Aliases(), parseNote("a.md", data, nil).aliases, cmpopts.EquateEmpty()); diff != "" {
			t.Errorf("aliases: %s (-page +check):\n%s", written, diff)
		}
	}
}
