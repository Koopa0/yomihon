package note_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

func TestFreshnessSaysWhatBecameOfTheNoteBeingRead(t *testing.T) {
	const body, changed = "---\ntype: lesson\n---\nWords.\n", "---\ntype: lesson\ndraft: true\n---\nWords.\n"
	remove := func(t *testing.T, root, rel string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name   string
		change func(t *testing.T, root string)
		ask    string
		read   string
		want   string
		logs   bool
	}{
		{name: "untouched", ask: "n/watched.md", want: "unchanged"},
		{name: "read before the last scan", ask: "n/watched.md", read: changed, want: "stale"},
		{name: "saved since the last scan", ask: "n/watched.md", change: func(t *testing.T, root string) { t.Helper(); write(t, root, "n/watched.md", changed) }, want: "preparing"},
		{name: "saved past the size read", ask: "n/watched.md", change: func(t *testing.T, root string) {
			t.Helper()
			write(t, root, "n/watched.md", strings.Repeat("x", render.MaxSourceBytes+1))
		}, want: "preparing"},
		{name: "arrived since the last scan", ask: "n/new.md", change: func(t *testing.T, root string) { t.Helper(); write(t, root, "n/new.md", body) }, want: "preparing"},
		{name: "removed", ask: "n/watched.md", change: func(t *testing.T, root string) { t.Helper(); remove(t, root, "n/watched.md") }, want: "gone"},
		{name: "in ignored ground", ask: "Archive/hidden.md", want: "gone"},
		{name: "never written", ask: strings.Repeat("x", 3000) + ".md", want: "gone"},
		{name: "stored under a decomposed name", ask: "n/%E3%81%8C.md", want: "unchanged"},
		{name: "locked", ask: "n/watched.md", change: func(t *testing.T, root string) { t.Helper(); lock(t, root, "n/watched.md") }, want: "unreadable", logs: true},
		{name: "in a folder locked since", ask: "n/watched.md", change: func(t *testing.T, root string) { t.Helper(); lock(t, root, "n") }, want: "unreadable", logs: true},
		{name: "in a folder that is a file now", ask: "n/watched.md", change: func(t *testing.T, root string) {
			t.Helper()
			remove(t, root, "n")
			write(t, root, "n", "a file\n")
		}, want: "unreadable", logs: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writeNotes(t, map[string]string{"n/watched.md": body, "n/\u304b\u3099.md": body, ".gitignore": "Archive/\n", "Archive/hidden.md": body})
			from := sources(t, root, nil)
			var logged bytes.Buffer
			from.Log = slog.New(slog.NewTextHandler(&logged, nil))
			h := handlerOf(from)
			if tt.change != nil {
				tt.change(t, root)
			}
			if tt.read == "" {
				tt.read = body
			}
			for range 2 {
				got := serve(t, h, "/freshness/"+tt.ask+"?identity="+identityOf(tt.read))
				if got.Code != http.StatusOK || got.Body.String() != tt.want || got.Header().Get("Cache-Control") != "no-store" {
					t.Errorf("freshness = %d %q, want 200 %q, never cached", got.Code, got.Body, tt.want)
				}
			}
			// The page asks every few seconds; one fault is one line, and a name
			// the folder never had is none.
			if got := strings.Count(logged.String(), "level=WARN"); got != map[bool]int{true: 1}[tt.logs] {
				t.Errorf("asking twice wrote %d warnings, want one at most and only for a listed note:\n%s", got, &logged)
			}
		})
	}
}

func TestAFolderClosedToTheScanIsNotCalledGone(t *testing.T) {
	root := writeNotes(t, map[string]string{"Closed/a/x.md": "words\n", "Closedx/y.md": "words\n"})
	lock(t, root, "Closed")
	h := open(t, root, nil)
	for rel, want := range map[string]string{"Closed/a/x.md": "unreadable", "Closedx/missing.md": "gone"} {
		if got := page(t, h, "/freshness/"+rel+"?identity="+identityOf("words\n")); got != want {
			t.Errorf("freshness of %s = %q, want %q", rel, got, want)
		}
	}
}

// The page is stale when the words it quotes from another note changed, and
// not when the rest of that note did.
func TestFreshnessFollowsTheWordsAPageQuotes(t *testing.T) {
	const host, source = "Host.\n\n![[source#Sec]]\n", "intro\n\n# Sec\n\nInside.\n\n# Tail\n\nOutside.\n"
	stamped := regexp.MustCompile(`data-freshness-embeds="([0-9a-f]{64})"`)
	type state struct {
		h     http.Handler
		stamp string
	}
	at := func(source string) state {
		files := map[string]string{"host.md": host}
		if source != "" {
			files["source.md"] = source
		}
		h := open(t, writeNotes(t, files), nil)
		body := page(t, h, "/notes/host.md")
		holds(t, "the page", body, `data-freshness-identity="`+identityOf(host)+`"`)
		stamp := stamped.FindStringSubmatch(body)
		if stamp == nil {
			t.Fatal("the page does not stamp the words it quotes")
		}
		return state{h: h, stamp: stamp[1]}
	}
	whole, noNote, noSection := at(source), at(""), at("intro\n\n# Tail\n\nOutside.\n")
	inside, outside := at(strings.Replace(source, "Inside.", "Changed.", 1)), at(strings.Replace(source, "Outside.", "Changed.", 1))
	for _, tt := range []struct {
		name       string
		now, drawn state
		want       string
	}{
		{"nothing changed", whole, whole, "unchanged"},
		{"the quoted words changed", inside, whole, "stale"},
		{"other words changed", outside, whole, "unchanged"},
		{"the quoted note left", noNote, whole, "stale"},
		{"the quoted note arrived", whole, noNote, "stale"},
		{"the quoted note arrived without the section", noSection, noNote, "stale"},
		{"the section arrived", whole, noSection, "stale"},
	} {
		if got := page(t, tt.now.h, "/freshness/host.md?identity="+identityOf(host)+"&embeds="+tt.drawn.stamp); got != tt.want {
			t.Errorf("%s: freshness = %q, want %q", tt.name, got, tt.want)
		}
	}
	for query, want := range map[string]string{
		"": "identity must be", "?identity=abcdef": "identity must be", "?identity=" + strings.Repeat("z", 64): "identity must be",
		"?identity=" + identityOf(host) + "&embeds=": "embeds must be", "?identity=" + identityOf(host) + "&embeds=" + strings.Repeat("z", 64): "embeds must be",
	} {
		if got := serve(t, whole.h, "/freshness/host.md"+query, inEnglish); got.Code != http.StatusBadRequest || !strings.Contains(got.Body.String(), want) {
			t.Errorf("GET /freshness/host.md%s = %d %q, want 400 %q", query, got.Code, got.Body, want)
		}
	}
	if got := serve(t, whole.h, "/freshness/a.txt?identity="+identityOf(host), inEnglish); got.Code != http.StatusNotFound || !strings.Contains(got.Body.String(), wording.FreshnessNotWatchable.In(inEnglish)) {
		t.Errorf("freshness of a file that is no note = %d %q, want 404 and why", got.Code, got.Body)
	}
}
