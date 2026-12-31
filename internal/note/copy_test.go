package note_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/schema/schematest"
)

const withholdsPrivate = "[privacy]\nnever_egress_dirs = [\"Private\"]\n\n[rules]\n"

// copying is a folder with a note anyone may copy from, a note and a drafted
// thought the owner keeps back, and marks in both notes. The rules file is the
// folder's own.
func copying(t *testing.T, privacy string) (h http.Handler, root string, ids map[string]string) {
	t.Helper()
	root = writeNotes(t, map[string]string{
		"Worker.md":        "---\ntype: lesson\ntitle: Worker\n---\nIntro.\n\n## Loop\n\nRead *this* first.\n\n```go\nfor {\n\twork()\n}\n```\n",
		"Shows.md":         "---\ntype: lesson\n---\nOpen words.\n\n![[Diary]]\n",
		"Private/Diary.md": "---\ntype: lesson\n---\n## Today\n\nA private sentence.\n",
		"Private/Draft.md": "---\ntype: thought\ndraft: true\ntitle: A private draft\nbased_on: \"[[Diary]]\"\n---\nIts words.\n",
	})
	setRules(t, root, privacy)
	h, _ = keepingMarks(t, sources(t, root, schematest.Load(t, root)), t.TempDir())
	ids = map[string]string{}
	for name, body := range map[string]string{
		"code":    `{"kind":"question","path":"Worker.md","anchor":"loop","quote":"for { work() }","body":"when does it end?"}`,
		"line":    `{"kind":"highlight","path":"Worker.md","anchor":"loop","quote":"Read this first."}`,
		"section": `{"kind":"thought","path":"Worker.md","anchor":"loop","body":"about the loop"}`,
		"private": `{"kind":"thought","path":"Private/Diary.md","anchor":"today","quote":"A private sentence.","body":"private words"}`,
	} {
		ids[name] = keep(t, h, body).ID
	}
	return h, root, ids
}

func setRules(t *testing.T, root, privacy string) {
	t.Helper()
	write(t, root, schema.ContractRelPath, rulesText(t, rulesFolder(t, "[rules]\n", privacy)))
}

// cite asks for a passage as it would be pasted elsewhere.
func cite(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/cite", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	got := httptest.NewRecorder()
	h.ServeHTTP(got, request)
	return got
}

func TestWhatIsCopiedNamesItsSource(t *testing.T) {
	h, _, ids := copying(t, withholdsPrivate)
	for name, want := range map[string]string{
		"code":    "> ```go\n> for {\n> \twork()\n> }\n> ```\n\n— [Worker](Worker.md)，Loop\n\nwhen does it end?\n",
		"line":    "> Read this first.\n\n— [Worker](Worker.md)，Loop\n",
		"section": "— [Worker](Worker.md)，Loop\n\nabout the loop\n",
	} {
		if diff := cmp.Diff(want, page(t, h, "/mark/"+ids[name]+"/copy")); diff != "" {
			t.Errorf("the copy of the mark on a %s (-want +got):\n%s", name, diff)
		}
	}
	all := page(t, h, "/marks/copy")
	last := -1
	for _, want := range []string{"\n## 未解決的疑問\n", "when does it end?", "\n## 想法\n", "about the loop", "\n## 劃線\n", "Read this first."} {
		at := strings.Index(all, want)
		if at <= last {
			t.Errorf("%q is out of its place in the copied list:\n%s", want, all)
		}
		last = at
	}
	lacks(t, "the copied highlights", page(t, h, "/marks/copy?kind=highlight"), "about the loop")
	for _, target := range []string{"/mark/0123456789abcdef0123456789abcdef/copy", "/marks/copy?kind=resolved"} {
		if got := serve(t, h, target).Code; got != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404: there is nothing to copy", target, got)
		}
	}

	for body, want := range map[string]string{
		`{"path":"Worker.md","anchor":"","quote":"Intro.\n\nLoop"}`:                             "> Intro.\n>\n> Loop\n\n— [Worker](Worker.md)\n",
		`{"path":"Worker.md","anchor":"loop","quote":"\twork()\n","code":true,"language":"go"}`: "> ```go\n> \twork()\n> ```\n\n— [Worker](Worker.md)，Loop\n",
	} {
		if got := cite(t, h, body); got.Code != http.StatusOK || got.Body.String() != want {
			t.Errorf("POST /cite %s = %d %q, want 200 %q", body, got.Code, got.Body, want)
		}
	}
	for body, want := range map[string]int{
		`{"path":"Worker.md","quote":" "}`: http.StatusBadRequest, `path=Worker.md`: http.StatusBadRequest,
		`{"path":"Gone.md","quote":"x"}`:                                      http.StatusNotFound,
		`{"path":"Worker.md","quote":"` + strings.Repeat("x", 300<<10) + `"}`: http.StatusBadRequest,
	} {
		if got := cite(t, h, body).Code; got != want {
			t.Errorf("POST /cite %.60s = %d, want %d", body, got, want)
		}
	}
}

