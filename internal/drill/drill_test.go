package drill_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/drill"
)

func TestTemplate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		tmpl     string
		segments []drill.Segment
		keys     []string
		abstract string
	}{
		{"{A}は {B}です", []drill.Segment{{Key: "A"}, {Text: "は "}, {Key: "B"}, {Text: "です"}}, []string{"A", "B"}, "Aは Bです"},
		{"私{Adj}{Adj}", []drill.Segment{{Text: "私"}, {Key: "Adj"}, {Key: "Adj"}}, []string{"Adj"}, "私AdjAdj"},
		{"no slots", []drill.Segment{{Text: "no slots"}}, nil, "no slots"},
	}
	for _, tt := range tests {
		if diff := cmp.Diff(tt.segments, drill.ParseTemplate(tt.tmpl)); diff != "" {
			t.Errorf("ParseTemplate(%q) mismatch (-want +got):\n%s", tt.tmpl, diff)
		}
		if diff := cmp.Diff(tt.keys, drill.TemplateKeys(tt.tmpl)); diff != "" {
			t.Errorf("TemplateKeys(%q) mismatch (-want +got):\n%s", tt.tmpl, diff)
		}
		if got := drill.AbstractTemplate(tt.tmpl); got != tt.abstract {
			t.Errorf("AbstractTemplate(%q) = %q, want %q", tt.tmpl, got, tt.abstract)
		}
	}
}

func samplePattern() drill.Pattern {
	return drill.Pattern{
		ID:       "a-wa-b",
		Template: "{A}は {B}です",
		GlossZH:  "{A} 是 {B}{C}",
		Slots: map[string]drill.Position{
			"A": {Color: "topic", Fills: []drill.Fill{{JP: "わたし", Reading: "わたし", ZH: "我"}}},
			"B": {Color: "pred", Fills: []drill.Fill{{JP: "</script><b>", ZH: "學生"}}},
			"C": {Fills: []drill.Fill{{ZH: "not in the template"}}},
		},
	}
}

func TestGlossInitial(t *testing.T) {
	t.Parallel()
	if got, want := drill.GlossInitial(samplePattern()), "我 是 學生{C}"; got != want {
		t.Errorf("GlossInitial() = %q, want %q", got, want)
	}
}

// The blob sits in a script element, so markup in a fill has to stay escaped.
func TestPatternJSON(t *testing.T) {
	t.Parallel()
	want := `{"template":"{A}は {B}です","gloss":"{A} 是 {B}{C}","keys":["A","B"],"slots":{` +
		`"A":{"color":"topic","fills":[{"jp":"わたし","reading":"わたし","zh":"我"}]},` +
		`"B":{"color":"pred","fills":[{"jp":"\u003c/script\u003e\u003cb\u003e","reading":"","zh":"學生"}]}}}`
	if diff := cmp.Diff(want, drill.PatternJSON(samplePattern())); diff != "" {
		t.Errorf("PatternJSON() mismatch (-want +got):\n%s", diff)
	}
}

func TestSlotIndexJoinsBySlugAndOneBadFileCostsOnlyItself(t *testing.T) {
	t.Parallel()
	const good = "note: what this drill leaves out\ntitle: Fine\npatterns:\n  - {id: p, template: \"{A}\", gloss_zh: \"{A}\", slots: {A: {fills: [{jp: x}]}}}\n"
	files := map[string][]byte{
		"System/slots/L01.yaml":        []byte("slug: one\n" + good + "# a trailing comment\n"),
		"System/slots/L02.yaml":        []byte("slug: two\n" + good),
		"System/slots/L03.yaml":        []byte("slug: two\n" + good),
		"System/slots/L04.yaml":        []byte(good),
		"System/slots/L05.yaml":        []byte("slug: five\nunknown_key: x\n"),
		"System/slots/L06.yaml":        []byte("slug: six\n---\nslug: seven\n"),
		"System/slots/L07.yaml":        []byte("slug: eight\npatterns:\n  - {id: p, template: \"{B}\", gloss_zh: \"{C}\", slots: {A: {color: nope}}}\n"),
		"System/slots/notes.md":        []byte("slug: nine\n"),
		"System/slots/nested/L08.yaml": []byte("slug: nine\n"),
		"Writing/L09.yaml":             []byte("slug: nine\n"),
	}
	idx, problems := drill.NewSlotIndex(files)

	if idx.Len() != 2 {
		t.Errorf("Len() = %d, want the two usable sidecars", idx.Len())
	}
	for _, slug := range []string{"one", "two"} {
		s, ok := idx.Lookup(slug)
		if !ok || s.Slug != slug || s.Note != "what this drill leaves out" || s.Patterns[0].Slots["A"].Fills[0].JP != "x" {
			t.Errorf("Lookup(%q) = %+v, %v; want the file declaring it", slug, s, ok)
		}
	}
	if _, ok := idx.Lookup("nine"); ok {
		t.Error("a file that is not a direct YAML child of System/slots was indexed")
	}

	want := []struct{ file, says string }{
		{"L05", "unknown_key"},
		{"L06", "exactly one YAML document"},
		{"L03", "already declared by System/slots/L02.yaml"},
		{"L04", "declares no slug"},
		{"L07", "slot A has no fills"},
		{"L07", `slot A has unknown color "nope"`},
		{"L07", "template key {B} has no slot"},
		{"L07", "gloss key {C} is not in the template"},
	}
	if len(problems) != len(want) {
		t.Fatalf("problems = %+v, want %d", problems, len(want))
	}
	for i, w := range want {
		if problems[i].Source != "System/slots/"+w.file+".yaml" || !strings.Contains(problems[i].Message, w.says) {
			t.Errorf("problem %d = %+v, want %s to say %q", i, problems[i], w.file, w.says)
		}
	}
}
