package schema

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const validContract = `[folders]
checked = ["Writing", "Cafe\u0301"]
ignored = ["courses/*/lab"]
templates = ["System/templates"]
journal = "Diary"
domain_from = ["Writing/lessons", "Cafe\u0301"]
skipped_files = ["README.md"]
frontmatter_optional = true

[enums]
type = ["note", "le\u00e7on"]
domain = ["golang"]
level = ["cafe\u0301", "Caf\u00e9"]

[fields]
common = ["type", "aliases", "lang", "created"]
required = ["type", "created"]

[types.study-path]
role = "course"

[types."lec\u0327on"]
role = "lesson"
required = ["slug", "created"]
fields = ["slug", "level", "tags", "verified_on"]
slug_pattern = "^[a-z]+$"

[types.concept]

[types.moc]
role = "map"

[types.thought]
role = "thought"
fields = ["based_on"]

[rules]
concept_requires_provenance = ["based_on", "source_locator"]
planned_gap_marks = ["Gaps"]

[privacy]
never_egress_dirs = ["Private"]
`

func decode(t *testing.T, text string) *Contract {
	t.Helper()
	contract, err := decodeContract([]byte(text), policySource{})
	if err != nil {
		t.Fatalf("decodeContract() error = %v", err)
	}
	return contract
}

// edited is validContract with one line of it changed.
func edited(t *testing.T, from, to string) string {
	t.Helper()
	if got := strings.Count(validContract, from); got != 1 {
		t.Fatalf("validContract holds %q %d times, want once", from, got)
	}
	return strings.Replace(validContract, from, to, 1)
}

// Words are declared composed, a type listed in both places is one type, and
// the type list is enums.type and then the remaining tables.
func TestDecodeKeepsEveryDeclaration(t *testing.T) {
	t.Parallel()
	contract := decode(t, validContract)
	want := Definition{
		Types: []TypeDefinition{
			{Name: "note"},
			{Name: "le\u00e7on", Role: RoleLesson, Required: []string{"slug", "created"}, Fields: []string{"slug", "level", "tags", "verified_on"}, SlugPattern: "^[a-z]+$"},
			{Name: "study-path", Role: RoleCourse},
			{Name: "concept"},
			{Name: "moc", Role: RoleMap},
			{Name: "thought", Role: RoleThought, Fields: []string{"based_on"}},
		},
		Enums: []EnumDefinition{
			{Field: "domain", Values: []string{"golang"}},
			{Field: "level", Values: []string{"caf\u00e9", "Caf\u00e9"}},
		},
		Fields: FieldDefinition{Common: []string{"type", "aliases", "lang", "created"}, Required: []string{"type", "created"}},
		Rules: Rules{
			ConceptRequiresProvenance: []string{"based_on", "source_locator"},
			PlannedGapMarks:           []string{"Gaps"},
			PlannedInlineMarks:        DefaultPlannedInlineMarks(),
		},
		Folders: Folders{
			Checked:             []string{"Writing", "Caf\u00e9"},
			Ignored:             []string{"courses/*/lab"},
			Templates:           []string{"System/templates"},
			Journal:             "Diary",
			DomainFrom:          []string{"Writing/lessons", "Caf\u00e9"},
			SkippedFiles:        []string{"README.md"},
			FrontmatterOptional: true,
		},
	}
	if diff := cmp.Diff(want, contract.Definition()); diff != "" {
		t.Errorf("Definition() mismatch (-want +got):\n%s", diff)
	}
	for field, values := range map[string][]string{
		"type":  {"note", "le\u00e7on", "study-path", "concept", "moc", "thought"},
		"level": {"caf\u00e9", "Caf\u00e9"},
		"lang":  nil,
	} {
		if diff := cmp.Diff(values, contract.EnumValues(field)); diff != "" {
			t.Errorf("EnumValues(%q) mismatch (-want +got):\n%s", field, diff)
		}
	}
	if boundary := contract.ScanBoundary(); !boundary.OutsideScan("courses/C1/lab/main.go") || boundary.OutsideScan("courses/C1/a.md") {
		t.Error("ScanBoundary() does not keep out the ignored folder alone")
	}
	if !contract.SkipsBasename("Notes/README.md") || contract.SkipsBasename("Notes/Kept.md") {
		t.Error("SkipsBasename() does not hold README.md alone")
	}
}

