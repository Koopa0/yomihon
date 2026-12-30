package course_test

import (
	"crypto/sha256"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/course"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/shell"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/vault"
)

const (
	lessons   = "Writing/lessons/golang/"
	readAloud = "<!-- read-aloud: ja -->\n"
)

// courses serves files as a folder under the shared rules file, with each
// request's state changed by change.
func courses(t *testing.T, files map[string]string, contract *schema.Contract, change func(*course.RequestSnapshot)) http.Handler {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := source.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	store, err := snapshot.New(t.Context(), source, slog.New(slog.DiscardHandler), contract, contract.Governance())
	if err != nil {
		t.Fatal(err)
	}
	store.ApproveFiguresBy(func(string, [sha256.Size]byte) (render.Approval, error) { return render.Approved, nil })
	mux := http.NewServeMux()
	course.New(func() course.RequestSnapshot {
		authority, snap := schema.CaptureAuthority(contract, contract.Governance()), store.Current().Capture()
		request := course.RequestSnapshot{Shell: shell.Project("vault", authority, snap), Generation: snap, Authority: authority}
		if change != nil {
			change(&request)
		}
		return request
	}, slog.New(slog.DiscardHandler)).Register(mux)
	return mux
}

func rules(t *testing.T) *schema.Contract {
	t.Helper()
	contract, err := schema.LoadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func get(t *testing.T, h http.Handler, target string, want int) string {
	t.Helper()
	got := httptest.NewRecorder()
	h.ServeHTTP(got, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody))
	if got.Code != want {
		t.Fatalf("GET %s = %d, want %d", target, got.Code, want)
	}
	return got.Body.String()
}

func lesson(body string) string { return "---\ntype: lesson\n---\n" + body + "\n" }

func path(opening, rows string) string {
	return "---\ntype: study-path\nlang: ja\n---\n# Go path\n\n" + opening + "\n\n## data | Data | 資料 {sequence=primary}\n\n" + rows
}

func TestTheCoursePageOpensWhereTheReaderIs(t *testing.T) {
	files := map[string]string{
		"Maps/Caf\u00e9.md":   path("What it is.", "- [[Ghost]]\n- [[Second]]\n- [[Third\u00e9]]\n"),
		"Maps/Bare.md":        "---\ntype: study-path\n---\n## data | Data | 資料 {sequence=primary}\n\n- [[Second]]\n",
		lessons + "Second.md": lesson("body"), lessons + "Third\u00e9.md": lesson("body"), "Elsewhere.md": "body\n",
	}
	const second, third = "/notes/" + lessons + "Second.md", "/notes/" + lessons + "Third%C3%A9.md"
	action := regexp.MustCompile(`<a class="y-cover__open"[^>]*>`)
	for _, tt := range []struct {
		name, query    string
		kept           string
		word, opens    string
		here, bookmark int
	}{
		{name: "a new reader", word: "start", opens: second},
		{name: "a place kept in a lesson", kept: lessons + "Third\u00e9.md", word: "continue", opens: third + "?at=820#a-later-look", bookmark: 1},
		{name: "a place kept elsewhere", kept: "Elsewhere.md", word: "start", opens: second},
		{name: "come from a lesson, spelled either way", query: "?from=" + lessons + "Thirde%CC%81.md", word: "start", opens: second, here: 1},
		{name: "come from elsewhere", query: "?from=Elsewhere.md", word: "start", opens: second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			asked := 0
			h := courses(t, files, rules(t), func(request *course.RequestSnapshot) {
				asked++
				request.Kept, request.Marked = mark.Bookmark{RelPath: tt.kept, Anchor: "a-later-look", Offset: 820}, tt.kept != ""
				request.Finished = map[string]bool{lessons + "Second.md": true}
			})
			body := get(t, h, "/courses/Maps/Cafe%CC%81.md"+tt.query, http.StatusOK)
			if got := action.FindString(body); !strings.Contains(got, `data-course-action="`+tt.word+`"`) || !strings.Contains(got, `href="`+tt.opens+`"`) {
				t.Errorf("the course opens by %s, want %q at %s", got, tt.word, tt.opens)
			}
			for sign, want := range map[string]int{`class="y-lesson y-lesson--here"`: tt.here, `class="y-bookmark"`: tt.bookmark, `data-finished-note="` + lessons + `Second.md">`: 1} {
				if got := strings.Count(body, sign); got != want {
					t.Errorf("the page holds %s %d times, want %d", sign, got, want)
				}
			}
			if asked != 1 {
				t.Errorf("one page is made from %d readings of the folder", asked)
			}
			if !strings.Contains(body, "<p>What it is.</p>") {
				t.Error("the page lacks the course note's opening")
			}
		})
	}
	h := courses(t, files, rules(t), nil)
	if strings.Contains(get(t, h, "/courses/Maps/Bare.md", http.StatusOK), "y-cover__opening") {
		t.Error("a course note with no opening is given one")
	}
	if !strings.Contains(get(t, h, "/courses", http.StatusOK), `<span class="y-row__title" lang="ja">Go path</span>`) {
		t.Error("the list of courses does not name one in its own language")
	}
}

