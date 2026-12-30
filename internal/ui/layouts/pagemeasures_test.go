package layouts

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// A page is one of a few shapes, and each shape is a named line length. Five
// different measures, one of them named and four written as literals, is how a
// reader came to get a different line for the same kind of prose on every page.
// These three tests hold the count: the measures that exist, the shells that
// take one, and the absence of a sixth written as a number somewhere else.

const (
	stylesheetDir  = "../../../assets/css"
	componentsPath = stylesheetDir + "/components.css"
)

// TestThePageMeasuresAreTheNamedOnes fails the moment a fourth measure is
// declared, a named one is renamed, or one changes value — whichever stylesheet
// it is written in. A measure declared in a second sheet would otherwise be
// invisible to a check that only read the token file. The reading measure is
// declared once for each of the reader's three text sizes and once more for an
// article tagged as Latin text, and all four values are held, so a fifth
// declaration of it anywhere is a change this fails on too.
func TestThePageMeasuresAreTheNamedOnes(t *testing.T) {
	t.Parallel()

	want := map[string][]string{
		"--measure-answer": {"720px"},
		"--measure-bench":  {"1084px"},
		"--measure-list":   {"884px"},
		"--measure-read":   {"660px", "700px", "740px", "calc(var(--fs-ed-17) * 31)"},
	}

	sheets := handWrittenStylesheets(t)
	got := map[string][]string{}
	pattern := regexp.MustCompile(`(--measure-[a-z0-9-]*)\s*:\s*([^;}]+)`)
	for _, sheet := range sheets {
		source, err := os.ReadFile(sheet) // #nosec G304 -- sheet came from walking the fixed stylesheetDir constant, not from any input outside this test
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", sheet, err)
		}
		for _, match := range pattern.FindAllStringSubmatch(withoutComments(string(source)), -1) {
			got[match[1]] = append(got[match[1]], strings.TrimSpace(match[2]))
		}
	}
	for name := range got {
		slices.Sort(got[name])
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the declared page measures differ from the named ones (-want +got):\n%s", diff)
	}
}

// TestEveryPageShellTakesItsOwnMeasure holds the other direction: a shell whose
// box stopped resolving from a measure — moved to a character count, say, or to
// a literal — would leave both of the other tests green while the reader got a
// different line. The settings page is the one shell with two: the bench
// where its two columns fit side by side, and the reading measure where they
// stack.
func TestEveryPageShellTakesItsOwnMeasure(t *testing.T) {
	t.Parallel()

	shells := []struct {
		class    string
		measures []string
	}{
		{class: ".y-article", measures: []string{"var(--measure-read)"}},
		{class: ".y-healthpage", measures: []string{"var(--measure-list)"}},
		{class: ".y-home", measures: []string{"var(--measure-list)"}},
		{class: ".y-prefs", measures: []string{"var(--measure-read)", "var(--measure-bench)"}},
		{class: ".y-recovery", measures: []string{"var(--measure-read)"}},
		{class: ".y-searchpage", measures: []string{"var(--measure-list)"}},
		{class: ".y-syl", measures: []string{"var(--measure-read)"}},
	}

	rules := componentRules(t)
	for _, shell := range shells {
		t.Run(shell.class, func(t *testing.T) {
			t.Parallel()
			taken := map[string]bool{}
			for _, rule := range rules {
				if !selectorNames(rule.selector, shell.class) {
					continue
				}
				for _, value := range rule.values("max-width") {
					measure := slices.IndexFunc(shell.measures, func(m string) bool { return strings.Contains(value, m) })
					if measure < 0 {
						t.Errorf("rule %q gives %s a max-width of %q, want one resolving from %v",
							rule.selector, shell.class, value, shell.measures)
						continue
					}
					taken[shell.measures[measure]] = true
				}
			}
			for _, measure := range shell.measures {
				if !taken[measure] {
					t.Errorf("no rule in components.css gives %s a max-width resolving from %s, so at that width its line length is whatever its container is", shell.class, measure)
				}
			}
		})
	}
}

