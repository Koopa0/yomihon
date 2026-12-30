package graph_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
)

func TestResolveMarkdown(t *testing.T) {
	t.Parallel()
	found := func(rel string) graph.MarkdownResolution {
		return graph.MarkdownResolution{Checkable: true, Resolution: unique(rel), Local: true, Relative: rel}
	}
	missing := func(rel string) graph.MarkdownResolution {
		return graph.MarkdownResolution{Checkable: true, Local: true, Relative: rel}
	}
	encoded := found("Inbox/A#B?C.md")
	encoded.Suffix = "?at=1#part"
	outside := missing("../Other.md")
	outside.Outside = true
	invalid := graph.MarkdownResolution{Local: true, Invalid: true}
	resource := found("Inbox/chart.svg")
	resource.Checkable = false

	files := []string{
		"Other.md", "Area/Other.md", "Area/DB/Other.md", "Inbox/Here.md", "Inbox/A#B?C.md", "Inbox/A%20B.md", "Inbox/A B.md",
		"Inbox/A+B.md", "Inbox/Docs/a:b.md", "Inbox/caf\u00e9.md", "Inbox/chart.svg", "custom+v1:data.md", "custom:data.md",
	}
	for _, tt := range []struct {
		name        string
		destination string
		want        graph.MarkdownResolution
	}{
		{"beside the note", "Here.md", found("Inbox/Here.md")},
		{"a file that is not a note", "chart.svg", resource},
		{"neither the root nor a basename rescues it", "Other.md", missing("Inbox/Other.md")},
		{"nor a path suffix", "DB/Other.md", missing("Inbox/DB/Other.md")},
		{"encoded delimiters are path", "A%23B%3FC.md?at=1#part", encoded},
		{"decoded once", "A%2520B.md", found("Inbox/A%20B.md")},
		{"a plus is a plus", "A+B.md", found("Inbox/A+B.md")},
		{"a colon after a folder", "Docs/a:b.md", found("Inbox/Docs/a:b.md")},
		{"a URI scheme", "custom+v1:data.md", graph.MarkdownResolution{}},
		{"an encoded URI scheme", "custom%3Adata.md", invalid},
		{"a bad escape", "A%2.md", invalid},
		{"decomposed", "cafe%CC%81.md", found("Inbox/caf\u00e9.md")},
		{"wrong case", "Caf%C3%A9.md", missing("Inbox/Caf\u00e9.md")},
		{"outside the vault", "../../Other.md", outside},
		{"rooted", "/Other.md", graph.MarkdownResolution{}},
		{"a fragment alone", "#part", graph.MarkdownResolution{}},
	} {
		got := graph.ResolveMarkdown("Inbox/source.md", tt.destination, func(string) bool { return true }, func(p string) bool { return slices.Contains(files, p) })
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("%s: ResolveMarkdown(%q) mismatch (-want +got):\n%s", tt.name, tt.destination, diff)
		}
	}
}

func TestMarkdownPrivacyPrecedesEveryMembershipProbe(t *testing.T) {
	t.Parallel()
	for _, destination := range []string{"../Restricted/Other.md", "../.hidden/Other.md"} {
		t.Run(destination, func(t *testing.T) {
			t.Parallel()
			got := graph.ResolveMarkdown("Public/here.md", destination, func(p string) bool { return !strings.HasPrefix(p, "Restricted/") }, func(p string) bool {
				t.Errorf("membership %q was observed before all interpretations were authorized", p)
				return true
			})
			if !got.Withheld || got.Kind != graph.KindUnresolved || got.RelPath != "" || len(got.Candidates) != 0 {
				t.Errorf("privacy refusal = %+v, want no disclosed resolution", got)
			}
		})
	}
}
