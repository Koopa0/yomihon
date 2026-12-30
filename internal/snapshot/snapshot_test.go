package snapshot

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/lexical"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

const concept = "---\ntype: concept\n---\n"

// writeNotes writes each file of a vault, by path, into root.
func writeNotes(tb testing.TB, root string, files map[string]string) {
	tb.Helper()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			tb.Fatalf("mkdir for %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			tb.Fatalf("write %s: %v", rel, err)
		}
	}
}

// testContract writes the shared contract into root, with each pair of edits
// replacing one text by another, and loads it from there.
func testContract(tb testing.TB, root string, edits ...string) *schema.Contract {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		tb.Fatalf("read contract: %v", err)
	}
	text := string(data)
	for pair := range slices.Chunk(edits, 2) {
		if !strings.Contains(text, pair[0]) {
			tb.Fatalf("the contract does not hold %q", pair[0])
		}
		text = strings.Replace(text, pair[0], pair[1], 1)
	}
	writeNotes(tb, root, map[string]string{schema.ContractRelPath: text})
	contract, err := schema.Load(root)
	if err != nil {
		tb.Fatalf("schema.Load: %v", err)
	}
	return contract
}

// withholding is a contract edit that keeps dirs from every program.
func withholding(dirs string) []string {
	return []string{"[rules]\n", "[privacy]\nnever_egress_dirs = [" + dirs + "]\n\n[rules]\n"}
}

// harness is a store over a folder on disk, with the reads, the scan, the clock
// and the log in the test's hands.
type harness struct {
	*Store

	root     string
	reader   *vault.Reader
	contract *schema.Contract
	clock    time.Time

	reads  map[string]int
	scans  int
	fail   map[string]bool
	refuse error
	onRead func(rel string)
	log    []logLine
}

type logLine struct {
	level slog.Level
	text  string // the message, then each attribute as key=value
}

func (h *harness) Enabled(context.Context, slog.Level) bool { return true }
func (h *harness) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *harness) WithGroup(string) slog.Handler            { return h }

//nolint:gocritic // hugeParam: slog.Handler fixes this signature
func (h *harness) Handle(_ context.Context, record slog.Record) error {
	line := logLine{level: record.Level, text: record.Message}
	record.Attrs(func(attr slog.Attr) bool {
		line.text += " " + attr.String()
		return true
	})
	h.log = append(h.log, line)
	return nil
}

// logged are the lines whose message starts with message.
func (h *harness) logged(message string) []logLine {
	return slices.DeleteFunc(slices.Clone(h.log), func(l logLine) bool { return !strings.HasPrefix(l.text, message) })
}

func (h *harness) ScanAvailable(ctx context.Context) (vault.Scan, error) {
	h.scans++
	if h.refuse != nil {
		return vault.Scan{}, h.refuse
	}
	return h.reader.ScanAvailable(ctx)
}

func (h *harness) ReadFile(ctx context.Context, entry vault.Entry) ([]byte, error) {
	h.reads[entry.Path()]++
	if h.fail[entry.Path()] {
		return nil, errors.New("read refused")
	}
	data, err := h.reader.ReadFile(ctx, entry)
	if h.onRead != nil {
		h.onRead(entry.Path())
	}
	return data, err
}

func (h *harness) ObserveRoot() (vault.RootIdentity, error) { return h.reader.ObserveRoot() }

// newHarness is a store over root that has built nothing yet.
func newHarness(tb testing.TB, root string, contract *schema.Contract) *harness {
	tb.Helper()
	reader, err := vault.Open(root)
	if err != nil {
		tb.Fatalf("vault.Open: %v", err)
	}
	tb.Cleanup(func() {
		if err := reader.Close(); err != nil {
			tb.Errorf("Close: %v", err)
		}
	})
	reader.SetBoundary(contract.ScanBoundary())
	h := &harness{root: root, reader: reader, contract: contract, clock: time.Now(), reads: map[string]int{}, fail: map[string]bool{}}
	h.Store = newStore(h, slog.New(h), contract, contract.Governance())
	h.now = func() time.Time { return h.clock }
	return h
}

func (h *harness) start(tb testing.TB) *harness {
	tb.Helper()
	if err := h.buildFirst(tb.Context(), nil); err != nil {
		tb.Fatalf("the first build: %v", err)
	}
	return h
}