// A key left out takes the default; one written empty declares nothing.
func TestDecodeTellsAnOmittedKeyFromAnEmptyOne(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name        string
		text        string
		gap, inline []string
		demands     bool
	}{
		{"omitted", "", DefaultPlannedGapMarks(), DefaultPlannedInlineMarks(), false},
		{"empty", `[folders]
checked = []
domain_from = []
skipped_files = []
frontmatter_optional = false

[enums]
level = []

[rules]
concept_requires_provenance = []
planned_gap_marks = []
planned_inline_marks = []
`, []string{}, []string{}, true},
	} {
		contract := decode(t, tt.text)
		gap, inline := contract.PlannedMarks()
		if diff := cmp.Diff([][]string{tt.gap, tt.inline}, [][]string{gap, inline}); diff != "" {
			t.Errorf("%s: PlannedMarks() mismatch (-want +got):\n%s", tt.name, diff)
		}
		if got := contract.RequiresFrontmatter(); got != tt.demands {
			t.Errorf("%s: RequiresFrontmatter() = %t, want %t", tt.name, got, tt.demands)
		}
		if !contract.KnowledgeScope().Includes("Anywhere/a.md") {
			t.Errorf("%s: a contract that checks no folder leaves a note out of scope", tt.name)
		}
	}
}

