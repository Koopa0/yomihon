package judge

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// The tests here hold the check to the page: what it calls missing is what a
// reader finds missing.

func page() *render.Pipeline {
	return render.New(graph.BuildFromNotes(nil, nil), fragmentNotes(nil), fragmentNotes(nil), fragmentNotes(nil))
}

func TestTheCheckAndThePageReadOneSetOfLinks(t *testing.T) {
	t.Parallel()

	const body = "> [!note] Callout\n> [[In a callout]]\n\n| col | link |\n|---|---|\n| a | [[In a table]] |\n\n~~[[Struck]]~~ and a note[^n].\n\n[^n]: [[In a footnote]]\n\n" +
		"- [ ] [[In a task]]\n\nhttps://example.com beside [[An autolink]].\n\n```\n[[fenced]]\n```\n\ntext\n\n    [[indented]]\n\n- item\n\n      [[deeper]]\n\n1. item\n\n       [[numbered]]\n\n" +
		"<div>\n[[In a block]]\n</div>\n\n`[[code]]` %%[[comment]]%%\n"
	want := []string{"In a callout", "In a table", "Struck", "In a task", "An autolink", "In a footnote", "In a block"}
	if diff := cmp.Diff(want, LinkTargets(body), sorted); diff != "" {
		t.Errorf("check (-want +got):\n%s", diff)
	}
	var drawn []string
	for _, d := range page().HTMLIn("", "Notes/a.md", "A", body, wording.En).Diagnostics {
		if d.Kind == render.DiagWikilinkBroken {
			drawn = append(drawn, d.Target)
		}
	}
	if diff := cmp.Diff(want, drawn, sorted); diff != "" {
		t.Errorf("page (-want +got):\n%s", diff)
	}
}

// TestBlockAddresses holds the three that read a block's address to one answer:
// a link, the excerpt a note embeds, and the anchor on the page.
func TestBlockAddresses(t *testing.T) {
	t.Parallel()

	for body, addressed := range map[string]bool{
		"para\n\n^probe\n":                     true,
		"para\n\n## Words ^probe\n":            true,
		"para\n\n## ^probe\n":                  false,
		"# Target\n\nordinary ^probe\n":        true,
		"# Target\nthe `left ^probe\nright`\n": false,
		"para\n\n    > [!note] X ^probe\n":     true,
		"para\n\n    | a | b ^probe\n":         true,
		"para\n\n> [!success] X ^probe\n":      false,
		"- a\n  - b\n    > [!note] X ^probe\n": false,
		"A lone ` opens nothing.\nOne ^probe\nruns on. %%Check\n\nit.%% See `fmt`.\n":   true,
		"A lone ` opens nothing.\nOne ^probe\nand `%%` is a mark.\n\n%%` a section%%\n": false,
		"Before `\n%%an aside%%\na paragraph ^probe\n%%another%%\nAfter `\n":            false,
		"Before `\n\ue000\na paragraph ^probe\n\ue001\nAfter `\n":                       false,
	} {
		target := fragmentNotes{"Notes/Target.md": {body: body}}
		gap := render.New(graph.BuildFromNotes(nil, nil), target, target, target).LinkGap("Notes/Target.md", graph.Wikilink{Block: "probe"})
		_, excerpt := render.Excerpt(body, "^probe")
		drawn := page().HTMLIn("", "Notes/Target.md", "Target", body, wording.En).HTML
		got := []bool{gap == nil, excerpt, strings.Contains(drawn, `<span id="^probe">`)}
		if !slices.Equal(got, []bool{addressed, addressed, addressed}) {
			t.Errorf("%q is addressed by link, excerpt, page = %v, want %v\n%s", body, got, addressed, drawn)
		}
	}
}

// TestThePageHasWordsForEverySchemaRule holds a rule about a note's frontmatter
// to having a sentence, which the page would otherwise lack beside the note.
func TestThePageHasWordsForEverySchemaRule(t *testing.T) {
	t.Parallel()

	for _, rule := range ruleIDs {
		if !strings.HasPrefix(string(rule), "schema.") || rule == RuleSchemaUnmatchedKnowledgeDir || rule == RuleSchemaNavigationUnavailable {
			continue // the last two are about the rules file, not a note
		}
		for _, lang := range []wording.Lang{wording.ZhHant, wording.En} {
			var text strings.Builder
			for _, part := range wording.SchemaSentence(lang, string(rule), "domain", "golang") {
				text.WriteString(part.Text)
			}
			if text.Len() == 0 || strings.Contains(text.String(), string(rule)) {
				t.Errorf("%s in %v says %q", rule, lang, text.String())
			}
		}
	}
}
