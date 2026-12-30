package graph_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/vault"
)

func unique(path string) graph.Resolution {
	return graph.Resolution{Kind: graph.KindUnique, RelPath: path}
}

func ambiguous(paths ...string) graph.Resolution {
	return graph.Resolution{Kind: graph.KindAmbiguous, Candidates: paths}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	idx := graph.New([]*vault.Note{
		{RelPath: "Concepts/Go Slice.md", Frontmatter: map[string]any{"title": "A Title", "aliases": []any{"Slice Header", "cafe\u0301", 42, []any{"nested"}}}},
		{RelPath: "Concepts/One.md", Frontmatter: map[string]any{"aliases": "solo name"}},
		{RelPath: "Concepts/Two.md", Frontmatter: map[string]any{"aliases": map[string]any{"alias": "mapped name"}}},
		{RelPath: "b/Dup.md", Frontmatter: map[string]any{"aliases": []any{"shared"}}},
		{RelPath: "a/Dup.md", Frontmatter: map[string]any{"aliases": []any{"shared"}}},
		{RelPath: "Notes/Projects/Atlas/README.md"},
		{RelPath: "Notes/NotBase/Plan.md"},
		{RelPath: "z/Twin/Page.md"},
		{RelPath: "y/Twin/Page.md"},
		{RelPath: "Claimed.md", Frontmatter: map[string]any{"aliases": []any{"Twin/Page.md"}}},
		{RelPath: "Full/Path.md"},
		{RelPath: "deep/Full/Path.md"},
	}, []string{"Assets/Atlas/chart.svg"})

	for name, want := range map[string]graph.Resolution{
		"GO SLICE":              unique("Concepts/Go Slice.md"),
		"slice header":          unique("Concepts/Go Slice.md"),
		"caf\u00e9":             unique("Concepts/Go Slice.md"),
		"solo name":             unique("Concepts/One.md"),
		"Two":                   unique("Concepts/Two.md"),
		"A Title":               {},
		"42":                    {},
		"nested":                {},
		"mapped name":           {},
		"Dup":                   ambiguous("a/Dup.md", "b/Dup.md"),
		"shared":                ambiguous("a/Dup.md", "b/Dup.md"),
		"chart.svg":             unique("Assets/Atlas/chart.svg"),
		"chart":                 {},
		" atlas/readme ":        unique("Notes/Projects/Atlas/README.md"),
		"Projects/Atlas/README": unique("Notes/Projects/Atlas/README.md"),
		"Atlas/README.md":       unique("Notes/Projects/Atlas/README.md"),
		"Atlas/chart.svg":       unique("Assets/Atlas/chart.svg"),
		"Nope/README":           {},
		"Base/Plan":             {},
		"NotBase//Plan":         {},
		// A name that is written whole, or claimed as an alias, wins over suffixes.
		"Full/Path":    unique("Full/Path.md"),
		"Twin/Page.md": unique("Claimed.md"),
		"Twin/Page":    ambiguous("y/Twin/Page.md", "z/Twin/Page.md"),
	} {
		if diff := cmp.Diff(want, idx.Resolve(name)); diff != "" {
			t.Errorf("Resolve(%q) mismatch (-want +got):\n%s", name, diff)
		}
	}
}

func TestResolvesOnlyByAlias(t *testing.T) {
	t.Parallel()
	idx := graph.BuildFromNotes([]graph.NoteInput{
		{RelPath: "Notes/Successor.md", Aliases: []string{"Old name", "Notes/Gone"}},
		{RelPath: "Notes/Plain.md"},
		{RelPath: "Notes/Echo.md", Aliases: []string{"Echo"}},
		{RelPath: "Notes/Left.md", Aliases: []string{"twin"}},
		{RelPath: "Notes/Right.md", Aliases: []string{"twin"}},
	}, []string{"assets/Old name.png"})

	for target, want := range map[string]string{
		"old NAME":     "Notes/Successor.md",
		"Notes/Gone":   "Notes/Successor.md",
		"Plain":        "",
		"Notes/Plain":  "",
		"Echo":         "",
		"Nowhere":      "",
		"twin":         "",
		"Old name.png": "",
	} {
		if got, ok := idx.ResolvesOnlyByAlias(target); got != want || ok != (want != "") {
			t.Errorf("ResolvesOnlyByAlias(%q) = %q, %v, want %q", target, got, ok, want)
		}
	}
}