// TestALatinArticleStopsItsTextAtAMeasureOfItsOwn holds the second line length
// the reading column has. The column is sized for Han, and the same width runs
// Latin text to about eighty-five characters, so an article positively tagged
// as something other than Chinese, Japanese or Korean takes a narrower reading
// measure. Three things have to stay true together: the measure is the
// article's, so its title, code and way onward share the text's right edge
// rather than a cap on the paragraphs leaving a second, wider one; it carries
// the whole guard, so an untagged article keeps the safe wide line and a CJK
// one keeps the width its characters were sized to; and it is counted in
// reading ems, so it follows the reader's size choice. The line over a note
// being compared is outside the article and takes the measure with it.
func TestALatinArticleStopsItsTextAtAMeasureOfItsOwn(t *testing.T) {
	t.Parallel()

	const guard = "[lang]:not(:lang(zh)):not(:lang(ja)):not(:lang(ko))"
	count := regexp.MustCompile(`^calc\(var\(--fs-ed-17\) \* (\d+)\)$`)

	declared := 0
	for _, rule := range componentRules(t) {
		for _, value := range rule.values("--measure-read") {
			declared++
			if rule.selector != ".y-article"+guard+", .y-compare__head:has(+ .y-article"+guard+")" {
				t.Errorf("rule %q redeclares the reading measure; want it only on .y-article%s, the article tagged as Latin text, and on the line over one being compared", rule.selector, guard)
			}
			match := count.FindStringSubmatch(value)
			if match == nil {
				t.Errorf("rule %q sets the reading measure to %q; want a count of reading ems, calc(var(--fs-ed-17) * N)", rule.selector, value)
				continue
			}
			ems, err := strconv.Atoi(match[1])
			if err != nil || ems < 29 || ems > 33 {
				t.Errorf("rule %q sets the reading measure to %s reading ems; want 29 to 33, which is 65 to 75 characters of this face on an average line", rule.selector, match[1])
			}
		}
		if strings.Contains(rule.selector, guard) && strings.Contains(rule.selector, ".y-prose") && len(rule.values("max-width")) > 0 {
			t.Errorf("rule %q caps a Latin article's prose on its own, which gives the article a second right edge beside its measure", rule.selector)
		}
	}
	if declared != 1 {
		t.Errorf("components.css redeclares the reading measure %d times, want exactly 1, for the Latin article", declared)
	}
}

// TestNoPageMeasureIsWrittenAsAPixelLiteral names every remaining box in
// components.css that is still a number. Each entry says what that box is, so a
// new number cannot be added without saying what it is, and a page shell cannot
// be given one at all.
func TestNoPageMeasureIsWrittenAsAPixelLiteral(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{
		".y-headermark__said, .y-headerpath__said": "the sentence the header's bookmark and its copy of the path answer with, kept off a phone's edges",
		".y-home__head > p":                        "the desk's opening line",
		".y-kbdhelp":                               "the keyboard-help popover",
		".y-searchsurface":                         "the search box on a wide window",
	}

	for _, rule := range componentRules(t) {
		for _, value := range rule.values("max-width") {
			if !strings.Contains(value, "px") {
				continue
			}
			if _, ok := allowed[rule.selector]; !ok {
				t.Errorf("rule %q sets max-width: %s, a length written as a number; name it in this test or resolve it from a measure",
					rule.selector, value)
			}
		}
	}
}

