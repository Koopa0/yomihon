package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

func TestEveryReadingAddressAnswers(t *testing.T) {
	t.Parallel()
	site := siteOf(t, governedFiles(t))
	for target, want := range map[string]int{
		"/":                                     200,
		"/courses":                              200,
		"/indexes":                              200,
		"/reports":                              200,
		"/folders":                              200,
		"/journal":                              200,
		"/journal?month=2026-07":                200,
		"/journal?month=banana":                 200,
		"/courses/Maps/study.md":                200,
		"/listen/Maps/study.md":                 200,
		"/notes/Maps/reading.md":                200,
		"/notes/System/reports/2026-09-02.md":   200,
		"/notes/System/reports/2026-09-03.html": 200,
		"/folders/Concepts":                     200,
		"/notes/Concepts/alpha.md":              200,
		"/compare/Concepts/alpha.md?with=Concepts/beta.md": 200,
		"/health":                         200,
		"/search":                         200,
		"/marks":                          200,
		"/preferences":                    200,
		"/notes/Concepts/nothing-here.md": 404,
		"/reports/1999-01-01.html":        404,
		"/courses/Maps/nothing-here.md":   404,
		"/listen/Maps/nothing-here.md":    404,
	} {
		code, page := pageAt(t, site, target)
		if code != want {
			t.Errorf("GET %s = %d, want %d", target, code, want)
		}
		if want == 404 && (!strings.Contains(page, `class="y-recovery"`) || !strings.Contains(page, `id="_y-nav-rail"`)) {
			t.Errorf("GET %s answers without the reading shell, so the reader has nowhere to go", target)
		}
	}
}

// TestThePagesSayWhatIsWrongWithTheRulesFile walks each way a rules file can
// fail a reader, over the pages that depend on it.
func TestThePagesSayWhatIsWrongWithTheRulesFile(t *testing.T) {
	t.Parallel()
	said := func(phrases ...wording.Phrase) string {
		var all []string
		for _, phrase := range phrases {
			all = append(all, phrase.In(wording.En))
		}
		return strings.Join(all, " ")
	}
	for _, tt := range []struct {
		name string
		// before is the rules file the site opens on; after is done to it once
		// the site is open.
		before  string
		after   func(path string) error
		want    []string
		restart bool
	}{
		{name: "sound", before: fixtureRules(t)},
		{
			name: "holding a key nothing reads", before: "not_a_key = 1\n",
			want: []string{said(wording.RestartOnceMended), "not_a_key"}, restart: true,
		},
		{
			name: "edited while it is served", before: fixtureRules(t),
			after: func(path string) error { return os.WriteFile(path, []byte("# another\n"), 0o600) },
			want:  []string{said(wording.ContractChanged, wording.RestartYomihon)}, restart: true,
		},
		{
			name: "refused by its permissions", before: fixtureRules(t),
			after: func(path string) error { return os.Chmod(path, 0) },
			want:  []string{said(wording.ContractOutOfReach)},
		},
		{
			name: "gone", before: fixtureRules(t),
			after: os.Remove,
			want:  []string{said(wording.ContractGone)}, restart: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if strings.Contains(tt.name, "permissions") && (runtime.GOOS == "windows" || os.Geteuid() == 0) {
				t.Skip("a mode keeps no file from this reader")
			}
			root := t.TempDir()
			writeFiles(t, root, governedFiles(t))
			writeFile(t, root, schema.ContractRelPath, tt.before)
			site := siteOver(t, root)
			if tt.after != nil {
				if err := tt.after(filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))); err != nil {
					t.Fatal(err)
				}
			}
			for _, target := range []string{"/", "/courses", "/indexes", "/marks", "/courses/Maps/study.md", "/listen/Maps/study.md"} {
				code, page := pageAt(t, site, target)
				text := words(page)
				for _, want := range tt.want {
					if !strings.Contains(text, want) {
						t.Errorf("GET %s = %d without saying %q", target, code, want)
					}
				}
				if tt.want == nil && strings.Contains(page, "data-home-fault") {
					t.Errorf("GET %s states a fault in a sound rules file", target)
				}
				if !tt.restart && strings.Contains(strings.ToLower(text), "restart yomihon") {
					t.Errorf("GET %s asks for a restart that would mend nothing", target)
				}
				if tt.want != nil && strings.HasSuffix(target, "study.md") && (code != http.StatusServiceUnavailable || strings.Contains(page, `data-nothing="notfound"`)) {
					t.Errorf("GET %s = %d, want 503: the course is there and the rules file is not usable", target, code)
				}
				if tt.want != nil && (target == "/courses" || target == "/indexes") && (strings.Contains(page, "data-index-row") || strings.Contains(page, "data-index-empty")) {
					t.Errorf("GET %s speaks for a declaration that could not be used", target)
				}
			}
			if code, page := pageAt(t, site, "/notes/Concepts/alpha.md"); code != http.StatusOK || !strings.Contains(page, "Alpha") {
				t.Errorf("GET a note = %d, want it read whatever the rules file is", code)
			}
		})
	}
}