func TestWhatIsNoCourseIsAPageThatSaysSo(t *testing.T) {
	files := map[string]string{"Maps/Path.md": path("", "- [[L]]\n"), lessons + "L.md": lesson("body")}
	h := courses(t, files, rules(t), nil)
	for _, target := range []string{"/courses/Maps/none.md", "/courses/" + lessons + "L.md", "/listen/Maps/none.md"} {
		if body := get(t, h, target, http.StatusNotFound); !strings.Contains(body, `class="y-recovery"`) {
			t.Errorf("GET %s answers with no way on", target)
		}
	}
	data, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "contract.toml"))
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "rules.toml")
	if err = os.WriteFile(name, []byte(strings.Replace(string(data), "role = \"course\"", "role = \"none\"", 1)), 0o600); err != nil { // #nosec G703 -- a file under this test's own folder
		t.Fatal(err)
	}
	broken, err := schema.LoadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	h = courses(t, files, broken, nil)
	for _, target := range []string{"/courses/Maps/Path.md", "/listen/Maps/Path.md"} {
		if body := get(t, h, target, http.StatusServiceUnavailable); !strings.Contains(body, "unknown role") {
			t.Errorf("GET %s does not say which rule closes the courses", target)
		}
	}
}

func TestListeningReadsTheMarkedParagraphsOfTheLessonsInOrder(t *testing.T) {
	files := map[string]string{
		"Maps/Path.md":        path("", "- [[First|Another name]]\n- [[Ghost]]\n- [[Concept]]\n- [[Silent]]\n- [[Second]]\n\n## aside | Aside | 旁\n\n- [[Undeclared]]\n\n## loose | Loose | 散 {sequence=none}\n\n- [[Loose]]\n"),
		lessons + "First.md":  lesson("unmarked\n\n" + readAloud + "<u>いち ![[Clip]] end</u>\n\n" + readAloud + "に。\n\n<!-- read-aloud: en -->\nTwo.\n\n<!-- read-aloud: en_US -->\nMalformed."),
		lessons + "Second.md": lesson(readAloud + "さん。"),
		lessons + "Silent.md": lesson("Nothing marked."),
		lessons + "Clip.md":   "From elsewhere.\n",
	}
	for _, name := range []string{"Untaught", "Undeclared", "Loose"} {
		files[lessons+name+".md"] = lesson(readAloud + name)
	}
	files[lessons+"Concept.md"] = "---\ntype: concept\n---\n" + readAloud + "Concept\n"
	h := courses(t, files, rules(t), nil)
	body := get(t, h, "/listen/Maps/Path.md", http.StatusOK)
	var heard []string
	for _, m := range regexp.MustCompile(`<h2 class="y-listen__title"><a href="([^"]*)">|data-tts="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		heard = append(heard, m[1]+m[2])
	}
	if len(heard) > 1 {
		// What a paragraph with an embed says is the renderer's to decide; that
		// it is one paragraph, and closes what it opened, is asked here.
		heard[1] = "a paragraph with an embed"
	}
	want := []string{"/notes/" + lessons + "First.md", "a paragraph with an embed", "に。", "Two.", "/notes/" + lessons + "Second.md", "さん。"}
	if diff := cmp.Diff(want, heard); diff != "" {
		t.Errorf("the course reads aloud (-want +got):\n%s", diff)
	}
	if open, closed := strings.Count(body, "<u>"), strings.Count(body, "</u>"); open != closed {
		t.Errorf("the page opens %d underlines and closes %d", open, closed)
	}
}

func TestTheCourseOffersListeningWhereThereIsSomethingToHear(t *testing.T) {
	for name, tt := range map[string]struct {
		body  string
		plays bool
	}{
		"a marked paragraph":    {body: readAloud + "いち。", plays: true},
		"one in an embed":       {body: "![[Clip]]", plays: true},
		"none":                  {body: "いち。"},
		"the marker in prose":   {body: "Write read-aloud: ja before it."},
		"a language that is no": {body: "<!-- read-aloud: en_US -->\nOne."},
		"a picture":             {body: "![[d.png]]"},
	} {
		files := map[string]string{"Maps/Path.md": path("", "- [[First]]\n"), lessons + "First.md": lesson(tt.body), lessons + "Clip.md": lesson(readAloud + "に。"), lessons + "d.png": "picture"}
		h := courses(t, files, rules(t), nil)
		body := get(t, h, "/listen/Maps/Path.md", http.StatusOK)
		if plays := strings.Contains(body, "data-tts="); plays != tt.plays || strings.Contains(body, "data-readaloud-controls") != tt.plays {
			t.Errorf("%s: the listening page plays = %v, want %v, with controls only then", name, plays, tt.plays)
		}
		if offers := strings.Contains(get(t, h, "/courses/Maps/Path.md", http.StatusOK), `href="/listen/Maps/Path.md"`); offers != tt.plays {
			t.Errorf("%s: the course offers listening = %v, want %v", name, offers, tt.plays)
		}
		unknown := courses(t, files, rules(t), func(request *course.RequestSnapshot) { request.Authority = nil })
		if strings.Contains(get(t, unknown, "/listen/Maps/Path.md", http.StatusOK), "data-tts=") {
			t.Errorf("%s: a paragraph is read aloud where nothing says what a lesson is", name)
		}
	}
}

// Only the note itself frames a figure.
func TestNoCoursePageFramesAFigure(t *testing.T) {
	h := courses(t, map[string]string{
		"Maps/Path.md": path("Opens. ![[c.html]]", "- [[First]]\n"), "Maps/c.html": "<script>1</script>",
		lessons + "First.md": lesson(readAloud + "いち。![[c.html]]"),
	}, rules(t), nil)
	for _, target := range []string{"/courses/Maps/Path.md", "/listen/Maps/Path.md"} {
		body := get(t, h, target, http.StatusOK)
		for _, frame := range []string{"figure-embed__frame", "/embed/", "allow-scripts"} {
			if strings.Contains(body, frame) {
				t.Errorf("GET %s holds %q", target, frame)
			}
		}
		if target == "/courses/Maps/Path.md" && !strings.Contains(body, "這裡無法顯示") {
			t.Errorf("GET %s does not say a figure is left out", target)
		}
	}
}