// handWrittenStylesheets is every sheet a person edits — the same set the
// stylesheet lint reads, which is all of them but the vendored reset.
func handWrittenStylesheets(t *testing.T) []string {
	t.Helper()
	var sheets []string
	err := filepath.WalkDir(stylesheetDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".css" || filepath.Base(path) == "reset.css" {
			return nil
		}
		sheets = append(sheets, path)
		return nil
	})
	if err != nil {
		t.Fatalf("walking %q error = %v", stylesheetDir, err)
	}
	// A search that found a short list would report agreement over sheets it
	// never opened, so the two that carry the shells have to be among them.
	for _, required := range []string{"tokens.css", "components.css"} {
		if !containsBase(sheets, required) {
			t.Fatalf("the stylesheet sweep found %v, which does not include %s; it is reading the wrong tree", sheets, required)
		}
	}
	return sheets
}

func containsBase(paths []string, base string) bool {
	for _, path := range paths {
		if filepath.Base(path) == base {
			return true
		}
	}
	return false
}

// cssRule is one ordinary rule: the selector it was written under, the
// declarations inside it, and the at-rules around it, outermost first. A rule
// nested inside @media or @supports is an ordinary rule too, which is the
// point — a box overridden at one width is still a box.
type cssRule struct {
	selector string
	body     string
	within   []string
}

// values returns every value the rule gives that property, in source order. A
// rule may state one twice; both are answered for.
func (r cssRule) values(property string) []string {
	var out []string
	for declaration := range strings.SplitSeq(r.body, ";") {
		name, value, ok := strings.Cut(declaration, ":")
		if !ok || strings.TrimSpace(name) != property {
			continue
		}
		out = append(out, strings.Join(strings.Fields(value), " "))
	}
	return out
}

// selectorNames answers whether a selector list applies the rule to that class
// on its own, rather than to something inside or beside it. It matches the
// class as a whole term, so .y-article answers and .y-article .y-title does not.
func selectorNames(selector, class string) bool {
	for part := range strings.SplitSeq(selector, ",") {
		if strings.TrimSpace(part) == class {
			return true
		}
	}
	return false
}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

func withoutComments(css string) string {
	return cssComment.ReplaceAllString(css, "")
}

// componentRules parses components.css and refuses to hand back a parse that
// cannot have read it: a sheet of this size holds hundreds of rules, and it
// nests a rule two at-rules deep. A parser that stopped at the first of those
// would report no violations for the best of reasons.
func componentRules(t *testing.T) []cssRule {
	t.Helper()
	source, err := os.ReadFile(componentsPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", componentsPath, err)
	}
	rules := parseRules(t, withoutComments(string(source)), nil)
	if len(rules) < 200 {
		t.Fatalf("the parse of %s found %d rules; a sheet of %d bytes holds many more, so the parser stopped early",
			componentsPath, len(rules), len(source))
	}
	deepest := 0
	for _, rule := range rules {
		if len(rule.within) > deepest {
			deepest = len(rule.within)
		}
	}
	if deepest < 2 {
		t.Fatalf("the parse of %s reached a depth of %d; it holds a rule inside an @supports inside an @media, so nested blocks are not being entered",
			componentsPath, deepest)
	}
	return rules
}

func parseRules(t *testing.T, block string, within []string) []cssRule {
	t.Helper()
	var out []cssRule
	for {
		open := strings.IndexByte(block, '{')
		if open < 0 {
			return out
		}
		prelude := strings.Join(strings.Fields(block[:open]), " ")
		rest := block[open+1:]
		end := closingBrace(rest)
		if end < 0 {
			t.Fatalf("the block opened by %q is never closed", prelude)
		}
		body := rest[:end]
		if strings.HasPrefix(prelude, "@") {
			out = append(out, parseRules(t, body, append(slices.Clone(within), prelude))...)
		} else {
			out = append(out, cssRule{selector: prelude, body: body, within: within})
		}
		block = rest[end+1:]
	}
}

// closingBrace returns the offset of the brace that closes the block this text
// opens in, counting the ones opened inside it.
func closingBrace(block string) int {
	open := 0
	for i := range len(block) {
		switch block[i] {
		case '{':
			open++
		case '}':
			if open == 0 {
				return i
			}
			open--
		}
	}
	return -1
}