// open is a started store over a folder holding files, under the contract
// written into it when there is one.
func open(tb testing.TB, files map[string]string, contract func(root string) *schema.Contract) *harness {
	tb.Helper()
	root := tb.TempDir()
	writeNotes(tb, root, files)
	var c *schema.Contract
	if contract != nil {
		c = contract(root)
	}
	return newHarness(tb, root, c).start(tb)
}

func shared(tb testing.TB, edits ...string) func(string) *schema.Contract {
	tb.Helper()
	return func(root string) *schema.Contract { return testContract(tb, root, edits...) }
}

// after rescans once with the clock moved on.
func (h *harness) after(tb testing.TB, wait time.Duration) *Generation {
	tb.Helper()
	h.clock = h.clock.Add(wait)
	h.rescan(tb.Context())
	return h.Current()
}

func (h *harness) write(tb testing.TB, rel, content string) {
	tb.Helper()
	writeNotes(tb, h.root, map[string]string{rel: content})
}

func search(tb testing.TB, gen *Generation, query string) []string {
	tb.Helper()
	answer, err := gen.Search().Search(lexical.Parse(query), -1)
	if err != nil {
		tb.Fatalf("Search(%q): %v", query, err)
	}
	var paths []string
	for i := range answer.Results {
		paths = append(paths, answer.Results[i].RelPath)
	}
	return paths
}

// TestAGenerationHoldsTheFolder reads one folder with a file of every kind.
// Each is read as often as something is made of its bytes, and only then.
func TestAGenerationHoldsTheFolder(t *testing.T) {
	t.Parallel()

	past := strings.Repeat("padding padding padding\n", render.MaxSourceBytes/24+1)
	h := open(t, map[string]string{
		"Concepts/golang/Alpha.md": "---\ntype: concept\ndomain: written\nlang: ja\n---\nneedle, see [[fig.svg]] and [[huge]]\n",
		"AAA.md":                   "needle\n",
		"README.md":                "needle\n",
		"System/slots/L01.yaml":    "lesson: L01\nslug: l01\ntitle: L\npatterns:\n  - id: p1\n    template: \"{A}\"\n    gloss_zh: \"{A}\"\n    slots:\n      A:\n        fills:\n          - {jp: a, reading: a, zh: a}\n",
		"System/slots/L02.yaml":    "slug: l02\n# " + past,
		"Notes/huge.md":            "needle " + past,
		"Notes/page.html":          "<p>needle</p>",
		"Notes/fig.svg":            "<svg>needle</svg>",
		"Notes/todo.txt":           "needle\n",
		"Notes/é.png":              "",
		"Notes/lab/x.png":          "",
		"Out/there.md":             "needle\n",
	}, shared(t, "[folders]\n", "[folders]\nignored = [\"Out\"]\n"))
	gen := h.Current()

	wantReads := map[string]int{"Concepts/golang/Alpha.md": 1, "AAA.md": 1, "System/slots/L01.yaml": 1, "Notes/page.html": 1}
	if diff := cmp.Diff(wantReads, h.reads); diff != "" || h.scans != 1 {
		t.Errorf("reads of one build, after %d scans (-want +got):\n%s", h.scans, diff)
	}
	if !gen.Freshness().Complete || h.retry {
		t.Error("a file nobody could use held the folder back")
	}
	// The knowledge layer ranks above what is outside it.
	if diff := cmp.Diff([]string{"Concepts/golang/Alpha.md", "AAA.md"}, search(t, gen, "needle")); diff != "" {
		t.Errorf("notes found (-want +got):\n%s", diff)
	}
	answer, err := gen.Search().Search(lexical.Parse("Alpha"), -1)
	if err != nil || len(answer.Results) != 1 || answer.Results[0].Language != "ja" {
		t.Errorf("Search(Alpha) = %+v, %v, want the note in its declared language", answer.Results, err)
	}

	alpha, ok := gen.Note("Concepts/golang/Alpha.md")
	if !ok || alpha.Domain != "golang" {
		t.Errorf("Alpha = %+v, found %t, want it in the domain its folder names", alpha, ok)
	}
	page := gen.Render(alpha.RelPath, alpha.Body, wording.En)
	if !strings.Contains(page.HTML, "/notes/Notes/fig.svg") || !strings.Contains(page.HTML, "/notes/Notes/huge.md") || len(page.Diagnostics) != 0 {
		t.Errorf("Alpha links to files that are there and renders %s, %+v", page.HTML, page.Diagnostics)
	}
	if _, ok := gen.Note("README.md"); ok || !gen.SkipsNote("README.md") {
		t.Error("a name the contract skips was read as a note")
	}
	wantSkipped := []Skipped{{Path: "Notes/huge.md", Reason: overSourceBound, Size: int64(len("needle " + past))}}
	if diff := cmp.Diff(wantSkipped, gen.Skipped()); diff != "" {
		t.Errorf("Skipped (-want +got):\n%s", diff)
	}
	if got := len(h.logged("slot sidecar skipped")); gen.Slots().Len() != 1 || got != 1 {
		t.Errorf("%d practice sidecars, %d said to be too large, want 1 and 1", gen.Slots().Len(), got)
	}
	// Three notes and the one over the bound; the skipped name is no note.
	if got := gen.NoteCount(); got != 3 {
		t.Errorf("NoteCount = %d, want 3", got)
	}

	for _, tt := range []struct {
		path                     string
		missing, outside, folder bool
	}{
		{path: "Notes/fig.svg"},
		{path: "Notes/gone.png", missing: true},
		{path: "Notes/e\u0301.png"},
		{path: "Notes/gone\u0301.png", missing: true},
		{path: ".hidden/gone.png", outside: true},
		{path: "Notes/.hidden/gone.png", outside: true},
		{path: "Out/there.md", outside: true},
		{path: "Out/deep/gone.png", outside: true},
		{path: "Notes", folder: true},
		{path: "Notes/lab", folder: true},
	} {
		if missing, outside, folder := gen.MissingFile(tt.path), gen.OutsideScan(tt.path), gen.IsDirectory(tt.path); missing != tt.missing || outside != tt.outside || folder != tt.folder {
			t.Errorf("%s: missing %t, outside the scan %t, a folder %t, want %t, %t, %t", tt.path, missing, outside, folder, tt.missing, tt.outside, tt.folder)
		}
	}
	if _, held := gen.Entry("Out/there.md"); held || gen.Contains("Out/there.md") {
		t.Error("a folder the contract ignores was walked")
	}
}

