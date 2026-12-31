package lexical

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/schema/schematest"
	"github.com/koopa0/yomihon/internal/vault"
)

func newIndex(docs ...Document) *Index { return NewIndex(docs, schema.ArtifactPolicy{}) }

// noteAt is a note read the way a scan reads one.
func noteAt(path, source string) Document { return DocumentFromNote(vault.Parse(path, []byte(source))) }

func searchResults(tb testing.TB, idx *Index, query string) []Result {
	tb.Helper()
	answer, err := idx.Search(Parse(query), -1)
	if err != nil {
		tb.Fatalf("Search(%q) error: %v", query, err)
	}
	return answer.Results
}

// soleResult is the one result a query is expected to find.
func soleResult(tb testing.TB, idx *Index, query string) Result {
	tb.Helper()
	results := searchResults(tb, idx, query)
	if len(results) != 1 {
		tb.Fatalf("Search(%q) returned %d results, want 1", query, len(results))
	}
	return results[0]
}

// wantPaths holds a query to the notes it finds, in order, written as one
// space-separated list.
func wantPaths(tb testing.TB, idx *Index, query, want string) {
	tb.Helper()
	var got []string
	results := searchResults(tb, idx, query)
	for i := range results {
		got = append(got, results[i].RelPath)
	}
	if diff := cmp.Diff(strings.Fields(want), got, cmp.Transformer("list", func(s []string) string { return strings.Join(s, "\n") })); diff != "" {
		tb.Errorf("Search(%q) mismatch (-want +got):\n%s", query, diff)
	}
}

func TestSearchFilters(t *testing.T) {
	t.Parallel()
	idx := newIndex(
		Document{RelPath: "Writing/Kafka.md", Title: "Kafka Basics", NoteType: "Lesson", Draft: true, Body: render.ReadCorpus("a log")},
		Document{RelPath: "writing/case.md", Title: "Case"},
		Document{RelPath: "Writing-old/Legacy.md", Title: "Legacy", Body: render.ReadCorpus("older")},
		Document{RelPath: "Writing／Archive/Sibling.md", Title: "Sibling"},
		Document{RelPath: "Notes/Archive/Quoted.md", Title: "Quoted", Body: render.ReadCorpus("domain:functional and type:lesson plan, written out")},
	)
	for query, want := range map[string]string{
		"type:lesson":            "Writing/Kafka.md",
		"draft:TRUE":             "Writing/Kafka.md",
		"type:Lesson log":        "Writing/Kafka.md",
		"type:lesson type:note":  "",
		"domain:functional":      "Notes/Archive/Quoted.md",
		`"type:lesson plan"`:     "Notes/Archive/Quoted.md",
		"folder:writing/":        "writing/case.md Writing/Kafka.md",
		"folder:Writing/Archive": "",
		"folder:Writing／Archive": "Writing／Archive/Sibling.md",
		"folder:notes/ＡＲＣＨＩＶＥ":   "Notes/Archive/Quoted.md",
		"":                       "",
	} {
		wantPaths(t, idx, query, want)
	}
}

func TestSearchMatchesText(t *testing.T) {
	t.Parallel()
	idx := newIndex(
		Document{RelPath: "adjacent.md", Title: "One", Body: render.ReadCorpus("daily semantic\nretrieval log, 50% done")},
		Document{RelPath: "apart.md", Title: "Two", Body: render.ReadCorpus("semantic things and retrieval later")},
		Document{RelPath: "width.md", Title: "Three", Body: render.ReadCorpus("２週間後に Ｇｏ の並行。東京都")},
		Document{RelPath: "wrapped.md", Title: "Four", Body: render.ReadCorpus("本品不建議用於\n兒童使用。用於\nchildren too")},
	)
	for query, want := range map[string]string{
		"semantic retrieval":   "adjacent.md apart.md",
		`"semantic retrieval"`: "adjacent.md",
		"%":                    "adjacent.md",
		"2週間後 \"go の並行\"":      "width.md",
		"京都":                   "width.md", // CJK is matched without cutting words
		"不建議用於兒童":              "wrapped.md",
		"用於children":           "",
		"semanticretrieval":    "",
	} {
		wantPaths(t, idx, query, want)
	}
}

