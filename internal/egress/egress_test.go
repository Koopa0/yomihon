package egress_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

const rules = "[privacy]\nnever_egress_dirs = [\"Private\", \"AI\", \"Caf\u00e9\"]\n"

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// folder is a folder whose rules file, if any, is the one given.
func folder(t *testing.T, rules string) (reader *vault.Reader, root string) {
	t.Helper()
	root = t.TempDir()
	writeFile(t, root, "README.md", "# Title\n")
	if rules != "" {
		writeFile(t, root, schema.ContractRelPath, rules)
	}
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	})
	return reader, root
}

func open(t *testing.T, rules string) (gate *egress.Gate, root string) {
	t.Helper()
	reader, root := folder(t, rules)
	gate, err := egress.Open(t.Context(), reader, wikilinks)
	if err != nil {
		t.Fatalf("egress.Open() error = %v", err)
	}
	return gate, root
}

var wikilink = regexp.MustCompile(`(?:\[\[|\{\{)([^\]|#}]+)[^\]}]*(?:\]\]|\}\})`)

// wikilinks stands for the judge's extractor, which cmd/yomihon's tests of
// withheld ground run. It reads {{name}} too, which only an extractor would.
func wikilinks(text string) []string {
	var links []string
	for _, match := range wikilink.FindAllStringSubmatch(text, -1) {
		links = append(links, match[1])
	}
	return links
}

func TestTheRulesFileDecidesWhatMayBeSaid(t *testing.T) {
	t.Parallel()
	governed, _ := open(t, rules)
	free, _ := open(t, "")
	if governed.WithoutRules() || !free.WithoutRules() {
		t.Error("WithoutRules() does not tell a folder with a rules file from one with none")
	}
	for _, tt := range []struct {
		rel            string
		governed, free bool
	}{
		{"Notes/Plain.md", true, true},
		{"PrivateNotes/A.md", true, true},
		{"Notes/Private/A.md", true, true},
		{"Private", false, true},
		{"private/secret.md", false, true},
		{"Private/Deep/B.md", false, true},
		{"", false, false},
		{"../Outside.md", false, false},
		{"/abs.md", false, false},
		{`Back\slash.md`, false, false},
	} {
		if got := governed.Allows(tt.rel); got != tt.governed {
			t.Errorf("Allows(%q) = %t, want %t", tt.rel, got, tt.governed)
		}
		if got := free.Allows(tt.rel); got != tt.free {
			t.Errorf("Allows(%q) with no rules file = %t, want %t", tt.rel, got, tt.free)
		}
	}
}

// TestRulesThatCannotBeUsedLetNothingOut asks both ways in: Open, for a caller
// with an output to seal, and Allowed, for one that asks about a note.
func TestRulesThatCannotBeUsedLetNothingOut(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, rules string
		want        error
	}{
		{"none", "", nil},
		{"rules that withhold elsewhere", rules, nil},
		{"rules that do not decode", "[malformed\n", egress.ErrUnavailable},
		{"rules with a key nothing reads", "schema_version = \"1\"\n" + rules, egress.ErrUnavailable},
		{"rules that declare no privacy", "[types.malformed]\n", egress.ErrUndeclared},
	} {
		reader, _ := folder(t, tt.rules)
		_, err := egress.Open(t.Context(), reader, wikilinks)
		if !errors.Is(err, tt.want) || (tt.want != nil && !errors.Is(err, egress.ErrUnavailable)) {
			t.Errorf("%s: Open() error = %v, want %v", tt.name, err, tt.want)
		}
		if err != nil && (strings.Contains(err.Error(), "malformed") || strings.Contains(err.Error(), "schema_version")) {
			t.Errorf("%s: the refusal quotes the rules file: %v", tt.name, err)
		}
		if got := egress.Allowed(t.Context(), reader, "README.md"); got != (tt.want == nil) {
			t.Errorf("%s: Allowed(README.md) = %t", tt.name, got)
		}
	}
	reader, _ := folder(t, rules)
	if egress.Allowed(t.Context(), reader, "Private/README.md") {
		t.Error("Allowed() lets out a note the rules file withholds")
	}
}

func TestSealRefusesOnceTheRulesFileIsNotTheOneItWasOpenedOn(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, before, at, after string
		want                    error
	}{
		{"rewritten", rules, schema.ContractRelPath, "[privacy]\nnever_egress_dirs = []\n", egress.ErrUnavailable},
		{"removed", rules, schema.ContractRelPath, "", egress.ErrUnavailable},
		{"put there", "", schema.ContractRelPath, rules, egress.ErrUnavailable},
		{"put in a folder inside", "", "Later/" + schema.ContractRelPath, rules, egress.ErrRulesFileNearby},
	} {
		gate, root := open(t, tt.before)
		data := []byte("before")
		sealed, err := gate.Seal(data)
		if err != nil {
			t.Fatalf("Seal() before the rules file was %s error = %v", tt.name, err)
		}
		copy(data, "CHANGED")
		if tt.after == "" {
			if err = os.Remove(filepath.Join(root, filepath.FromSlash(tt.at))); err != nil {
				t.Fatal(err)
			}
		} else {
			writeFile(t, root, tt.at, tt.after)
		}
		refused, err := gate.Seal([]byte("Private/Secret.md"))
		if !errors.Is(err, tt.want) {
			t.Errorf("Seal() after the rules file was %s error = %v, want %v", tt.name, err, tt.want)
		}
		var out bytes.Buffer
		for _, payload := range []egress.Payload{sealed, refused} {
			if _, err := payload.WriteTo(&out); err != nil {
				t.Fatal(err)
			}
		}
		if out.String() != "before" {
			t.Errorf("the payloads wrote %q, want the bytes sealed before and nothing of the refused one", out.String())
		}
	}
}