// TestRescanPublishesWhatChanged holds the loop to the folder: nothing new is
// published for nothing changed, a change is, and a page still being written
// from the older generation is not mixed with the newer one.
func TestRescanPublishesWhatChanged(t *testing.T) {
	t.Parallel()

	h := open(t, map[string]string{"Host.md": "Host embeds ![[Target]].\n", "Target.md": "first text\n"}, nil)
	first := h.Current()
	shows := func(gen *Generation) string {
		host, _ := gen.Note("Host.md")
		return gen.Render("Host.md", host.Body, wording.En).HTML
	}
	if h.after(t, scanInterval) != first {
		t.Error("an unchanged folder was published again")
	}

	h.write(t, "Target.md", "second text, longer\n")
	h.write(t, "Added.md", "added\n")
	second := h.after(t, scanInterval)
	if !strings.Contains(shows(second), "second text") || !slices.Equal(search(t, second, "added"), []string{"Added.md"}) {
		t.Error("the change was not published")
	}
	if !strings.Contains(shows(first), "first text") {
		t.Error("the older generation reads the newer text")
	}

	// Bytes replaced in place with size and time as they were are not seen by
	// a scan, and are read all the same once in every reconcilePeriod.
	entry, _ := second.Entry("Added.md")
	h.write(t, "Added.md", "adde2\n")
	if err := os.Chtimes(filepath.Join(h.root, "Added.md"), entry.ModTime(), entry.ModTime()); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if h.after(t, reconcilePeriod-time.Second) != second {
		t.Fatal("the scan saw the edit, so the slow read below proves nothing")
	}
	if got := search(t, h.after(t, time.Second), "adde2"); len(got) != 1 {
		t.Error("an edit no scan sees was never published")
	}
}

