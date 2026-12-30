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