// Every path below runs against the order wanted, so reading order alone
// satisfies nothing but the last two rows.
func TestSearchOrder(t *testing.T) {
	t.Parallel()
	idx := newIndex(
		Document{RelPath: "a-kafka/path.md", Title: "By path"},
		Document{RelPath: "b/tag.md", Title: "By tag", Tags: []string{"kafka"}},
		Document{RelPath: "c/outside.md", Title: "Outside", Body: render.ReadCorpus("kafka"), OutsideKnowledge: true},
		Document{RelPath: "d/body.md", Title: "By body", Body: render.ReadCorpus("kafka")},
		Document{RelPath: "e/title.md", Title: "Kafka guide"},
		Document{RelPath: "f/exact.md", Title: "KAFKA", OutsideKnowledge: true},
		Document{RelPath: "g/exact.md", Title: "Kafka", OutsideKnowledge: true},
		Document{RelPath: "h/第10課.md", Title: "動詞", NoteType: "x"},
		Document{RelPath: "h/第9課.md", NoteType: "x"},
	)
	const ranked = "f/exact.md g/exact.md e/title.md d/body.md c/outside.md b/tag.md a-kafka/path.md"
	wantPaths(t, idx, "kafka", ranked)
	wantPaths(t, idx, "type:x", "h/第9課.md h/第10課.md")

	bounded, err := idx.Search(Parse("kafka"), 2)
	if err != nil || bounded.Total != 7 {
		t.Fatalf("Search(kafka, 2) counts %d (%v), want all 7", bounded.Total, err)
	}
	if diff := cmp.Diff(searchResults(t, idx, "kafka")[:2], bounded.Results); diff != "" {
		t.Errorf("a bounded answer is not the opening of the whole one (-want +got):\n%s", diff)
	}
}

// policyFrom is the policy a rules file that keeps cards in System/templates
// loads with, or the one left by a rules file that could not be read.
func policyFrom(t *testing.T, readable bool) schema.ArtifactPolicy {
	t.Helper()
	if !readable {
		return (*schema.Contract)(nil).Capabilities(schema.Unreadable(errors.New("toml: line 42"))).Artifacts
	}
	return schematest.Load(t, "../schema/testdata/vault").ArtifactPolicy()
}

func TestMetadataAnswersOnlyWhereTheRulesVouchForIt(t *testing.T) {
	t.Parallel()
	docs := []Document{
		{RelPath: "Concepts/Note.md", Title: "Note", NoteType: "concept", Draft: true, Body: render.ReadCorpus("needle")},
		{RelPath: "System/templates/Card.md", Title: "Card", NoteType: "concept", Draft: true, Body: render.ReadCorpus("needle")},
	}
	type row struct {
		RelPath, NoteType string
		Draft             bool
	}
	note, card := row{"Concepts/Note.md", "concept", true}, row{"System/templates/Card.md", "concept", true}
	bareNote, bareCard := row{RelPath: note.RelPath}, row{RelPath: card.RelPath}
	valid := NewIndex(docs, policyFrom(t, true))
	for name, tt := range map[string]struct {
		idx            *Index
		text, metadata []row
	}{
		"no rules file":              {newIndex(docs...), []row{note, card}, []row{note, card}},
		"a template is no instance":  {valid, []row{note, bareCard}, []row{note}},
		"rules that cannot be read":  {NewIndex(docs, policyFrom(t, false)), []row{bareNote, bareCard}, nil},
		"a later unreadable capture": {valid.WithArtifactPolicy(policyFrom(t, false)), []row{bareNote, bareCard}, nil},
	} {
		for query, want := range map[string][]row{"needle": tt.text, "folder:System needle": tt.text[1:], "type:concept": tt.metadata, "needle draft:true": tt.metadata} {
			answer, err := tt.idx.Search(Parse(query), -1)
			if want == nil {
				if refused, ok := errors.AsType[MetadataUnavailableError](err); !ok || !strings.Contains(refused.Claim.Diagnostic(), "line 42") {
					t.Errorf("%s: Search(%q) = %v, %v; want a refusal naming its cause", name, query, answer.Results, err)
				}
				continue
			}
			var got []row
			for _, r := range answer.Results {
				got = append(got, row{r.RelPath, r.NoteType, r.Draft})
			}
			if diff := cmp.Diff(want, got); err != nil || diff != "" {
				t.Errorf("%s: Search(%q) mismatch, error %v (-want +got):\n%s", name, query, err, diff)
			}
		}
	}
}

