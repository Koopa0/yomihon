package note_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/wording"
)

func TestTheHoverCardShowsThePartTheLinkAddresses(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{
		"target.md":   "OPENING\n\n## Addressed\n\nINSIDE\n\nBLOCK[^n] ^marked\n\n[^n]: why\n\n## Next\n\nAFTER\n",
		"sections.md": "---\n---\n\n## First\n\nINSIDE\n\n## Second\n\nAFTER\n",
		"titled.md":   "# Title\n\nOPENING\n\n## A\n\nAFTER\n",
		"long.md":     "OPENING\n\n" + strings.Repeat("A paragraph that puts bytes between the top and the end.\n\n", 600) + "AFTER\n",
		"short.md":    "---\ntype: writing\nlang: ja\n---\nOPENING\n",
	}), rules(t))
	more := wording.PreviewMore.In(inEnglish)
	for _, tt := range []struct {
		target     string
		says, lack []string
	}{
		{target: "target.md?section=addressed", says: []string{"INSIDE", "BLOCK", "y-preview__section", ">Addressed<"}, lack: []string{"OPENING", "AFTER", more}},
		{target: "target.md?section=%5Emarked", says: []string{"BLOCK"}, lack: []string{"OPENING", "INSIDE", "AFTER", "y-preview__section"}},
		{target: "target.md", says: []string{"OPENING", more, `<a class="y-preview__sourcelink" href="/notes/target.md">target`}, lack: []string{"INSIDE", "AFTER"}},
		{target: "sections.md", says: []string{"INSIDE", more}, lack: []string{"AFTER"}},
		{target: "titled.md", says: []string{"Title", "OPENING", more}, lack: []string{"AFTER"}},
		{target: "long.md", says: []string{"OPENING", more}, lack: []string{"AFTER"}},
		{target: "short.md", says: []string{"OPENING", `lang="ja"`}, lack: []string{more}},
		// A place the note does not have is not widened to the whole note.
		{target: "target.md?section=nowhere", says: []string{`Unable to find &#34;#nowhere&#34; in target.`, "y-preview__sourcelink"}, lack: []string{"OPENING", "INSIDE", "AFTER"}},
		{target: "target.md?section=%5Enowhere", says: []string{`Unable to find &#34;#^nowhere&#34; in target.`}, lack: []string{"OPENING", "INSIDE", "AFTER"}},
	} {
		got := serve(t, h, "/preview/"+tt.target, inEnglish)
		body := got.Body.String()
		if got.Code != http.StatusOK || got.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET /preview/%s = %d, Cache-Control %q; want 200, no-store", tt.target, got.Code, got.Header().Get("Cache-Control"))
		}
		holds(t, tt.target, body, append(tt.says, "data-preview-body")...)
		// The card joins a page that has names and addresses of its own.
		lacks(t, tt.target, body, append(tt.lack, "<html", "<script", ` id="`, `href="#`)...)
	}
}