// names resolves one name to a note the way the reading generation does: any
// other target is read as a path, with and without the note extension.
type names struct{}

func (names) OutsideScan(rel string) bool { return rel == "Ignored.md" }

func (names) NameWithin(target string, allowed func(rel string) bool) bool {
	switch target {
	case "Secret plan", "Secret plan.md":
		return allowed("Private/Secret plan.md")
	default:
		return allowed(target) && allowed(target+".md")
	}
}

// TestSpellsFindsWithheldGroundInTheWordsOfATitle walks the ways a person or a
// page still reads a withheld folder, or a link to a note in one, in words
// that do not hold its path as it is written.
func TestSpellsFindsWithheldGroundInTheWordsOfATitle(t *testing.T) {
	t.Parallel()
	gate, _ := open(t, rules)
	for _, text := range []string{
		// The folder as a name before a slash, in any syntax.
		"see Private/x", "PRIVATE/x", "semi-Private/x", "(AI/x)", `Private\x`, "[x](Private/(a)/x.md)",
		// Letters and slashes written another way.
		"Pri%76ate/x", "Pri%2576ate/x", "Private%2Fx", "&#80;rivate&#x2F;x",
		"\uff30\uff52\uff49\uff56\uff41\uff54\uff45\uff0fx", "Private\u2215x", "Private\u2044x", "Private\u29f8x", "Private\u2571x",
		// Characters that draw nothing, or only a mark on a letter.
		"Pri\u200bvate/x", "Pri\u200dvate\ufeff/x", "Pri\u200evate/x", "Pri\u2062vate/x", "Pri\U000e0041vate/x", "Pri\ufe0fvate/x",
		"Pri\u034fvate/x", "Pri\u115fvate/x", "Pri\u0307vate/x", "\u3164AI/x", "Cafe\u0301/x", "Cafe\ufe0f\u0301/x",
		// What an address drops when it is read.
		"Pri\tvate/x", "Pri&Tab;vate/x", "Pri&NewLine;vate/x",
		// A name with no folder, in every way a link is written.
		"{{Secret plan}}", "[[Secret plan]]", "`[[Secret plan]]`", `\[[Secret plan]]`, "![[ Secret plan |alias]]", "[[Secret plan#Hidden heading|the plan]]", "[[Secret plan^block]]",
		"[[a [[Secret plan]]", "|[[Secret plan\\|alias]]|",
		"[x](Secret%20plan.md)", "[x](<Secret plan.md>)", `![x](Secret%20plan.md#part "t")`, "[x]( Secret%20plan.md?q)",
		"[x][r]\n\n[r]: <Secret plan.md>", "[r]\n\n  [r]: Secret%20plan.md \"t\"",
		`<a href="Secret plan.md">x</a>`, `<IMG SRC='Secret%20plan.md'>`, "<a href=Secret%20plan.md>x</a>",
	} {
		if !gate.Spells(text, "", names{}) {
			t.Errorf("Spells(%q) = false, want true", text)
		}
	}
	for _, text := range []string{
		"", "A heading", "Private matters", "PrivateNotes/x", "OpenAI/x", "MAI/x", "x\u200bAI/x", "Pri\nvate matters",
		"Secret plan", "[[Plain]]", "[x](Plain.md)", `<a href="Plain.md">x</a>`, "[r]: Plain.md", "[[Secret\nplan]]",
	} {
		if gate.Spells(text, "", names{}) {
			t.Errorf("Spells(%q) = true, want false", text)
		}
	}
	// A heading arrives as the page shows it, so its link is read in the body.
	if !gate.Spells("About Secret Plan", "## About [[Secret plan]]", names{}) || gate.Spells("About Plain", "[[Plain]]", names{}) || gate.Spells("About", "[[Secret plan]]", names{}) {
		t.Error("Spells() does not find in the words the withheld name the body links, and no other")
	}
}

func TestReadableAsksWhatTheScanLeftOutAsWellAsWhatIsWithheld(t *testing.T) {
	t.Parallel()
	gate, _ := open(t, rules)
	readable := gate.Readable(names{})
	if !readable("Notes/Plain.md") || readable("Ignored.md") || readable("Private/A.md") {
		t.Error("Readable() lets out what the scan or the rules leave out, or keeps back what neither does")
	}
}
