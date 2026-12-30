package search

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/lexical"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

const rules = `
[fields]
common = ["type", "lang"]
[types.unit]
role = "lesson"
fields = ["slug"]
[types.track]
role = "course"
[types.overview]
role = "map"
[types.reflection]
role = "thought"
fields = ["based_on"]
[types.drill]
[types.thought]
[types.essay]
`

// library is a folder of notes scanned the way the program scans one, each note
// changed a minute after the one whose path sorts before it.
func library(t *testing.T, notes map[string]string) RequestSnapshot {
	t.Helper()
	root := t.TempDir()
	write := func(name, text string) {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(schema.ContractRelPath, rules)
	for i, name := range slices.Sorted(maps.Keys(notes)) {
		write(name, notes[name])
		changed := time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(name)), changed, changed); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	contract, err := schema.LoadReader(t.Context(), reader)
	if err != nil {
		t.Fatal(err)
	}
	store, err := snapshot.New(t.Context(), reader, slog.New(slog.DiscardHandler), contract, contract.Governance(), nil)
	if err != nil {
		t.Fatal(err)
	}
	gen := store.Current()
	return RequestSnapshot{Index: gen.Search(), Shell: nav.Shell{Nav: gen.Navigation(), Governed: true}, Roles: contract.NavigationRoles()}
}

func request(t *testing.T, address string, lang wording.Lang) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	r.Header.Set("Cookie", wording.CookieName+"="+string(lang))
	return r
}

func serve(t *testing.T, snap *RequestSnapshot, address string, lang wording.Lang) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	reads := 0
	NewHandler(func() RequestSnapshot { reads++; return *snap }, slog.New(slog.DiscardHandler)).Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, request(t, address, lang))
	// The rows and the shell around them have to come from one scan.
	if reads > 1 {
		t.Errorf("GET %s read the snapshot %d times", address, reads)
	}
	return w
}

// text is what an address answers, its entities read and its spacing evened.
func text(t *testing.T, snap *RequestSnapshot, address string) string {
	t.Helper()
	w := serve(t, snap, address, wording.En)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", address, w.Code)
	}
	return strings.Join(strings.Fields(w.Body.String()), " ")
}

func results(query string) string { return "/search/results?" + url.Values{"q": {query}}.Encode() }

func has(t *testing.T, where, body string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(body, s) {
			t.Errorf("%s does not hold %q:\n%s", where, s, body)
		}
	}
}

func hasNone(t *testing.T, where, body string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(body, s) {
			t.Errorf("%s holds %q:\n%s", where, s, body)
		}
	}
}

func TestThePageAndTheFragmentHoldOneAnswer(t *testing.T) {
	t.Parallel()
	snap := library(t, map[string]string{"Notes/go/Kafka.md": "Kafka is a log.", "Streams.md": "On kafka."})
	answer := []string{`data-result-count="2"`, "2 notes", "<mark>Kafka</mark> is a log.", "Notes › go", "Top level"}

	page := text(t, &snap, "/search?q=kafka")
	has(t, "the page", page, append(answer, "<!doctype html>", `name="q" value="kafka"`, "y-rail-left")...)

	fragment := serve(t, &snap, "/search/results?q=kafka", wording.En)
	has(t, "the fragment", strings.Join(strings.Fields(fragment.Body.String()), " "), answer...)
	hasNone(t, "the fragment", fragment.Body.String(), "<!doctype html>", "y-rail-left")
	for name, want := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"} {
		if got := fragment.Header().Get(name); got != want {
			t.Errorf("the fragment's %s = %q, want %q", name, got, want)
		}
	}
}