// TestAFileThatCannotBeRead follows one failure from start to recovery. The
// whole generation is held for the first attempts, then what can be read is
// published with the last copy of what cannot, and says so.
func TestAFileThatCannotBeRead(t *testing.T) {
	t.Parallel()

	const carried, never = "Concepts/Carried.md", "Concepts/Never.md"
	h := open(t, map[string]string{carried: concept + "words first read\n", "fig.html": "<p></p>"}, shared(t))
	whole := h.Current()
	built := whole.Freshness().BuiltAt

	h.fail = map[string]bool{carried: true, never: true, "fig.html": true}
	h.write(t, carried, concept+"words written later\n")
	h.write(t, never, concept)
	blocked := []BlockedSource{{Path: carried, Reason: "read refused"}, {Path: never, Reason: "read refused"}}
	for attempt := 1; attempt < degradeAfter; attempt++ {
		// A folder somebody writes in all the while must still come through.
		h.write(t, "Concepts/Added "+strconv.Itoa(attempt)+".md", concept)
		if h.after(t, scanInterval) != whole {
			t.Fatalf("attempt %d published half a folder", attempt)
		}
		// The page served meanwhile says what is wrong without disowning its
		// own build. The count is of attempts on one state of the folder.
		want := Freshness{BuiltAt: built, Complete: true, LastComplete: built, Blocked: blocked, FailedRetries: 1}
		if diff := cmp.Diff(want, whole.Freshness()); diff != "" {
			t.Errorf("held freshness (-want +got):\n%s", diff)
		}
	}
	h.write(t, "Concepts/Added 3.md", concept)
	degraded := h.after(t, scanInterval)
	want := Freshness{BuiltAt: h.clock, LastComplete: built, Blocked: blocked, FailedRetries: 1}
	if diff := cmp.Diff(want, degraded.Freshness()); diff != "" {
		t.Fatalf("degraded freshness (-want +got):\n%s", diff)
	}
	if _, ok := degraded.Note("Concepts/Added 3.md"); !ok {
		t.Error("a note written beside the failure is not published")
	}
	if note, ok := degraded.Note(carried); !ok || !note.Stale || !strings.Contains(note.Body, "first read") {
		t.Errorf("carried note = %+v, found %t, want the last copy read, marked stale", note, ok)
	}
	if got := search(t, degraded, "first read"); !slices.Equal(got, []string{carried}) {
		t.Errorf("the carried words are found in %v", got)
	}
	if _, ok := degraded.Note(never); ok {
		t.Error("a file never read was given a body")
	}
	if _, ok := degraded.Entry(never); !ok || degraded.Graph().Resolve("Never").Kind != graph.KindUnique {
		t.Error("a file never read is taken for one that is not there")
	}
	if got := degraded.Health().Collisions; len(got) != 0 {
		t.Errorf("the carried copy collides with itself: %v", got)
	}

	h.fail = nil
	recovered := h.after(t, maxRetryDelay)
	if note, _ := recovered.Note(carried); note.Stale || !strings.Contains(note.Body, "written later") {
		t.Errorf("recovered note = %+v, want the text as it is now", note)
	}
	if fresh := recovered.Freshness(); !fresh.Complete || len(fresh.Blocked) != 0 || fresh.FailedRetries != 0 {
		t.Errorf("recovered freshness = %+v", fresh)
	}
	// A page still showing the degraded folder keeps saying so.
	if fresh := degraded.Freshness(); fresh.Complete || len(fresh.Blocked) != 2 {
		t.Errorf("the degraded generation now calls itself whole: %+v", fresh)
	}
}

// TestRetriesBackOff holds what a failure that lasts costs: attempts at
// doubling waits up to a minute, no sooner for the hourly read, and at once when
// a file changes.
func TestRetriesBackOff(t *testing.T) {
	t.Parallel()

	h := open(t, map[string]string{"A.md": "", "fig.html": "<p></p>"}, nil)
	h.fail["A.md"] = true
	h.write(t, "A.md", "changed\n")
	h.reads = map[string]int{}

	var attempts []int
	for tick := range 62 {
		before := h.reads["A.md"]
		h.after(t, scanInterval)
		if h.reads["A.md"] > before {
			attempts = append(attempts, tick)
		}
	}
	if diff := cmp.Diff([]int{0, 1, 3, 7, 15, 31, 61}, attempts); diff != "" {
		t.Errorf("scans that tried again (-want +got):\n%s", diff)
	}
	h.write(t, "B.md", "")
	for range 2 {
		before := h.reads["A.md"]
		h.after(t, scanInterval)
		if h.reads["A.md"] != before+1 {
			t.Error("a change to the folder did not start the waits again")
		}
	}
	before := h.reads["A.md"]
	h.lastRebuild = h.clock.Add(-2 * reconcilePeriod)
	h.after(t, 0)
	if h.reads["A.md"] != before {
		t.Error("the hourly read went ahead of the wait")
	}
}