func TestParseWikilink(t *testing.T) {
	t.Parallel()
	tests := []struct {
		inner string
		want  graph.Wikilink
	}{
		{"Go Slice", graph.Wikilink{Target: "Go Slice", Display: "Go Slice"}},
		{"  Go Slice #  Internals  ", graph.Wikilink{Target: "Go Slice", Display: "Go Slice #  Internals", Heading: "Internals"}},
		{"初稿#第三節：燈|回到那一段", graph.Wikilink{Target: "初稿", Display: "回到那一段", Aliased: true, Heading: "第三節：燈"}},
		{"Go Slice^abc123", graph.Wikilink{Target: "Go Slice", Display: "Go Slice^abc123", Block: "abc123"}},
		{"Go Slice#^abc123", graph.Wikilink{Target: "Go Slice", Display: "Go Slice#^abc123", Block: "abc123"}},
		{"Go Slice^abc123#Internals", graph.Wikilink{Target: "Go Slice", Display: "Go Slice^abc123#Internals", Heading: "Internals", Block: "abc123"}},
		{`Go Slice\\\|see`, graph.Wikilink{Target: "Go Slice", Display: "see", Aliased: true}},
		{"Note|a|b", graph.Wikilink{Target: "Note", Display: "a|b", Aliased: true}},
		{"Note|Note", graph.Wikilink{Target: "Note", Display: "Note", Aliased: true}},
		{"Note|", graph.Wikilink{Target: "Note"}},
		{"#Heading", graph.Wikilink{Display: "#Heading", Heading: "Heading"}},
	}
	for _, tt := range tests {
		got, ok := graph.ParseWikilink(tt.inner)
		if diff := cmp.Diff(tt.want, got); diff != "" || ok != (tt.want.Target != "") {
			t.Errorf("ParseWikilink(%q) ok = %v, mismatch (-want +got):\n%s", tt.inner, ok, diff)
		}
	}
}

// One repair is counted once: "foo.md" restates "foo", while "bar.md" is
// claimed by fewer files than "bar" and is a repair of its own.
func TestCollisions(t *testing.T) {
	t.Parallel()
	idx := graph.BuildFromNotes([]graph.NoteInput{
		{RelPath: "golang/Foo.md"},
		{RelPath: "rust/Foo.md"},
		{RelPath: "a/Bar.md"},
		{RelPath: "b/Bar.md"},
		{RelPath: "notes/Alone.md", Aliases: []string{"solo"}},
	}, []string{"legacy/Bar", "img/shot.png", "old/shot.png"})

	want := map[string][]string{
		"foo":      {"golang/Foo.md", "rust/Foo.md"},
		"foo.md":   {"golang/Foo.md", "rust/Foo.md"},
		"bar":      {"a/Bar.md", "b/Bar.md", "legacy/Bar"},
		"bar.md":   {"a/Bar.md", "b/Bar.md"},
		"shot.png": {"img/shot.png", "old/shot.png"},
	}
	byName := idx.Collisions()
	if diff := cmp.Diff(want, byName); diff != "" {
		t.Errorf("Collisions() mismatch (-want +got):\n%s", diff)
	}
	delete(want, "foo.md")
	if diff := cmp.Diff(want, graph.WithoutRestatedNames(byName)); diff != "" {
		t.Errorf("WithoutRestatedNames() mismatch (-want +got):\n%s", diff)
	}

	linked := graph.LinkedNames(byName, slices.Values([]string{"  SHOT.png ", "Bar.md", "golang/Foo", "Alone", "Absent"}))
	maps.DeleteFunc(want, func(name string, _ []string) bool { return name != "shot.png" && name != "bar.md" })
	if diff := cmp.Diff(want, linked); diff != "" {
		t.Errorf("LinkedNames() mismatch (-want +got):\n%s", diff)
	}
}