// TestStartingSaysHowTheRulesFileWasRead holds the log to the difference
// between a folder with no rules file and one whose rules cannot be used.
func TestStartingSaysHowTheRulesFileWasRead(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, rules, want string
		warned            bool
	}{
		{"none", "", "no rules file", false},
		{"broken", "this is not toml [[[\n", "toml:", true},
		{"a privacy table that cannot be used", fixtureRules(t) + "\n[privacy]\nnever_egress_dirs = [\"/\"]\n", "never_egress_dirs", true},
		{"sound", fixtureRules(t) + "\n[privacy]\nnever_egress_dirs = [\"Private\"]\n", "rules file loaded", false},
	} {
		root := t.TempDir()
		if tt.rules != "" {
			writeFile(t, root, schema.ContractRelPath, tt.rules)
		}
		var logged lockedBuffer
		openReadingSite(t, root, confdir.At(t.TempDir()), slog.New(slog.NewTextHandler(&logged, nil)))
		if got := logged.String(); !strings.Contains(got, tt.want) || strings.Contains(got, "level=WARN") != tt.warned {
			t.Errorf("%s: the log says %q, want %q and a warning = %t", tt.name, got, tt.want, tt.warned)
		}
	}
}

func TestHomeDrawsTheModesTheFolderHolds(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"nothing at all", nil, []string{"folders"}},
		{"notes and no rules file", map[string]string{"Reading club.md": "# Reading club\n"}, []string{"folders"}},
		{"one of each and no rules file", map[string]string{
			"Unit one.md":            "---\ntype: unit\n---\n# Unit one\n",
			"Club.md":                "---\ntype: course\n---\n## Course {sequence=primary}\n- [[Unit one]]\n",
			"Map.md":                 "---\ntype: index\n---\n- [[Unit one]]\n",
			"System/reports/2026.md": "# A report\n",
		}, []string{"courses", "folders", "indexes", "reports"}},
		{"a rules file and one note", map[string]string{
			schema.ContractRelPath: fixtureRules(t),
			"Reading club.md":      "# Reading club\n",
		}, []string{"courses", "indexes", "reports", "folders"}},
	} {
		home := readingPage(t, siteOf(t, tt.files), "/")
		var got []string
		for _, m := range regexp.MustCompile(`data-home-block="(folders|courses|indexes|reports)"`).FindAllStringSubmatch(home, -1) {
			got = append(got, m[1])
		}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("%s: Home's blocks (-want +got):\n%s", tt.name, diff)
		}
	}
}

func TestAnEmptyShelfNamesTheTypeThatFillsIt(t *testing.T) {
	t.Parallel()
	site := siteOf(t, map[string]string{
		schema.ContractRelPath: strings.Replace(fixtureRules(t), "[types.study-path]", "[types.trail-guide]", 1),
	})
	for target, want := range map[string]string{"/courses": "type: trail-guide", "/indexes": "type: moc, source-map, topic-map"} {
		if page := words(readingPage(t, site, target)); !strings.Contains(page, want) {
			t.Errorf("GET %s does not name %q", target, want)
		}
	}
}