// TestStartingWithAFileThatCannotBeRead holds that the folder is served at once
// without it and tried again on the next scan.
func TestStartingWithAFileThatCannotBeRead(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeNotes(t, root, map[string]string{"A.md": "a\n", "B.md": "b\n"})
	h := newHarness(t, root, nil)
	h.fail["A.md"] = true
	first := h.start(t).Current()
	if _, ok := first.Note("B.md"); !ok || first.Freshness().Complete {
		t.Errorf("first generation: B found %t, %+v", ok, first.Freshness())
	}
	h.fail = nil
	if _, ok := h.after(t, scanInterval).Note("A.md"); !ok || !h.Current().Freshness().Complete {
		t.Error("the file that can be read again was not")
	}
}

// panicking replaces one of the parsers a note's bytes go through with one that
// panics on a note holding the word poison.
var panicking = map[string]func(*noteParsers){
	"note": func(p *noteParsers) {
		genuine := p.note
		p.note = func(rel string, data []byte) *vault.Note { poison(string(data)); return genuine(rel, data) }
	},
	"search entry": func(p *noteParsers) {
		genuine := p.document
		p.document = func(n *vault.Note) lexical.Document { poison(n.Body); return genuine(n) }
	},
	"planned names": func(p *noteParsers) {
		genuine := p.planned
		p.planned = func(body string, c *schema.Contract) judge.Planned { poison(body); return genuine(body, c) }
	},
	"links": func(p *noteParsers) {
		genuine := p.links
		p.links = func(body string, c *schema.Contract) ([]judge.Citation, []string) {
			poison(body)
			return genuine(body, c)
		}
	},
}

func poison(text string) {
	if strings.Contains(text, "poison") {
		panic("parser broke")
	}
}

// TestAPanicCostsOneNote holds every parser to that: at the start and in a
// later build the folder is served, the note is named with its reason, and the
// log has the stack once for the bytes that caused it.
func TestAPanicCostsOneNote(t *testing.T) {
	t.Parallel()

	const bad, reason = "Bad.md", "panic while parsing this note: parser broke"
	files := map[string]string{bad: "fine words\n", "Good.md": "good, see [[Other]] and [[Owed]]\n", "Other.md": "## 缺口帳\n\n- Owed\n"}
	served := func(t *testing.T, gen *Generation) {
		t.Helper()
		want := []BlockedSource{{Path: bad, Reason: reason, ParsePanic: true}}
		if diff := cmp.Diff(want, gen.Freshness().Blocked); diff != "" || gen.built.complete {
			t.Errorf("blocked (-want +got):\n%s", diff)
		}
		if len(search(t, gen, "good")) != 1 || len(gen.CitedBy("Other.md")) != 1 || !gen.TrackedForwardReference("Owed") {
			t.Error("the panic cost more than its own note")
		}
		if _, ok := gen.Entry(bad); !ok || gen.Graph().Resolve("Bad").Kind != graph.KindUnique || gen.NoteCount() != 3 {
			t.Error("the note is taken for one that is not there")
		}
	}
	for name, breakParser := range panicking {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := open(t, files, nil)
			genuine := h.parsers
			breakParser(&h.parsers)
			h.write(t, bad, "poison\n")
			for range degradeAfter {
				h.after(t, maxRetryDelay)
			}
			served(t, h.Current())
			if note, ok := h.Current().Note(bad); !ok || !note.Stale || note.Body != "fine words\n" {
				t.Errorf("the note = %+v, found %t, want the last good copy", note, ok)
			}
			panics := func() []logLine {
				return slices.DeleteFunc(slices.Clone(h.log), func(l logLine) bool { return l.level != slog.LevelError })
			}
			if len(h.logged(logPanicRepeated)) == 0 {
				t.Error("the later attempts say nothing of the panic")
			}
			if got := panics(); len(got) != 1 || !strings.Contains(got[0].text, "path="+bad) || !strings.Contains(got[0].text, "poison(") {
				t.Errorf("errors logged = %v, want one with the note and the stack", got)
			}
			h.write(t, bad, "poison again\n")
			h.after(t, maxRetryDelay)
			if len(panics()) != 2 {
				t.Error("other bytes that panic were not reported")
			}
			broken := h.parsers
			h.parsers = genuine
			if gen := h.after(t, maxRetryDelay); !gen.Freshness().Complete {
				t.Errorf("the note parses again and freshness = %+v", gen.Freshness())
			}
			h.parsers = broken
			h.after(t, reconcilePeriod)
			if len(panics()) != 3 {
				t.Error("bytes that panic again after a good read were not reported")
			}

			fresh := newHarness(t, h.root, nil)
			breakParser(&fresh.parsers)
			served(t, fresh.start(t).Current())
			if _, ok := fresh.Current().Note(bad); ok {
				t.Error("a note never parsed was served as read")
			}
		})
	}
}

