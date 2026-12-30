package judge

import (
	"strings"
	"testing"
)

func link(path string, line int, target string) Finding {
	return Finding{
		RuleID: RuleLinkBroken, Severity: SeverityWarn, Path: path, Line: &line, Target: &target,
		Message: "[[" + target + "]] resolves to no note",
	}
}

// An author reads the report to go and mend what it names, so each line says
// the rule that --deny takes and the line to open, and a folded one says there
// are more.
func TestAReportSaysTheRuleAndThePlaceOfEachFinding(t *testing.T) {
	t.Parallel()
	once := link("Notes/One.md", 19, "Nobody wrote this")
	missing := func(field string) Finding {
		return Finding{RuleID: RuleSchemaRequired, Severity: SeverityError, Path: "Notes/Bare.md", Field: &field, Message: field + " is missing"}
	}
	folded := []Finding{link("Notes/A.md", 3, "Twice"), link("Notes/B.md", 7, "Twice")}
	for _, tt := range []struct {
		name            string
		findings        []Finding
		human, markdown []string
	}{
		{
			"one finding", []Finding{once},
			[]string{"1 finding: ", "  [warn] link.broken  [[Nobody wrote this]] resolves to no note  (Notes/One.md:19)\n"},
			[]string{"1 finding — ", "- `warn` `link.broken` [\\[Nobody wrote this]\\] resolves to no note — Notes/One.md:19\n"},
		},
		{
			"one target from two notes", folded,
			[]string{"2 findings: ", "(Notes/A.md:3, and 1 more place)\n"},
			[]string{"2 findings — ", " — Notes/A.md:3, and 1 more place\n"},
		},
		{
			"two fields one note lacks", []Finding{missing("slug"), missing("lang")},
			[]string{"schema.required  slug is missing  (Notes/Bare.md)\n", "schema.required  lang is missing  (Notes/Bare.md)\n"},
			[]string{"`schema.required` slug is missing — Notes/Bare.md\n", "`schema.required` lang is missing — Notes/Bare.md\n"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, report := range []struct {
				text string
				want []string
			}{{humanReport(tt.findings, nil), tt.human}, {markdownReport(tt.findings, nil), tt.markdown}} {
				for _, want := range report.want {
					if !strings.Contains(report.text, want) {
						t.Errorf("the report lacks %q:\n%s", want, report.text)
					}
				}
			}
		})
	}
}

// A target is a note's own words, and the markdown report shows it as code. A
// backtick in it does not end the code: what follows would be read as Markdown,
// and a link in it would be one the vault never wrote.
func TestTheMarkdownReportKeepsATargetInsideItsCode(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, target, want string }{
		{"no backtick", "Plain", "- **×2** `[[Plain]]` (broken)"},
		{"one", "x`<b>bold</b>", "- **×2** ``[[x`<b>bold</b>]]`` (broken)"},
		{"a run of two beside one", "x``y`[[Injected", "- **×2** ```[[x``y`[[Injected]]``` (broken)"},
		{"a pair around a link", "foo`[[Injected]]`bar", "- **×2** ``[[foo`[[Injected]]`bar]]`` (broken)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			report := markdownReport([]Finding{link("Notes/A.md", 1, tt.target), link("Notes/B.md", 1, tt.target)}, nil)
			if !strings.Contains(report, tt.want) {
				t.Errorf("the report lacks %q:\n%s", tt.want, report)
			}
			if links := LinkTargets(report); len(links) != 0 {
				t.Errorf("the report writes links of its own: %v", links)
			}
		})
	}
}
