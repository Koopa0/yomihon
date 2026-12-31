package note_test

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
)

const (
	stillFigure   = "<!doctype html><title>still</title><p>no script</p>\n"
	movingFigure  = "<!doctype html><title>moving</title><script>document.title='one'</script><p>x</p><script>document.title='two'</script>\n"
	refusedFigure = "<!doctype html><noscript><iframe src=\"http://outside.test/\"></iframe></noscript>\n"
	stillFrame    = `<div class="mat"><iframe class="figure-embed__frame" src="/embed/still.html" title="still.html" sandbox="" referrerpolicy="no-referrer" allow="" height="480"></iframe></div>`
	// The two hashes are those of the two scripts movingFigure holds.
	itsOwnScripts = "script-src 'sha256-Pk6kGZ53C/j3zM8I8k1JSRE+kVBXsjQz8VZcsbbwJ2M=' 'sha256-vOHfxP/+BHNtkvm4fGKqR1utplD8WcQxho6/xxY4f0s='"
)

func TestAFigureRunsOnlyTheScriptsThatWereApproved(t *testing.T) {
	approving := func(content string) func(string, [sha256.Size]byte) (render.Approval, error) {
		return func(_ string, sum [sha256.Size]byte) (render.Approval, error) {
			if sum == sha256.Sum256([]byte(content)) {
				return render.Approved, nil
			}
			return render.Lapsed, nil
		}
	}
	scripted := strings.Replace(strings.Replace(sandboxed, "sandbox;", "sandbox allow-scripts;", 1), "script-src 'none'", itsOwnScripts, 1)
	frame := func(attributes string) string {
		return `<iframe class="figure-embed__frame" src="/embed/moving.html" title="moving.html" ` + attributes + `></iframe>`
	}
	const plain = `sandbox="" referrerpolicy="no-referrer" allow="" width="640" height="300"`
	for _, tt := range []struct {
		name     string
		approved func(string, [sha256.Size]byte) (render.Approval, error)
		policy   string
		frame    string
		says     string
	}{
		{name: "no approvals are kept", policy: sandboxed, frame: plain, says: "這個圖解有腳本，目前沒有執行"},
		{
			name: "none is given", policy: sandboxed, frame: plain, says: "這個圖解有腳本，目前沒有執行",
			approved: func(string, [sha256.Size]byte) (render.Approval, error) { return render.Unapproved, nil },
		},
		{name: "another version was approved", approved: approving(movingFigure + " "), policy: sandboxed, frame: plain, says: "核可已失效"},
		{
			name: "the record cannot be read", policy: sandboxed, frame: plain, says: "核可紀錄無法讀取",
			approved: func(string, [sha256.Size]byte) (render.Approval, error) {
				return render.Unapproved, errors.New("bad record")
			},
		},
		{
			name: "these bytes were approved", approved: approving(movingFigure), policy: scripted,
			frame: `sandbox="allow-scripts" referrerpolicy="no-referrer" allow="" width="640" height="300" data-figure-scripts`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from := approvingFigures(t, map[string]string{
				"still.html": stillFigure, "moving.html": movingFigure, "refused.html": refusedFigure, "drawing.svg": "<svg/>",
				"host.md": "![[still.html]]\n\n![[moving.html|640x300]]\n\n![[refused.html]]\n",
			}, nil, tt.approved)
			h := handlerOf(from)
			for name, content := range map[string]string{"still.html": stillFigure, "moving.html": movingFigure} {
				got := serve(t, h, "/embed/"+name)
				policy := sandboxed
				if name == "moving.html" {
					policy = tt.policy
				}
				if got.Code != http.StatusOK || got.Body.String() != content || got.Header().Get("Content-Type") != "text/html; charset=utf-8" {
					t.Errorf("GET /embed/%s = %d %q, want 200 and the file's bytes as a page", name, got.Code, got.Body)
				}
				if p := got.Header().Get("Content-Security-Policy"); p != policy || got.Header().Get("X-Content-Type-Options") != "nosniff" || got.Header().Get("Cache-Control") != "no-store" {
					t.Errorf("GET /embed/%s headers = %v, want the policy %q, nosniff, no-store", name, got.Header(), policy)
				}
				if got := serve(t, unconfined(from), "/embed/"+name); got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "<title>") {
					t.Errorf("GET /embed/%s with no policy to set = %d %q, want 500 and none of the figure", name, got.Code, got.Body)
				}
			}
			refused := serve(t, h, "/embed/refused.html")
			if refused.Code != http.StatusUnprocessableEntity || refused.Header().Get("Content-Security-Policy") != sandboxed || strings.Contains(refused.Body.String(), "outside.test") {
				t.Errorf("GET a refused figure = %d %q, want 422 under the sandbox and none of its bytes", refused.Code, refused.Body)
			}
			for _, name := range []string{"host.md", "drawing.svg", "missing.html"} {
				if got := serve(t, h, "/embed/"+name).Code; got != http.StatusNotFound {
					t.Errorf("GET /embed/%s = %d, want 404: it is not a figure", name, got)
				}
			}

			body := page(t, h, "/notes/host.md")
			holds(t, "the note", body, stillFrame, frame(tt.frame), tt.says)
			lacks(t, "the note", body, `src="/embed/refused.html"`, "approve-figure")
			if tt.policy == sandboxed {
				lacks(t, "the note", body, "allow-scripts", "data-figure-scripts")
			}
		})
	}
}

// approvingFigures is what the pages of files are built from, with the reader's
// approvals.
func approvingFigures(t *testing.T, files map[string]string, contract *schema.Contract, approved func(string, [sha256.Size]byte) (render.Approval, error)) *note.Sources {
	t.Helper()
	from := sources(t, writeNotes(t, files), contract)
	if approved != nil {
		store := scan(t, from.Source, contract)
		store.ApproveFiguresBy(approved)
		from.Snapshot, from.FigureApproved = store.Current, approved
	}
	return from
}

// Only the note itself frames a figure: a card, a sheet or a column that
// quotes the note says the figure is not shown there.
func TestAFigureIsFramedOnlyOnTheNoteThatEmbedsIt(t *testing.T) {
	h := handlerOf(approvingFigures(t, map[string]string{
		"Concepts/japanese/は.md":          "---\ntype: concept\n---\nMarks the topic.\n\n![[moving.html]]\n",
		"Concepts/japanese/moving.html":   movingFigure,
		"Writing/lessons/japanese/L01.md": "---\ntype: lesson\n---\nThe particle [[は]] marks the topic.\n",
	}, rules(t), func(string, [sha256.Size]byte) (render.Approval, error) { return render.Approved, nil }))
	holds(t, "the note", page(t, h, "/notes/Concepts/japanese/は.md"), `sandbox="allow-scripts"`)
	for _, target := range []string{"/preview/Concepts/japanese/は.md", "/notes/Writing/lessons/japanese/L01.md", "/compare/Writing/lessons/japanese/L01.md?with=Concepts%2Fjapanese%2F%E3%81%AF.md"} {
		body := page(t, h, target)
		holds(t, target, body, "這裡無法顯示")
		lacks(t, target, body, "<iframe", "/embed/", "allow-scripts")
	}
}
