package wording

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestFromAcceptLanguageTakesTheHigherRankedOfTheTwo(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]Lang{
		"":                        ZhHant,
		"*":                       ZhHant,
		"english":                 ZhHant,
		"EN-gb":                   En,
		"zh-TW,zh;q=0.9,en;q=0.8": ZhHant,
		"en;q=0.9,zh-TW;q=0.5":    En,
		"ja,en;q=0.8":             En,
		"en;q=0":                  ZhHant,
		"en;q=abc":                ZhHant,
		"zh-CN;q=0.5,en;q=0.5":    ZhHant,
		"en;q=0.5,zh;q=0.5":       En,
	} {
		if got := FromAcceptLanguage(header); got != want {
			t.Errorf("FromAcceptLanguage(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestKnownAcceptsOnlyTheTwoSpokenLanguages(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]bool{"zh-Hant": true, "en": true, "zh": false, "en-GB": false, "EN": false, "ja": false, "": false} {
		got, known := Known(value)
		if known != want || known && string(got) != value || !known && got != ZhHant {
			t.Errorf("Known(%q) = %q, %v, want known = %v", value, got, known, want)
		}
	}
}

var directive = regexp.MustCompile(`%(?:%|[-+# 0]*\d*(?:\.\d+)?(?:\[(\d+)\])?([a-zA-Z]))`)

// operands says which argument a format reads as what, so that two languages
// that put the same values in a different order can be compared.
func operands(format string) map[int]string {
	kinds, next := map[int]string{}, 1
	for _, m := range directive.FindAllStringSubmatch(format, -1) {
		if m[2] == "" {
			continue
		}
		if m[1] != "" {
			next = int(m[1][0] - '0')
		}
		kinds[next] += map[string]string{"s": "string ", "q": "string ", "v": "string ", "d": "int "}[m[2]]
		next++
	}
	return kinds
}

// A phrase is made of two strings, so the compiler sees that both are there but
// not that both say something, nor that both take the values the page gives
// them. Either fault would be printed into a page in one language only.
func TestEveryPhraseSaysTheSameInBothLanguages(t *testing.T) {
	t.Parallel()
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	phrases, taking := 0, 0
	for _, source := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), source, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 {
				return true
			}
			if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "both" {
				return true
			}
			var said [2]string
			for i, arg := range call.Args {
				literal, ok := arg.(*ast.BasicLit)
				if !ok {
					t.Errorf("%s: a phrase is built from something other than two written strings", source)
					return true
				}
				if said[i], err = strconv.Unquote(literal.Value); err != nil {
					t.Fatal(err)
				}
			}
			phrases++
			if (strings.TrimSpace(said[0]) == "") != (strings.TrimSpace(said[1]) == "") {
				t.Errorf("%s: %q is written in one language only", source, said)
			}
			zh, en := operands(said[0]), operands(said[1])
			if len(zh) > 0 {
				taking++
			}
			if diff := cmp.Diff(zh, en); diff != "" {
				t.Errorf("%s: %q take different values (-zh-Hant +en):\n%s", source, said, diff)
			}
			return true
		})
	}
	if phrases < 100 || taking == 0 {
		t.Fatalf("read %d phrases, %d of them taking a value; the walk above read almost nothing", phrases, taking)
	}
}

func text(parts []SchemaPart) string {
	var said strings.Builder
	for _, part := range parts {
		if part.Code {
			said.WriteString("`" + part.Text + "`")
			continue
		}
		said.WriteString(part.Text)
	}
	return said.String()
}

// The parser's own words are shown for a fault in the file, and are kept back
// where they would describe the parser instead: only the prefix the reader's
// file cannot write decides which.
func TestAFrontmatterFaultIsExplainedByItsCause(t *testing.T) {
	t.Parallel()
	const invalid = "frontmatter is not valid YAML: yaml: "
	for diagnostic, shown := range map[string]bool{
		invalid + "line 2: mapping values are not allowed in this context":                            true,
		invalid + "line 4: mapping key \"" + invalid + "runtime error: <script>&\" already defined":   true,
		invalid + "line 4: mapping key \"" + invalid + "invalid map key:\" already defined at line 3": true,
		"yaml: runtime error: hash of unhashable type []interface {}":                                 true,
		invalid + "runtime error: hash of unhashable type []interface {}":                             false,
		invalid + `invalid map key: map[string]interface {}{"a":1}`:                                   false,
	} {
		summary, detail := FrontmatterExplanation(En, diagnostic)
		if (detail == diagnostic) != shown || summary == "" {
			t.Errorf("FrontmatterExplanation(%q) = %q, %q, want the parser's words shown = %v", diagnostic, summary, detail, shown)
		}
		if got := text(SchemaSentence(En, "schema.frontmatter", "", diagnostic)); strings.Contains(got, "`"+diagnostic+"`") != shown {
			t.Errorf("SchemaSentence(%q) = %q, want the parser's words shown = %v", diagnostic, got, shown)
		}
	}
	if got := text(SchemaSentence(En, "schema.frontmatter", "", "")); !strings.Contains(got, "no frontmatter block") {
		t.Errorf("a missing block is explained as %q", got)
	}
	const invented = "schema.not_a_rule_anyone_wrote"
	if got := text(SchemaSentence(En, invented, "", "")); !strings.Contains(got, invented) {
		t.Errorf("a rule with no sentence of its own says %q, want it to name the rule", got)
	}
}

// Rules that list no value are not the same as rules that could not be read.
func TestAllowedValuesAreListedInTheReadersPunctuation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		lang   Lang
		values []string
		want   string
	}{
		{ZhHant, []string{"draft", "ready"}, " 允許的 `status` 值：`draft`、`ready`。"},
		{En, []string{"draft", "ready"}, " Allowed `status` values: `draft`, `ready`."},
		{En, []string{}, " Allowed `status` values: none."},
		{En, nil, ""},
	} {
		if got := text(AllowedEnumValues(tt.lang, "status", tt.values)); got != tt.want {
			t.Errorf("AllowedEnumValues(%s, %q) = %q, want %q", tt.lang, tt.values, got, tt.want)
		}
	}
}

func TestScanningProgressGroupsTheCounts(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		lang        Lang
		done, total int
		want        string
	}{
		{ZhHant, 0, 2413, "0 / 2,413 個檔案"},
		{En, 999, 12345678, "999 / 12,345,678 files"},
	} {
		if got := ScanningProgress(tt.lang, tt.done, tt.total); got != tt.want {
			t.Errorf("ScanningProgress(%s, %d, %d) = %q, want %q", tt.lang, tt.done, tt.total, got, tt.want)
		}
	}
}

func TestJoinGuideSpacesTwoSentencesByTheirLanguage(t *testing.T) {
	t.Parallel()
	state, step := both("甲。", "One."), both("乙。", "Two.")
	if zh, en := JoinGuide(state, step, ZhHant), JoinGuide(state, step, En); zh != "甲。乙。" || en != "One. Two." {
		t.Errorf("JoinGuide() = %q and %q", zh, en)
	}
}