// TestHomeListsTheFoldersTheRulesFileChecks reads the folder shelf under each
// declaration, and holds that a folder left off it is still read.
func TestHomeListsTheFoldersTheRulesFileChecks(t *testing.T) {
	t.Parallel()
	const declaration = `checked = ["Concepts", "Sources", "Maps", "Writing", "Synthesis", "Inbox"]`
	row := regexp.MustCompile(`<a [^>]*href="([^"]+)"[^>]* data-desk-item`)
	for _, tt := range []struct {
		name, rules string
		want        []string
	}{
		{"one folder", strings.Replace(fixtureRules(t), declaration, `checked = ["Concepts"]`, 1), []string{"/folders/Concepts", "/notes/Welcome.md"}},
		{"none declared", strings.Replace(fixtureRules(t), declaration, "", 1), []string{"/folders/Concepts", "/folders/Outside", "/notes/Welcome.md"}},
		{"no rules file", "", []string{"/folders/Concepts", "/folders/Outside", "/notes/README.md", "/notes/Welcome.md"}},
	} {
		files := map[string]string{
			"Concepts/deep/chapter.md": "# Chapter\n",
			"Outside/ordinary.md":      "# Ordinary\n\nOrdinary reading stays available.\n",
			"README.md":                "# About\n",
			"Welcome.md":               "# Welcome\n",
		}
		if tt.rules != "" {
			files[schema.ContractRelPath] = tt.rules
		}
		site := siteOf(t, files)
		var got []string
		for _, m := range row.FindAllStringSubmatch(homeBlock(t, readingPage(t, site, "/"), "folders"), -1) {
			got = append(got, html.UnescapeString(m[1]))
		}
		if diff := cmp.Diff(tt.want, got); diff != "" {
			t.Errorf("%s: Home's folders (-want +got):\n%s", tt.name, diff)
		}
		if !strings.Contains(readingPage(t, site, "/folders/Outside"), `href="/notes/Outside/ordinary.md"`) ||
			!strings.Contains(readingPage(t, site, "/notes/Outside/ordinary.md"), "stays available") {
			t.Errorf("%s: a folder outside the checked ones cannot be read", tt.name)
		}
	}
}

func TestEveryPageIsNamedByTheFoldersReadme(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"README.md":       "# Field Notes\n\nWords.\n",
		"Writing/note.md": "# Go Concurrency\n\nBody.\n",
	})
	site := siteOver(t, root)
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	for target, title := range map[string]string{
		"/":                         "Field Notes",
		"/notes/README.md":          "Field Notes",
		"/notes/Writing/note.md":    "Go Concurrency — Field Notes",
		"/search?q=go++concurrency": "Search: go concurrency — Field Notes",
		"/notes/absent.md":          wording.NotFoundKicker.In(wording.En) + " — Field Notes",
	} {
		_, page := pageAt(t, site, target)
		for _, want := range []string{"<title>" + title + "</title>", `<a class="y-brand__vault" href="/">Field Notes</a>`} {
			if !strings.Contains(page, want) {
				t.Errorf("GET %s does not carry %s", target, want)
			}
		}
		if target == "/" && !strings.Contains(page, "<code>"+resolved+"</code>") {
			t.Error("Home does not say where the folder is")
		}
	}
}