func TestDecodeRefuses(t *testing.T) {
	t.Parallel()
	const (
		common     = `common = ["type", "aliases", "lang", "created"]`
		fields     = `fields = ["slug", "level", "tags", "verified_on"]`
		provenance = `concept_requires_provenance = ["based_on", "source_locator"]`
		domainFrom = `domain_from = ["Writing/lessons", "Cafe\u0301"]`
		checked    = `checked = ["Writing", "Cafe\u0301"]`
		skipped    = `skipped_files = ["README.md"]`
		ignored    = `ignored = ["courses/*/lab"]`
		types      = `type = ["note", "le\u00e7on"]`
		unsafeRoot = "folders.domain_from: unsafe relative directory path"
		overlap    = "folders.domain_from: overlapping roots"
	)
	for _, tt := range []struct{ name, from, to, want string }{
		{"text that is not TOML", `journal = "Diary"`, `journal = ["Diary"`, "expected a comma"},
		{"a value of another type", `journal = "Diary"`, `journal = ["Diary"]`, "incompatible types"},
		{"unknown keys, sorted", "[rules]\n", "[rules]\nzeta = 1\nalpha = 1\n", `unknown keys: "rules.alpha", "rules.zeta"`},

		{"an empty type name", types, `type = [""]`, "types: empty type name"},
		{"a type listed twice", types, `type = ["caf\u00e9", "cafe\u0301"]`, "enums.type: duplicate value"},
		{"a type with two tables", "[types.concept]\n", "[types.\"caf\\u00e9\"]\n[types.\"cafe\\u0301\"]\n", "types: duplicate type"},
		{"an empty enum value", `level = ["cafe\u0301", "Caf\u00e9"]`, `level = [""]`, "enums.level: empty value"},
		{"an enum value twice", `level = ["cafe\u0301", "Caf\u00e9"]`, `level = ["cafe\u0301", "caf\u00e9"]`, "enums.level: duplicate value"},
		{"an enum of no field", `domain = ["golang"]`, `title = ["x"]`, `enums.title: "title" is not a field yomihon defines or derives`},

		{"a common field twice", common, `common = ["lang", "lang"]`, "fields.common: duplicate value"},
		{"a derived name in common", common, `common = ["type", "title"]`, `fields.common: "title" is not a field yomihon defines`},
		{"a field required twice", `required = ["type", "created"]`, `required = ["type", "type"]`, "fields.required: duplicate value"},
		{"a required field not in common", `required = ["type", "created"]`, `required = ["slug"]`, `fields.required: "slug" is not listed`},
		{"a type's field of no definition", fields, `fields = ["slug", "status"]`, `fields: "status" is not a field yomihon defines`},
		{"a type requiring a field twice", `required = ["slug", "created"]`, `required = ["slug", "slug"]`, "required: duplicate value"},
		{"a type requiring a field it does not list", `required = ["slug", "created"]`, `required = ["based_on"]`, `required: "based_on" is not listed`},
		{"a lesson type without slug", "required = [\"slug\", \"created\"]\n" + fields, `fields = ["level"]`, "the lesson role needs slug"},
		{"a thought type without based_on", `fields = ["based_on"]`, `fields = ["lang"]`, "the thought role needs based_on"},
		{"a slug pattern on a type without slug", "[types.concept]\n", "[types.concept]\nslug_pattern = \"a\"\n", "does not list slug"},
		{"a slug pattern that does not compile", `slug_pattern = "^[a-z]+$"`, `slug_pattern = "["`, "invalid regular expression"},

		{"provenance named twice", provenance, `concept_requires_provenance = ["based_on", "based_on"]`, "concept_requires_provenance: duplicate value"},
		{"provenance by a derived name", provenance, `concept_requires_provenance = ["title"]`, `"title" is a field yomihon builds in or derives`},
		{"provenance by a derived folder", provenance, `concept_requires_provenance = ["domain"]`, `"domain" is a field yomihon builds in or derives`},
		{"provenance by a built-in name", provenance, `concept_requires_provenance = ["draft"]`, `"draft" is a field yomihon builds in or derives`},
		{"a concept type without provenance", provenance, `concept_requires_provenance = []`, "must not be empty"},
		{"an empty heading mark", `planned_gap_marks = ["Gaps"]`, `planned_gap_marks = [""]`, "planned_gap_marks: empty value"},
		{"an empty inline mark", `planned_gap_marks = ["Gaps"]`, `planned_inline_marks = [""]`, "planned_inline_marks: empty value"},

		{"a domain root twice", domainFrom, `domain_from = ["A", "A"]`, "folders.domain_from: duplicate value"},
		{"an absolute domain root", domainFrom, `domain_from = ["/A"]`, unsafeRoot},
		{"a domain root above the vault", domainFrom, `domain_from = ["A/.."]`, unsafeRoot},
		{"a domain root with a dot step", domainFrom, `domain_from = ["A/."]`, unsafeRoot},
		{"a domain root with a trailing slash", domainFrom, `domain_from = ["A/"]`, unsafeRoot},
		{"a domain root with a backslash", domainFrom, `domain_from = ["A\\b"]`, unsafeRoot},
		{"a domain root with a NUL", domainFrom, `domain_from = ["A\u0000"]`, unsafeRoot},
		{"a domain root inside another", domainFrom, `domain_from = ["\u03a3/b", "C", "\u03c2"]`, overlap},
		{"a domain root around another", domainFrom, `domain_from = ["\u03c2", "C", "\u03a3/b"]`, overlap},
		{"a checked folder twice", checked, `checked = ["A", "A"]`, "folders.checked: duplicate value"},
		{"a checked folder that is a path", checked, `checked = ["A/b"]`, "folders.checked: unsafe top-level component"},
		{"a skipped file twice", skipped, `skipped_files = ["A.md", "A.md"]`, "folders.skipped_files: duplicate value"},
		{"a skipped file that is a path", skipped, `skipped_files = ["A/b.md"]`, "folders.skipped_files: invalid basename"},
		{"an ignored folder twice", ignored, `ignored = ["A", "A"]`, "folders.ignored: duplicate value"},
		{"an ignored folder that is no pattern", ignored, `ignored = ["../A"]`, `folders.ignored: pattern "../A" climbs out`},

		// Two spellings the decoder binds to one field have no fixed winner.
		{"tables that fold together", "[rules]\n", "[Folders]\n[rules]\n", `"Folders" and "folders"`},
		{"keys that fold together", common, common + "\n\"\u017fEEN\" = 1\n\"seen\" = 1", "\"fields.seen\" and \"fields.\u017fEEN\""},
		{"keys that fold in a row", "[rules]\n", "[[rows]]\na = 1\nA = 2\n[rules]\n", `"rows.A" and "rows.a"`},
		{"keys that fold in an inline row", "[rules]\n", "[more]\nrows = [{a = 1, A = 2}]\n[rules]\n", `"more.rows.A" and "more.rows.a"`},
		{"keys that only lowercase together", common, common + "\n\"\u0130x\" = 1\nix = 1", "unknown keys"},
		{"keys that fold in two rows", "[rules]\n", "[[rows]]\na = 1\n[[rows]]\nA = 2\n[rules]\n", "unknown keys"},
	} {
		_, err := decodeContract([]byte(edited(t, tt.from, tt.to)), policySource{})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: decodeContract() error = %v, want it to say %q", tt.name, err, tt.want)
		}
	}
}