// TestAContractThatChangesClosesWhatItGranted holds both authorities read from
// it, the course list and what a program may read. A file that is gone for a
// moment, at the start or later, closes them only until it is back unchanged;
// other bytes close them until the next start.
func TestAContractThatChangesClosesWhatItGranted(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"Concepts/A.md": concept, "Diary/D.md": concept, "System/templates/Card.md": "---\ntype: concept\ndraft: true\n---\n",
		"Maps/C.md": "---\ntype: study-path\n---\n## Main {sequence=primary}\n- [[A]]\n",
	}
	root := t.TempDir()
	writeNotes(t, root, files)
	contract := testContract(t, root, withholding(`"Diary"`)...)
	h := newHarness(t, root, contract)
	at := filepath.Join(root, filepath.FromSlash(schema.ContractRelPath))
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatalf("Rename: %v", err)
		}
	}
	granted := func(gen *Generation) bool {
		t.Helper()
		courses, artifacts := gen.Navigation().PathCount() == 1, gen.ArtifactPolicy().Available()
		if artifacts != courses || artifacts == gen.Navigation().DeclaredClosure().Closed() {
			t.Errorf("courses listed %t, artifact policy open %t: the two disagree", courses, artifacts)
		}
		return artifacts
	}

	move(at, at+".away")
	atStart := h.start(t).Current()
	move(at+".away", at)
	if granted(atStart) {
		t.Error("a start that could not read the contract lists its courses")
	}
	open := h.after(t, scanInterval)
	if !granted(open) {
		t.Fatal("the contract came back unchanged and its courses did not")
	}
	move(at, at+".away")
	gap := h.after(t, scanInterval)
	move(at+".away", at)
	if granted(gap) {
		t.Error("a build that could not read the contract lists its courses")
	}
	open = h.after(t, scanInterval)
	if !granted(open) || !open.PrivacyPolicy().Available() || open.PrivacyPolicy().EgressAllowed("Diary/D.md") {
		t.Fatal("the contract came back unchanged and its grants did not")
	}

	request := open.Capture()
	h.write(t, schema.ContractRelPath, "not = [valid toml")
	// A page already being written keeps the answer it began with.
	if !request.ArtifactPolicy().Available() || len(search(t, request, "type:concept draft:false")) != 2 {
		t.Error("a request in flight lost the contract it was started under")
	}
	if _, err := open.Capture().Search().Search(lexical.Parse("draft:true"), -1); !errors.Is(err, lexical.ErrMetadataUnavailable) {
		t.Errorf("a metadata search under a changed contract = %v, want it refused", err)
	}
	for range 2 {
		changed := h.after(t, scanInterval)
		if granted(changed) || changed.PrivacyPolicy().Available() || changed.PrivacyPolicy().EgressAllowed("Concepts/A.md") {
			t.Error("a changed contract still grants something")
		}
		if !changed.ArtifactPolicy().IsNonInstance("System/templates/Card.md") {
			t.Error("the change made a note of a template")
		}
		if got := search(t, changed, "Card"); len(got) != 1 {
			t.Errorf("plain search under a changed contract finds %v", got)
		}
		testContract(t, root, withholding(`"Diary"`)...)
	}
}