// TestWhatTheVaultDoesNotHoldIsNotServed plants a skipped file, an ignored
// folder, a hidden one and a link out of the vault, and asks for each every
// way a reader could meet it.
func TestWhatTheVaultDoesNotHoldIsNotServed(t *testing.T) {
	t.Parallel()
	const secret = "sentinel-the-vault-does-not-hold"
	root := t.TempDir()
	rules := strings.Replace(fixtureRules(t), "[folders]", "[folders]\nignored = [\"courses/*/lab\"]", 1) + "\n[privacy]\nnever_egress_dirs = []\n"
	writeFiles(t, root, map[string]string{
		schema.ContractRelPath:             rules,
		"README.md":                        "---\naliases: Skip me\n---\n" + secret + "\n",
		"courses/C1/lab/Inside.md":         "# Inside\n\n" + secret + "\n",
		"courses/C1/lab/main.go":           secret + "\n",
		"courses/C1/.hidden/Unseen.md":     "# Unseen\n\n" + secret + "\n",
		"courses/C1/modules/Lesson.md":     "# Lesson\n\nLesson body.\n",
		"courses/C1/modules/lab/Shown.txt": "shown\n",
	})
	outside := t.TempDir()
	writeFile(t, outside, "private.md", "# Private\n\n"+secret+"\n")
	unheld := []string{"courses/C1/lab/Inside.md", "courses/C1/lab/main.go", "courses/C1/.hidden/Unseen.md"}
	if err := os.Symlink(filepath.Join(outside, "private.md"), filepath.Join(root, "courses", "C1", "leaked.md")); err == nil {
		unheld = append(unheld, "courses/C1/leaked.md")
	} else if runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	site := siteOver(t, root)

	for _, rel := range unheld {
		for _, route := range []string{"/notes/", "/raw/", "/preview/"} {
			if code, page := pageAt(t, site, route+rel); code == http.StatusOK || strings.Contains(page, secret) {
				t.Errorf("GET %s%s = %d, and holds the file = %t", route, rel, code, strings.Contains(page, secret))
			}
		}
	}
	for _, folder := range []string{"lab", ".hidden"} {
		if code, _ := pageAt(t, site, "/folders/courses/C1/"+folder); code != http.StatusNotFound {
			t.Errorf("GET the folder %s = %d, want 404", folder, code)
		}
	}
	for _, target := range []string{"/folders", "/folders/courses/C1", "/search?q=" + secret, "/search?q=Private"} {
		page := readingPage(t, site, target)
		for _, unheld := range []string{"C1/lab", "C1/.hidden", "leaked.md", `href="/notes/README.md`} {
			if strings.Contains(page, unheld) {
				t.Errorf("GET %s lists %s", target, unheld)
			}
		}
	}
	for _, held := range []struct{ target, want string }{
		{"/folders/courses/C1", `href="/folders/courses/C1/modules"`},
		{"/search?q=Lesson", `href="/notes/courses/C1/modules/Lesson.md`},
		{"/raw/courses/C1/modules/lab/Shown.txt", "shown"},
		{"/notes/README.md", "<p>" + secret + "</p>"},
	} {
		if !strings.Contains(readingPage(t, site, held.target), held.want) {
			t.Errorf("GET %s lost %s", held.target, held.want)
		}
	}

	payload, _, err := judge.RunCheck(t.Context(), &judge.CheckOptions{Root: root, Format: judge.FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	var findings strings.Builder
	if _, err := payload.WriteTo(&findings); err != nil {
		t.Fatal(err)
	}
	for _, unheld := range []string{"C1/lab/", ".hidden", "leaked.md", "README.md"} {
		if strings.Contains(findings.String(), unheld) {
			t.Errorf("check judged %s:\n%s", unheld, findings.String())
		}
	}
}

func TestAFinishedNoteIsSaidWhereverItIsListed(t *testing.T) {
	t.Parallel()
	const unit = "Unit one.md"
	files := map[string]string{
		unit:         "---\ntype: lesson\n---\n# Unit one\n",
		"Course.md":  "---\ntype: course\n---\n## Course {sequence=primary}\n- [[Unit one]]\n",
		"Another.md": "# Another\n",
	}
	site := siteOf(t, files)
	control := regexp.MustCompile(`(?s)data-finish-control="Unit one\.md".*?aria-pressed="(true|false)"`)
	for _, step := range []struct {
		method, pressed string
		signed          int
	}{{"", "false", 0}, {http.MethodPut, "true", 1}, {http.MethodDelete, "false", 0}} {
		if step.method != "" {
			if answer := serve(site, siteRequest(t, step.method, "/finished/Unit%20one.md", nil)); answer.Code != http.StatusNoContent {
				t.Fatalf("%s = %d %s, want 204", step.method, answer.Code, answer.Body)
			}
		}
		page := readingPage(t, site, "/notes/Unit%20one.md")
		if got := control.FindStringSubmatch(page); len(got) != 2 || got[1] != step.pressed {
			t.Errorf("after %q the end of the note draws %q, want its control pressed = %s", step.method, got, step.pressed)
		}
		if got := strings.Count(readingPage(t, site, "/courses/Course.md"), `data-finished-note="Unit one.md">`); got != step.signed {
			t.Errorf("after %q the course signs %d notes, want %d", step.method, got, step.signed)
		}
	}
	root := t.TempDir()
	writeFiles(t, root, files)
	unkept := openReadingSite(t, root, confdir.ConfigDir{}, slog.New(slog.DiscardHandler))
	if page := readingPage(t, unkept, "/notes/Unit%20one.md"); strings.Contains(page, "data-finish-control") {
		t.Error("a note offers to be finished where nothing can be kept")
	}
}

// TestTheSiteRefusesAWriteItDidNotAskFor sends every write from another site
// and to another host name, then the same writes from the reading page.
func TestTheSiteRefusesAWriteItDidNotAskFor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFiles(t, root, governedFiles(t))
	writeFile(t, root, "Plain.md", "# Plain\n\nThe topic particle marks what the sentence is about.\n")
	configDir := t.TempDir()
	site := openReadingSite(t, root, confdir.At(configDir), slog.New(slog.DiscardHandler))
	send := func(method, target, body string, change func(*http.Request)) (int, string) {
		req := siteRequest(t, method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		change(req)
		answer := serve(site, req)
		return answer.Code, answer.Body.String()
	}
	id := strings.Repeat("a", 32)
	for _, w := range []struct{ method, target, body string }{
		{http.MethodPost, "/mark", `{"kind":"thought","path":"Plain.md","body":"a thought"}`},
		{http.MethodPut, "/mark/" + id, `{"seen":{"machine/1":1}}`},
		{http.MethodPatch, "/mark/" + id, `{"seen":{"machine/1":1},"body":"changed"}`},
		{http.MethodDelete, "/mark/" + id, `{"seen":{"machine/1":1}}`},
		{http.MethodPut, "/bookmark", bookmarkBody("Plain.md")},
		{http.MethodDelete, "/bookmark", ""},
		{http.MethodPut, "/finished/Plain.md", ""},
		{http.MethodDelete, "/finished/Plain.md", ""},
		{http.MethodPost, "/preferences", ""},
	} {
		for from, change := range map[string]func(*http.Request){
			"another site":                  func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
			"another vault on this machine": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
			"another origin":                func(r *http.Request) { r.Header.Set("Origin", "https://outside.invalid") },
			"a page that names this machine by another name": func(r *http.Request) {
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				r.Host = "evil.example"
			},
		} {
			if code, _ := send(w.method, w.target, w.body, change); code != http.StatusForbidden {
				t.Errorf("%s %s from %s = %d, want 403", w.method, w.target, from, code)
			}
		}
	}
	if entries, err := os.ReadDir(configDir); err != nil || len(entries) != 0 {
		t.Fatalf("the refused requests left %d entries in the configuration directory, %v", len(entries), err)
	}
	if _, page := send(http.MethodPost, "/mark", "", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); !strings.Contains(page, `id="request-refused-title"`) || !strings.Contains(page, `href="/search"`) {
		t.Error("a refused write answers without the reading shell")
	}

	own := func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }
	place := func(path string) string {
		body, err := json.Marshal(map[string]any{"path": path, "anchor": "", "offset": 0, "identity": strings.Repeat("a", 64)})
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	for _, w := range []struct {
		method, target, body string
		want                 int
	}{
		{http.MethodPost, "/mark", `{"kind":"highlight","path":"Plain.md","quote":"topic particle marks"}`, http.StatusCreated},
		{http.MethodPost, "/mark", `{"kind":"highlight","path":"Plain.md","quote":"words the note never had"}`, http.StatusUnprocessableEntity},
		{http.MethodPut, "/bookmark", place("Maps/nope.md"), http.StatusUnprocessableEntity},
		{http.MethodPut, "/bookmark", place("Maps/a\x00b\nc.md"), http.StatusUnprocessableEntity},
		{http.MethodPut, "/bookmark", place("Plain.md"), http.StatusOK},
		{http.MethodPut, "/finished/Plain.md", "", http.StatusNoContent},
		{http.MethodPut, "/finished/Nowhere.md", "", http.StatusNotFound},
	} {
		if code, answer := send(w.method, w.target, w.body, own); code != w.want {
			t.Errorf("the page's own %s %s %s = %d, want %d: %s", w.method, w.target, w.body, code, w.want, answer)
		}
	}
	if !strings.Contains(readingPage(t, site, "/"), "data-home-continue") {
		t.Error("Home offers no way back to the place that was kept")
	}
}

func TestAMethodAnAddressDoesNotTakeKeepsTheReadingShell(t *testing.T) {
	t.Parallel()
	site := siteOf(t, governedFiles(t))
	for target, allow := range map[string]string{
		"/notes/Concepts/alpha.md": "GET, HEAD",
		"/raw/Concepts/alpha.md":   "GET, HEAD",
		"/preferences":             "GET, HEAD, POST",
	} {
		answer := serve(site, siteRequest(t, http.MethodPut, target, http.NoBody))
		if answer.Code != http.StatusMethodNotAllowed || answer.Header().Get("Allow") != allow || !strings.Contains(answer.Body.String(), `id="request-refused-title"`) {
			t.Errorf("PUT %s = %d, Allow %q; want 405, %q and the reading shell", target, answer.Code, answer.Header().Get("Allow"), allow)
		}
	}
}

func TestTheSiteAnswersOnlyThisMachinesNames(t *testing.T) {
	t.Parallel()
	site := siteOf(t, nil)
	for host, want := range map[string]int{
		"127.0.0.1:9610":        http.StatusOK,
		"localhost:9610":        http.StatusOK,
		"[::1]:9610":            http.StatusOK,
		"127.0.0.1.nip.io:9610": http.StatusForbidden,
		"192.168.1.9:9610":      http.StatusForbidden,
	} {
		req := siteRequest(t, http.MethodGet, "/", http.NoBody)
		req.Host = host
		answer := serve(site, req)
		if answer.Code != want {
			t.Errorf("GET / addressed to %q = %d, want %d", host, answer.Code, want)
		}
		if answer.Header().Get("Content-Security-Policy") == "" || answer.Header().Get("Permissions-Policy") == "" {
			t.Errorf("GET / addressed to %q answers without the browser policies", host)
		}
	}
}

// TestClosingWaitsForWhatStillReadsTheVault closes a site while its watcher
// and one request are both still reading.
func TestClosingWaitsForWhatStillReadsTheVault(t *testing.T) {
	t.Parallel()
	source, err := vault.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stillOpen := func(who string) error {
		if _, scanErr := source.ScanComplete(context.WithoutCancel(t.Context())); scanErr != nil {
			return fmt.Errorf("the vault was closed before %s was done: %w", who, scanErr)
		}
		return nil
	}
	watching, cancel := context.WithCancel(t.Context())
	started, release := make(chan struct{}), make(chan struct{})
	results := make(chan error, 2)
	site := &readingSite{source: source, cancel: cancel, handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
		results <- stillOpen("a request")
	})}
	site.watchers.Go(func() {
		<-watching.Done()
		results <- stillOpen("the watcher")
	})
	go serve(site, siteRequest(t, http.MethodGet, "/", http.NoBody))
	<-started
	closed := make(chan error, 1)
	go func() { closed <- site.close() }()
	<-watching.Done()

	if refused := serve(site, siteRequest(t, http.MethodGet, "/", http.NoBody)); refused.Code != http.StatusServiceUnavailable {
		t.Errorf("a request once closing began = %d, want 503", refused.Code)
	}
	select {
	case err = <-closed:
		t.Errorf("close returned %v with a request still being answered", err)
	default:
	}
	close(release)
	if err = errors.Join(<-results, <-results, <-closed); err != nil {
		t.Error(err)
	}
	if _, err = source.ScanComplete(t.Context()); err == nil {
		t.Error("the vault is still open after close")
	}
}