func TestAQueryThatCannotBeTypedIsRefused(t *testing.T) {
	t.Parallel()
	snap := library(t, nil)
	for query, want := range map[string]int{
		strings.Repeat("a", maxQueryBytes): http.StatusOK, strings.Repeat("a", maxQueryBytes+1): http.StatusBadRequest,
		"\x00": http.StatusBadRequest, "\u007f": http.StatusBadRequest, "\u0085": http.StatusBadRequest,
	} {
		for _, route := range []string{"/search?q=", "/search/results?q="} {
			if got := serve(t, &snap, route+url.QueryEscape(query), wording.En).Code; got != want {
				t.Errorf("GET %s with %d bytes from %+q = %d, want %d", route, len(query), query[:1], got, want)
			}
		}
	}
}

type deafWriter struct{ http.ResponseWriter }

func (deafWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// What a reader looks for in their own notes is private, so a fault says its
// shape and its size and never its words.
func TestTheLogNeverHoldsTheQuery(t *testing.T) {
	t.Parallel()
	snap := library(t, nil)
	const query = "CANARY type:CANARY topic:CANARY folder:CANARY draft:CANARY"
	for _, address := range []string{"/search?q=", "/search/results?q=", "/search/results?shape=panel&q="} {
		var log bytes.Buffer
		mux := http.NewServeMux()
		NewHandler(func() RequestSnapshot { return snap }, slog.New(slog.NewJSONHandler(&log, nil))).Register(mux)
		mux.ServeHTTP(deafWriter{httptest.NewRecorder()}, request(t, address+url.QueryEscape(query), wording.En))
		has(t, address, log.String(), fmt.Sprintf(`"error_type":"*errors.errorString","query_bytes":%d,"filter_keys":["type","folder"]`, len(query)))
		hasNone(t, address, strings.ToUpper(log.String()), "CANARY")
	}
}

func TestAFilterTheRulesCannotAnswerSaysWhy(t *testing.T) {
	t.Parallel()
	const fault = "toml: line 42: expected a key separator"
	policy := (*schema.Contract)(nil).Capabilities(schema.Unreadable(errors.New(fault))).Artifacts
	snap := RequestSnapshot{Index: lexical.NewIndex([]lexical.Document{{RelPath: "a.md", NoteType: "concept"}}, policy)}
	for _, lang := range []wording.Lang{wording.En, wording.ZhHant} {
		sentence := wording.MetadataSearchUnavailable.In(lang)
		for address, want := range map[string][]string{
			"/search?q=type:concept":                     {"data-search-diagnostic", sentence, wording.ContractUnreadable.In(lang), fault},
			"/search/results?q=type:concept":             {"data-search-diagnostic", sentence, wording.ContractUnreadable.In(lang), fault},
			"/search/results?shape=panel&q=type:concept": {"data-search-diagnostic", sentence},
		} {
			body := html.UnescapeString(serve(t, &snap, address, lang).Body.String())
			has(t, address, body, want...)
			hasNone(t, address, body, "data-search-none")
		}
	}
}

// A row says why it is an answer: the passage, the alias, the tag or the
// folder that held the words, marked, and it leads to where they stand.
func TestARowShowsWhatAnswered(t *testing.T) {
	t.Parallel()
	const at = `href="/notes/Notes/go/Fixture.md`
	const lead = "y-found__lead"
	for _, tt := range []struct {
		name, frontmatter, body, query string
		want, not                      []string
	}{
		{
			"the passage", "lang: ja\ndraft: true", "First. The heron waits here.", "heron",
			[]string{at + `#:~:text=First.%20The-,heron"`, "The <mark>heron</mark> waits here.", `<span class="y-found__title" lang="ja">Fixture</span>`, ">Draft<", "<span>Notes › go</span>"},
			nil,
		},
		{"a match across paragraphs", "", "A blue\n\nheron.", `"blue heron"`, []string{at + `#:~:text=A-,blue,heron"`}, []string{">Draft<", "lang="}},
		{"a match nothing on the page can name", "", "[e](https://go.dev)\u0301 tail", "é", []string{at + `"`, "<mark>é</mark>"}, []string{"#:~:"}},
		{"retracted words", "", "Before ~~a heron here~~ after.", "heron", []string{"<del>a </del><del><mark>heron</mark></del><del> here</del>"}, nil},
		{"code", "", "```text\n~~heron~~ <b>\n```", "heron", []string{"y-found__lead--code", "~~<mark>heron</mark>~~ &lt;b&gt;"}, []string{"<b>", "<del>"}},
		{"a passage cut for a narrow line", "", "Every sentence like this one wanders a while before the heron.", "heron", []string{"y-found__narrow", "…"}, nil},
		{"the title", "", "Quiet.", "fixture", []string{"<mark>Fixture</mark>", at + `"`}, []string{lead, "y-result__"}},
		{"another name, as written", "aliases: [First, Colour Theory]", "Quiet.", "colour theory", []string{at + `"`, "also called <mark>Colour</mark> <mark>Theory</mark>"}, []string{lead}},
		{"a tag, as written", "tags: [quiet, 'X <b>& Heron']", "Quiet.", "#heron", []string{at + `"`, "tag: X &lt;b&gt;&amp; <mark>Heron</mark>"}, []string{lead, "<b>"}},
		{"the folder", "", "Quiet.", "notes", []string{at + `"`, "<mark>Notes</mark> › go"}, []string{lead}},
		{"the folder beside a better reason", "", "These notes.", "notes", []string{"<span>Notes › go</span>"}, nil},
	} {
		snap := library(t, map[string]string{"Notes/go/Fixture.md": "---\n" + tt.frontmatter + "\n---\n" + tt.body})
		row := text(t, &snap, results(tt.query))
		_, row, _ = strings.Cut(row, `<ol class="y-found"`)
		has(t, tt.name, row, tt.want...)
		hasNone(t, tt.name, row, tt.not...)
	}

	blocks := []render.Block{{End: 3, Verbatim: true}, {End: 7, Verbatim: true}, {End: 11, Verbatim: true}}
	unlocated := RequestSnapshot{Index: lexical.NewIndex([]lexical.Document{{RelPath: "a.md", PlainText: "   \nxxx\n   ", Blocks: blocks}}, schema.ArtifactPolicy{})}
	has(t, "a crossing nothing on the page can name", text(t, &unlocated, results(`"  xxx  "`)), wording.SearchHitUnlocated.In(wording.En))
}

func TestAnEmptyAnswerOffersWaysOut(t *testing.T) {
	t.Parallel()
	snap := library(t, map[string]string{"Notes/go/Worker.md": "A goroutine and a channel, written type:x path:y.", "Units/go/Flags.md": "goroutine -flag 20-40mg"})
	link := func(query string) string {
		return `<a href="` + html.EscapeString(pages.SearchState{Query: query}.Address()) + `">`
	}
	const literal, folder, unknown, loosened = "data-literal-operator", "data-folder-suggestion", "data-unknown-filter", "Try"
	for query, tt := range map[string]struct{ want, not []string }{
		"goroutine -channel OR missing": {[]string{literal, html.EscapeString(`"-channel", "OR" are not search operators`), link("goroutine")}, []string{folder, unknown, link("OR")}},
		"goroutine -flag":               {[]string{"y-found__item"}, []string{literal, "data-search-none"}},
		"goroutine folder:go":           {[]string{folder, link("goroutine folder:Notes/go"), link("goroutine folder:Units/go")}, []string{literal}},
		"wroker":                        {[]string{"data-search-none", "Did you mean", link("worker")}, []string{literal, folder}},
		"20mg":                          {[]string{link("20 mg")}, nil},
		"20-40mg":                       {[]string{"y-found__item"}, []string{link("20 mg"), link("20-40 mg")}},
		// How the query was read is said whatever it found.
		"path:y":     {[]string{unknown, html.EscapeString(`"path" is not a filter`), "<code>folder:</code>", "y-found__item"}, nil},
		`"path:y"`:   {[]string{"y-found__item"}, []string{unknown}},
		"type:essay": {[]string{"data-search-none"}, []string{unknown}},
		"":           {[]string{"data-recent-searches"}, []string{"data-search-none", "y-found__item"}},
	} {
		body := text(t, &snap, results(query))
		has(t, query, body, tt.want...)
		hasNone(t, query, body, tt.not...)
	}
}

func TestALongAnswerIsLaidOutTwentyAtATime(t *testing.T) {
	t.Parallel()
	docs := make([]lexical.Document, 47)
	for i := range docs {
		docs[i] = lexical.Document{RelPath: fmt.Sprintf("n%02d.md", i), PlainText: "needle"}
	}
	snap := RequestSnapshot{Index: lexical.NewIndex(docs, schema.ArtifactPolicy{})}
	for shown, want := range map[string]struct {
		rows int
		more string
	}{
		"": {20, "20 of 47"}, "nonsense": {20, "20 of 47"}, "5": {20, "20 of 47"},
		"40": {40, "Show 7 more"}, "999": {47, ""},
	} {
		body := text(t, &snap, "/search/results?q=needle&shown="+shown)
		if got := strings.Count(body, `class="y-found__item"`); got != want.rows {
			t.Errorf("shown=%s lays out %d notes, want %d", shown, got, want.rows)
		}
		has(t, "shown="+shown, body, `data-result-count="47"`, "47 notes", want.more)
		if offered := strings.Contains(body, "y-more"); offered != (want.more != "") {
			t.Errorf("shown=%s offers more: %t", shown, offered)
		}
	}
	has(t, "the first twenty", text(t, &snap, results("needle")), `href="/search?q=needle&amp;shown=40"`)
}

func TestAnAnswerCanBeReadByLastChange(t *testing.T) {
	t.Parallel()
	snap := library(t, map[string]string{"a.md": "needle", "b.md": "needle"})
	for sort, first := range map[string]string{"": "a.md", "recent": "b.md", "unknown": "a.md"} {
		view, _ := viewOf(t, &snap, "/search?q=needle&sort="+sort)
		if view.Results[0].RelPath != first || view.ByDate != (sort == "recent") || view.Results[0].Changed.IsZero() == view.ByDate {
			t.Errorf("sort=%s opens with %+v, by date %t; want %s first", sort, view.Results[0], view.ByDate, first)
		}
	}
}

func viewOf(t *testing.T, snap *RequestSnapshot, address string) (pages.SearchView, pages.SearchState) {
	t.Helper()
	r := request(t, address, wording.En)
	st := readState(r, r.URL.Query().Get("q"))
	h := NewHandler(func() RequestSnapshot { return *snap }, slog.New(slog.DiscardHandler))
	return answerView(snap, h.query(snap.Index, st.Query, wording.En, wholeAnswer), st, wording.En), st
}

func pressed(rows []pages.SearchChoice) string {
	for _, row := range rows {
		if row.Active {
			return row.Label
		}
	}
	return ""
}

func labels(rows []pages.SearchChoice) string {
	var out []string
	for _, row := range rows {
		out = append(out, fmt.Sprintf("%s %d", row.Label, row.Count))
	}
	return strings.Join(out, ", ")
}

// Every address the rows lead to has to show what it narrowed the answer to,
// and to hold as many notes as the row said, or a shorter answer looks like
// the whole of it.
func TestAnAnswerIsNarrowedByKindAndPlace(t *testing.T) {
	t.Parallel()
	notes := map[string]string{"Top.md": "---\ntype: unit\n---\nword", "Concepts/Loose.md": "word"}
	add := func(folder, noteType, body string, n int) {
		for i := range n {
			notes[fmt.Sprintf("%s/%s %d.md", folder, noteType, i)] = "---\ntype: " + noteType + "\n---\n" + body
		}
	}
	add("Concepts/Books", "essay", "word", 5)
	add("Concepts/Go", "thought", "word", 3)
	add("Concepts", "track", "word", 1)
	add("Notes", "unit", "word", 4)
	add("Notes", "drill", "word rare", 2)
	add("Notes", "overview", "word", 1)
	add("Notes", "reflection", "word", 1)
	snap := library(t, notes)

	view, _ := viewOf(t, &snap, "/search?q=word")
	if got, want := labels(view.Kinds), "All 19, Note 9, Unit 5, Drill 2, Course 1, Index 1, Thought 1"; got != want {
		t.Errorf("kinds = %s, want %s", got, want)
	}
	if got, want := labels(view.Locations), "All 19, Concepts 10, Notes 8, Top level 1"; got != want {
		t.Errorf("places = %s, want %s", got, want)
	}
	if view, _ := viewOf(t, &snap, "/search?q=rare"); view.Kinds != nil || view.Locations != nil {
		t.Errorf("two notes are offered narrowing by %v and %v", view.Kinds, view.Locations)
	}
	if view, _ := viewOf(t, &snap, "/search?in=Concepts/Lost&kind=unit&q=word"); view.Total != 19 || pressed(view.Kinds) != "All" || pressed(view.Locations) != "All" {
		t.Errorf("a filter nothing answers leaves %d notes under %q and %q, want every note", view.Total, pressed(view.Kinds), pressed(view.Locations))
	}

	seen := map[string]bool{}
	next := []string{"/search?q=word", "/search?kind=drill&q=rare", "/search?in=Notes&q=rare"}
	for len(next) > 0 {
		address := next[0]
		next = next[1:]
		if seen[address] {
			continue
		}
		seen[address] = true
		view, st := viewOf(t, &snap, address)
		if st.Kind != "" && pressed(view.Kinds) != kindWord(st.Kind, wording.En) {
			t.Errorf("%s: pressed kind = %q", address, pressed(view.Kinds))
		}
		if place := path.Base(st.In); st.In != "" && st.In != rootPlace && pressed(view.Locations) != place {
			t.Errorf("%s: pressed place = %q, want %q", address, pressed(view.Locations), place)
		}
		for _, row := range append(view.Kinds, view.Locations...) {
			next = append(next, row.Href)
			if got, _ := viewOf(t, &snap, row.Href); got.Total != row.Count {
				t.Errorf("%s: %q promises %d notes and gives %d", address, row.Label, row.Count, got.Total)
			}
		}
	}
	if !seen["/search?in=Concepts%2FGo&kind=note&q=word"] {
		t.Errorf("the rows never led below one folder: %v", seen)
	}
}

func TestThePanelUnderTheField(t *testing.T) {
	t.Parallel()
	notes := map[string]string{
		"Notes/Go/A long opening before the heron.md": "x", "Notes/Go/Deep/Heron pond/a.md": "x", "Heron/b.md": "x",
		"Notes/Heron birds/c.md": "x", "Notes/z.md": "First.\n\nA heron lands.",
	}
	for i := range 6 {
		notes[fmt.Sprintf("Units/Heron %d.md", i)] = "x"
	}
	snap := library(t, notes)
	panel := func(query string) string { return text(t, &snap, results(query)+"&shape=panel") }

	body := panel("heron")
	if got := strings.Count(body, "<a class=\"y-sp__row\""); got != panelNotes {
		t.Errorf("the panel shows %d notes, want %d", got, panelNotes)
	}
	has(t, "the panel", body,
		`…before the <mark>heron</mark>`, `<span class="y-sp__where">Go</span>`, // the title opens near a hit far into it
		`href="/folders/Heron"`, `href="/folders/Notes/Heron%20birds"`, `<mark>Heron</mark> birds`, "Notes · 1 note",
		`href="/search?q=heron"`, "See all 11")
	hasNone(t, "the panel", body, "Heron%20pond", "<!doctype html>") // two folders, the shallowest

	has(t, "a panel row leads where the page does", panel("lands"), `href="/notes/Notes/z.md#:~:text=A%20heron-,lands"`)
	has(t, "a word near a title", panel("hreon"), "data-search-none", `href="/search?q=heron"`)
	has(t, "a field only focused", panel(" "), "data-recent-searches")
}