// TestAFolderWithoutAContractThatCanBeRead holds the two ways there: with no
// contract the built-in roles apply and nothing is withheld; with one that
// cannot be read the notes are listed and the courses are not.
func TestAFolderWithoutAContractThatCanBeRead(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeNotes(t, root, map[string]string{
		"C.md": "---\ntype: study-path\n---\n## Main {sequence=primary}\n- [[Ghost]]\n",
		"I.md": "---\ntype: index\n---\n- [[C]]\n",
	})
	for governance, courses := range map[schema.Governance]int{schema.Ungoverned(): 1, schema.Unreadable(errors.New("line 42")): 0} {
		h := newHarness(t, root, nil)
		h.capabilities = h.contract.Capabilities(governance)
		m := h.start(t).Current().Navigation()
		if m.PathCount() != courses || m.MapCount() != courses || m.DeclaredClosure().Closed() == (courses == 1) || len(m.KnowledgeNotes()) != 2 {
			t.Errorf("%+v: %d courses, %d maps, closed %t, %d notes, want %d courses and maps and both notes",
				governance, m.PathCount(), m.MapCount(), m.DeclaredClosure().Closed(), len(m.KnowledgeNotes()), courses)
		}
	}
}

// TestANameThatCannotBeUsedHoldsNothingBack holds a file whose name another
// one has, or no program can read, to its own row.
func TestANameThatCannotBeUsedHoldsNothingBack(t *testing.T) {
	t.Parallel()

	const composed, decomposed = "Notes/\u304c.md", "Notes/\u304b\u3099.md"
	h := open(t, map[string]string{decomposed: concept}, shared(t))
	h.write(t, composed, concept)
	if entries, err := os.ReadDir(filepath.Join(h.root, "Notes")); err != nil || len(entries) != 2 {
		t.Skipf("this filesystem folds the two spellings into one: %d entries, %v", len(entries), err)
	}
	want := []Skipped{{Path: composed, Reason: vault.SkipSameName.String(), Kind: vault.SkipSameName, Spelled: composed, Kept: decomposed}}
	if err := os.WriteFile(filepath.Join(h.root, "Notes")+"/\x93\xfa.md", nil, 0o600); err == nil {
		want = append([]Skipped{{Path: "Notes/%93%FA.md", Reason: vault.SkipNotUTF8.String(), Kind: vault.SkipNotUTF8}}, want...)
	}
	h.write(t, "Notes/Fresh.md", concept)
	gen := h.after(t, scanInterval)
	if diff := cmp.Diff(want, gen.Skipped()); diff != "" {
		t.Errorf("Skipped (-want +got):\n%s", diff)
	}
	if _, ok := gen.Note("Notes/Fresh.md"); !ok || h.retry || !gen.Freshness().Complete {
		t.Error("the name held the rest of the folder back")
	}
}

// TestTheFolderMovedAway holds what the reader is told when another folder, or
// none, answers to the address the server was started with, on every generation
// a page may hold and through a failed build and a refused scan, until the
// folder is back.
func TestTheFolderMovedAway(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "vault")
	writeNotes(t, root, map[string]string{"A.md": "a\n"})
	h := newHarness(t, root, nil).start(t)
	held := h.Current().Capture()
	rename := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatalf("Rename: %v", err)
		}
	}
	says := func(step string, want *RootNotice) {
		t.Helper()
		for range degradeAfter {
			h.after(t, maxRetryDelay)
		}
		for _, gen := range []*Generation{held, h.Current()} {
			if diff := cmp.Diff(want, gen.Freshness().Root); diff != "" {
				t.Errorf("%s (-want +got):\n%s", step, diff)
			}
		}
	}
	replaced := &RootNotice{SelectedPath: root, OpenedName: h.reader.Name()}
	gone := &RootNotice{SelectedPath: root, OpenedName: h.reader.Name(), Unconfirmed: true}

	says("where it was", nil)
	rename(root, root+".old")
	writeNotes(t, root, map[string]string{"B.md": "b\n"})
	says("another folder there", replaced)
	writeNotes(t, root+".old", map[string]string{"A.md": "a, edited\n"})
	h.fail["A.md"] = true
	says("and a build that fails", replaced)
	h.fail = nil
	h.refuse = errors.New("scan refused")
	says("and a scan that fails", replaced)
	h.refuse = nil
	rename(root, root+".new")
	says("no folder there", gone)
	rename(root+".old", root)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	h.rescan(canceled)
	if held.Freshness().Root == nil {
		t.Error("a scan that was stopped answered for the folder")
	}
	says("back again", nil)

	var told []string
	for _, line := range h.log {
		if strings.HasPrefix(line.text, "vault root identity") {
			told = append(told, strings.Join(strings.Fields(line.text)[:4], " "))
			if !strings.Contains(line.text, "selected_path="+root) {
				t.Errorf("the log does not name the folder: %s", line.text)
			}
		}
	}
	if diff := cmp.Diff([]string{"vault root identity changed;", "vault root identity unconfirmed;"}, told); diff != "" {
		t.Errorf("logged once for each (-want +got):\n%s", diff)
	}
}