// The decoder's cost grows with the length of the key path, so a contract past
// a bound is refused before the decoder sees it. The strings are the ways one
// could hide the structure around it.
func TestDecodeRefusesACostlyContract(t *testing.T) {
	t.Parallel()
	const past = maxContractDepth + 1
	nest := func(opener, leaf, closer string, n int) string {
		return "[extra]\nx = " + strings.Repeat(opener, n) + leaf + strings.Repeat(closer, n) + "\n"
	}
	long := strings.Repeat("k", maxContractPathBytes)
	for _, tt := range []struct{ name, extra string }{
		{"inline tables", nest("{a = ", "1", "}", past)},
		{"arrays", nest("[", "1", "]", past)},
		{"a dotted key", "[extra]\n" + strings.Repeat("a . ", past) + "a = 1\n"},
		{"a quoted dotted key", "[extra]\n" + strings.Repeat(`"a".`, past) + "a = 1\n"},
		{"a table header", "[" + strings.Repeat("a.", past) + "a]\n"},
		{"closers in a basic string", nest(`{s = "\"]}", a = `, "1", "}", past)},
		{"closers in a multi-line string", nest(`{s = """\"""]}""""", a = `, "1", "}", past)},
		{"closers in a multi-line literal", nest(`{s = ''']}'''', a = `, "1", "}", past)},
		{"a backslash ending a literal", nest(`{s = '\', a = `, "1", "}", past)},
		{"closers in comments", nest("[ # ]]]]\n", "1", "]", past)},
		{"long keys opening nested tables", nest("{"+strings.Repeat("k.", 4)+"k = ", "1", "}", 8)},
		{"the same inside an array", nest("[{"+strings.Repeat("k.", 4)+"k = ", "1", "}]", 8)},
		{"a long header above a long key", "[" + strings.Repeat("h.", 19) + "h]\n" + strings.Repeat("k.", 19) + "k = 1\n"},
		{"a header part of many bytes", "[extra." + long + "]\n"},
		{"a quoted key of many bytes", "[extra]\n\"" + long + "\" = 1\n"},
		{"a key of many bytes opening a table", "[extra]\nx = { " + long + " = { a = 1 } }\n"},
		{"the same after a carriage return", "[extra]\nx = 1\r" + long + " = 1\n"},
	} {
		if _, err := decodeContract([]byte(validContract+tt.extra), policySource{}); !errors.Is(err, errContractTooDeep) {
			t.Errorf("%s: decodeContract() error = %v, want the depth refusal", tt.name, err)
		}
	}
	padding := strings.Repeat("# a comment\n", maxContractBytes/12)
	if _, err := decodeContract([]byte(validContract+padding), policySource{}); !errors.Is(err, errContractTooLarge) {
		t.Errorf("decodeContract() of a contract past the size bound = %v, want the size refusal", err)
	}

	for _, tt := range []struct{ name, extra string }{
		{"arrays at the bound", nest("[", "1.5, 2.5", "]", maxContractDepth)},
		{"a dotted key at the bound", "[extra]\n" + strings.Repeat("a.", maxContractPath-2) + "a = 1\n"},
		{"inline tables at the bound", nest("{a = ", "07:32:00.5, b = +1.5", "}", maxContractPath-2)},
		{"a key of bytes at the bound", "[extra]\n" + long[len("extra"):] + "=1\n"},
		{"brackets and dots in text", "# " + strings.Repeat("[{a.", 200) + "\nx = \"" + strings.Repeat("[{a.", 200) + "\"\n"},
	} {
		if err := checkContractDepth([]byte(tt.extra)); err != nil {
			t.Errorf("%s: checkContractDepth() = %v, want nil", tt.name, err)
		}
	}
}

// FuzzDecodeContract looks for bytes that panic the decoder, or whose outcome
// depends on map order between two decodes.
func FuzzDecodeContract(f *testing.F) {
	for _, seed := range []string{
		"", validContract, "not = [valid", "unknown = true\n" + validContract, "a = 1\nA = 2\n" + validContract,
		"rows = [{a = 1, A = 2}]\n", "[enums.status]\n72=\"\"\n0=\"\"",
		strings.Replace(validContract, `role = "course"`, `role = "unknown"`, 1),
		strings.Replace(validContract, `role = "course"`, `role = "lesson"`, 1),
		strings.Replace(validContract, `journal = "Diary"`, `journal = "../Diary"`, 1),
		strings.Replace(validContract, `["Private"]`, `"Private"`, 1),
	} {
		f.Add([]byte(seed))
	}
	outcome := func(data []byte) string {
		c, err := decodeContract(data, policySource{})
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("%+v %+v %+v %+v %+v", c.Definition(), c.NavigationRoles().Claim(), c.ArtifactPolicy().Claim(), c.PrivacyPolicy().Claim(), c.JournalDir().Claim())
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if first, second := outcome(data), outcome(data); first != second {
			t.Errorf("two decodes of the same bytes differ:\nfirst:  %s\nsecond: %s", first, second)
		}
	})
}
