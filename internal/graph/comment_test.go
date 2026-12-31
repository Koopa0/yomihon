package graph_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
)

func TestCommentZones(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		code []graph.Span
		want []graph.Span
	}{
		{name: "paired", body: "keep %%hide%% keep", want: []graph.Span{{Start: 5, Stop: 13}}},
		{name: "unpaired hides the rest", body: "keep %%hide the rest", want: []graph.Span{{Start: 5, Stop: 20}}},
		{name: "in code", body: "keep `%%` keep", code: []graph.Span{{Start: 6, Stop: 8}}},
		{name: "HTML", body: "A<!-- x -->B", want: []graph.Span{{Start: 1, Stop: 11}}},
		{name: "percent inside HTML", body: "A<!-- %% -->B", want: []graph.Span{{Start: 1, Stop: 12}}},
		{name: "HTML inside percent", body: "A%% <!-- %%B", want: []graph.Span{{Start: 1, Stop: 11}}},
		{name: "both kinds", body: "A<!--x-->B%%y%%C", want: []graph.Span{{Start: 1, Stop: 9}, {Start: 10, Stop: 15}}},
		{name: "short forms", body: "A<!-->B<!--->C", want: []graph.Span{{Start: 1, Stop: 6}, {Start: 7, Stop: 13}}},
		{name: "escaped", body: `A\<!-- x -->B`},
		{name: "unclosed HTML stops at the end of its quote", body: "> <!-- x\n\nAfter", want: []graph.Span{{Start: 2, Stop: 9}}},
	}
	for _, tt := range tests {
		if diff := cmp.Diff(tt.want, graph.CommentZones(tt.body, tt.code)); diff != "" {
			t.Errorf("%s: CommentZones(%q) mismatch (-want +got):\n%s", tt.name, tt.body, diff)
		}
	}
}

func FuzzHTMLCommentSpan(f *testing.F) {
	for _, s := range []string{"<!-- x -->", "<!-->", "<!--->", "<!-- unclosed", "\\<!-- literal -->", "> <!-- private\n> secret\n\nAfter"} {
		f.Add(s, 0)
	}
	f.Fuzz(func(t *testing.T, body string, open int) {
		span, closed := graph.HTMLCommentSpan(body, open)
		if span.Zero() {
			return
		}
		if span.Start != open || span.Start < 0 || span.Stop > len(body) || span.Stop <= span.Start {
			t.Fatalf("HTMLCommentSpan invalid source range: %+v", span)
		}
		text := body[span.Start:span.Stop]
		if closed && !strings.HasSuffix(text, "-->") && text != "<!-->" && text != "<!--->" {
			t.Fatalf("HTMLCommentSpan closed without its closer: %q", text)
		}
	})
}