// TestATroubleIsLoggedOnce holds the log to news: a scan refused for one cause
// is one line until the cause changes or it ends, and a file refused is one line
// until a build that finished saw it read.
func TestATroubleIsLoggedOnce(t *testing.T) {
	t.Parallel()

	h := open(t, map[string]string{"a.html": "", "z.md": ""}, nil)
	for _, cause := range []string{"denied", "denied", "too many files"} {
		h.refuse = errors.New(cause)
		h.after(t, scanInterval)
	}
	h.refuse = nil
	h.after(t, scanInterval)
	h.after(t, scanInterval)
	if refused, resumed := len(h.logged(logScanRefused)), len(h.logged(logScanResumed)); refused != 2 || resumed != 1 {
		t.Errorf("the log has %d refusals and %d ends, want 2 and 1", refused, resumed)
	}

	edits := 0
	build := func(ctx context.Context, fail bool, want int, when string) {
		t.Helper()
		edits++
		h.write(t, "z.md", strings.Repeat("x", edits))
		h.fail["a.html"] = fail
		h.rescan(ctx)
		if got := len(h.logged(logSourceUnavailable)); got != want {
			t.Errorf("%s: %d refusals logged, want %d", when, got, want)
		}
	}
	build(t.Context(), true, 1, "the first refusal")
	build(t.Context(), true, 1, "the same again")
	ctx, cancel := context.WithCancel(t.Context())
	h.onRead = func(rel string) {
		if rel == "z.md" {
			cancel()
		}
	}
	build(ctx, false, 1, "read by a build that was stopped")
	h.onRead = nil
	build(t.Context(), true, 1, "refused still")
	build(t.Context(), false, 1, "read by a build that finished")
	build(t.Context(), true, 2, "refused anew")
}

// TestProgress holds what a page waiting for the first build is told: how many
// files of how many, and in which folder.
func TestProgress(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeNotes(t, root, map[string]string{"A.md": "", "go/B.md": "", "go/deep/C.md": ""})
	h := newHarness(t, root, nil)
	progress := new(Progress)
	h.onRead = func(rel string) {
		done, total := progress.Files()
		folder := path.Dir(rel)
		if folder == "." {
			folder = ""
		}
		if done != len(h.reads)-1 || total != 3 || progress.Folder() != folder {
			t.Errorf("reading %s: %d of %d in %q", rel, done, total, progress.Folder())
		}
	}
	if _, err := New(t.Context(), h, slog.New(h), nil, schema.Ungoverned(), WithProgress(progress)); err != nil {
		t.Fatalf("New: %v", err)
	}
	if done, total := progress.Files(); len(h.reads) != 3 || done != 3 || total != 3 || progress.Folder() != "" {
		t.Errorf("after %d reads: %d of %d in %q, want 3 of 3 and no folder", len(h.reads), done, total, progress.Folder())
	}
}

// TestReadersRunBesideRescans gives the race detector the handoff from the loop
// to a page.
func TestReadersRunBesideRescans(t *testing.T) {
	t.Parallel()

	h := open(t, map[string]string{"A.md": ""}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			gen := h.Current()
			_, _ = gen.Note("A.md")
			_, _ = gen.Freshness(), gen.Search().Len()
		}
	}()
	for i := range 5 {
		h.write(t, "A.md", strings.Repeat("x", i+1))
		h.after(t, 0)
	}
	cancel()
	<-done
	if note, _ := h.Current().Note("A.md"); note.Body != "xxxxx" {
		t.Errorf("after the last edit the note reads %q", note.Body)
	}
}