// A copy leaves for somewhere else. What the owner keeps back never leaves this
// way, and where the rules do not say what that is, nothing does.
func TestAWithheldNoteIsNeverCopied(t *testing.T) {
	for _, tt := range []struct {
		name, privacy string
		open          bool
	}{
		{name: "declared", privacy: withholdsPrivate, open: true},
		{name: "undeclared", privacy: "[rules]\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _, ids := copying(t, tt.privacy)
			if got := serve(t, h, "/mark/"+ids["private"]+"/copy").Code; got != http.StatusForbidden {
				t.Errorf("a copy of the mark = %d, want 403", got)
			}
			if got := cite(t, h, `{"path":"Private/Diary.md","anchor":"today","quote":"A private sentence."}`).Code; got != http.StatusForbidden {
				t.Errorf("a copy of the passage = %d, want 403", got)
			}
			if got := cite(t, h, `{"path":"Shows.md","anchor":"today","quote":"A private sentence."}`).Code; got != http.StatusForbidden {
				t.Errorf("a copy of the passage from a note that embeds it = %d, want 403", got)
			}
			if got := cite(t, h, `{"path":"Shows.md","anchor":"today","quote":"Open words."}`); tt.open && got.Body.String() != "> Open words.\n\n— [Shows](Shows.md)\n" {
				t.Errorf("a copy of the note's own words = %d %q", got.Code, got.Body)
			}
			copied := serve(t, h, "/marks/copy").Body.String()
			lacks(t, "the copied list", copied, "private", "Diary")
			list := page(t, h, "/marks")
			holds(t, "the list", list, "A private draft")
			row := func(name string) string {
				_, row, _ := strings.Cut(list, `data-mark-row="`+ids[name]+`"`)
				row, _, _ = strings.Cut(row, "data-mark-row=")
				return row
			}
			for what, got := range map[string]bool{
				"the copied list holds the open note":   strings.Contains(copied, "about the loop"),
				"the open note offers a copy":           strings.Contains(page(t, h, "/notes/Worker.md"), `data-mbar="copy"`),
				"the open note can be cited":            strings.Contains(page(t, h, "/notes/Worker.md"), "data-marks-cite"),
				"the list offers a copy of itself":      strings.Contains(list, "data-marks-copy="),
				"the row of an open mark offers a copy": strings.Contains(row("line"), `data-mark-act="copy"`),
			} {
				if got != tt.open {
					t.Errorf("%s = %v, want %v", what, got, tt.open)
				}
			}
			lacks(t, "the withheld note", page(t, h, "/notes/Private/Diary.md"), `data-mbar="copy"`, "data-marks-cite")
			holds(t, "the row of a withheld mark", row("private"), "private words")
			lacks(t, "the row of a withheld mark", row("private"), `data-mark-act="copy"`)
		})
	}
}

func TestACopyAsksTheRulesFileAsItIsNow(t *testing.T) {
	h, root, ids := copying(t, withholdsPrivate)
	setRules(t, root, strings.Replace(withholdsPrivate, `"Private"`, `""`, 1))
	if got := serve(t, h, "/mark/"+ids["line"]+"/copy").Code; got != http.StatusForbidden {
		t.Errorf("a copy under a declaration that can no longer be honoured = %d, want 403", got)
	}
}

func TestTheMarksPageIsNarrowedAndGroupedByNote(t *testing.T) {
	h, _, ids := copying(t, withholdsPrivate)
	thoughts := page(t, h, "/marks?kind=thought")
	holds(t, "the thoughts", thoughts, `data-mark-row="`+ids["section"]+`"`, `data-mark-row="`+ids["private"]+`"`)
	lacks(t, "the thoughts", thoughts, `data-mark-row="`+ids["code"]+`"`, `data-mark-row="`+ids["line"]+`"`)
	groups := strings.Split(page(t, h, "/marks?order=source"), `class="y-marksnote"`)
	if len(groups) != 3 {
		t.Fatalf("by note the page has %d headings, want one for each of two notes", len(groups)-1)
	}
	holds(t, "the diary", groups[1], `data-mark-row="`+ids["private"]+`"`)
	holds(t, "the worker", groups[2], `data-mark-row="`+ids["code"]+`"`, `href="/notes/Worker.md#mark-`+ids["line"]+`"`)
}