// A result says what answered: an alias or a tag in the author's spelling, or
// a passage of the body, and never a passage for words the body does not hold.
func TestAResultNamesItsEvidence(t *testing.T) {
	t.Parallel()
	body := Result{Lead: Lead{Runs: []Run{{Text: "haiku", Hit: true}}}, Landing: Landing{Start: "haiku"}}
	for _, tt := range []struct {
		name, frontmatter, body, query string
		want                           *Result
	}{
		{"title", "tags: [quiet]", "", "quiet", &Result{}},
		{"title over part of the body", "aliases: [quiet verse]", "quiet", "quiet verse", &Result{Alias: "quiet verse"}},
		{"alias before tag, first alias first", "aliases: [Haiku one, haiku two]\ntags: [haiku]", "", "haiku", &Result{Alias: "Haiku one"}},
		{"body before tag", "tags: [haiku]", "haiku", "haiku", &body},
		{"body under broken frontmatter", "tags: [haiku", "haiku", "haiku", &body},
		{"first tag that answers, as written", "tags: [other, 'Haiku anthology', haiku]", "", "＃haiku", &Result{Tag: "Haiku anthology"}},
		{"tag spelled decomposed, wide and wrapped", "tags: [\"E\u0301cole\\nＡBC\"]", "", `"#école abc"`, &Result{Tag: "École\nＡBC"}},
		{"one tag holds every word", "tags: ['red blue']", "", "#red #blue", &Result{Tag: "red blue"}},
		{"members that are not text", "tags: [true, {name: haiku}, haiku]", "", "haiku", &Result{Tag: "haiku"}},
		{"words split over tags", "tags: [red, blue]", "", "red blue", nil},
		{"words split over tag and body", "tags: [haiku]", "poetry", "haiku poetry", nil},
		{"a lone hash", "tags: [haiku]", "", "# haiku", nil},
		{"a hash is literal outside tags", "", "haiku", "#haiku", nil},
		{"a frontmatter key that is no field", "created: 2020-01-15\ndomain: haiku", "", "2020", nil},
	} {
		idx := newIndex(noteAt("Notes/Quiet.md", "---\n"+tt.frontmatter+"\n---\n"+tt.body))
		var want []Result
		if tt.want != nil {
			want = []Result{*tt.want}
			want[0].RelPath, want[0].Title = "Notes/Quiet.md", "Quiet"
		}
		got := searchResults(t, idx, tt.query)
		if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
			t.Errorf("%s: Search(%q) mismatch (-want +got):\n%s", tt.name, tt.query, diff)
		}
	}
}

func TestNearWordIsOneEditFromATitleWord(t *testing.T) {
	t.Parallel()
	idx := newIndex(Document{RelPath: "1.md", Title: "Cache design"}, Document{RelPath: "2.md", Title: "Cache 快取"}, Document{RelPath: "3.md", Title: "Cachet"})
	for query, want := range map[string]string{
		"cahce": "cache", "cach": "cache", "Cachee": "cache", "cacxe": "cache", "acche": "cache",
		"cache": "", "zzzz": "", "ca": "", "快取的": "", "caxxe": "", "ccahe x": "",
	} {
		if got := idx.NearWord(query); got != want {
			t.Errorf("NearWord(%q) = %q, want %q", query, got, want)
		}
	}
}

// BenchmarkSearchPage times what the results page asks for: every hit and the
// passages of the twenty it lays out, over long notes that all answer.
func BenchmarkSearchPage(b *testing.B) {
	docs := benchDocs()
	idx, query := newIndex(docs...), Parse("err")
	for b.Loop() {
		answer, err := idx.Hits(query)
		if err != nil {
			b.Fatal(err)
		}
		idx.Passages(query, answer.Results[:20])
	}
}

// BenchmarkNewIndex times the build every save pays.
func BenchmarkNewIndex(b *testing.B) {
	docs := benchDocs()
	for b.Loop() {
		newIndex(docs...)
	}
}

func benchDocs() []Document {
	body := "# Pipeline\n\n```d2\nerr := work(); return err\n```\n\n" +
		strings.Repeat("The *filler* paragraph stays out of the [[way]].\n\n", 150) +
		"A stage reports an err only after workers return.\n"
	words := render.ReadCorpus(body)
	docs := make([]Document, 500)
	for i := range docs {
		docs[i] = Document{RelPath: "Notes/n" + strings.Repeat("x", i) + ".md", Body: words}
	}
	return docs
}
