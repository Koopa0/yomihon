package note_test

import (
	"html"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/koopa0/yomihon/internal/wording"
)

// conditionsOf is the list of what is wrong with the note, beside its text.
func conditionsOf(t *testing.T, body string) string {
	t.Helper()
	return between(t, body, `<div class="y-diaglist">`, "</section>")
}

const inEnglish = wording.En

func TestTheNotePageListsTheLinksThatReachNothing(t *testing.T) {
	const cites = "---\ntype: concept\ncreated: 2026-06-01\nbased_on: \"[[Citing]]\"\n---\n"
	h := open(t, writeNotes(t, map[string]string{
		"Maps/plan.md":    "---\ntype: topic-map\n---\n## 缺口帳\n- Vector Clocks（暫定）\n",
		"Notes/there.png": "picture",
		"Notes/é.png":     "picture",
		"Notes/Long.md":   "---\n---\n# The Long Title\n",
		"Notes/A.md":      "---\n---\n# Shared Name\n\n## Part\n\nFIRST\n\n## Part\n\nSECOND\n",
		"Notes/B.md":      "---\n---\n# Shared Name\n",
		"Notes/Citing.md": cites + "# Citing\n\n[[Vector Clocks]] [[Byzantine Broadcast]] [[Nobody#Part]] [[The Long Title]] [[Shared Name]]\n\n" +
			"![gone](./gone.png) ![there](./there.png) ![other spelling](./e\u0301.png)\n\n![[A#Part]]\n",
	}), rules(t))
	body := page(t, h, "/notes/Notes/Citing.md", inEnglish)
	conditions := html.UnescapeString(conditionsOf(t, body))
	holds(t, "note health", conditions, "Byzantine Broadcast", "<code>Nobody</code>", "<code>Part</code>", "The Long Title", "Shared Name", "Notes/gone.png", "A#Part")
	lacks(t, "note health", conditions, "Vector Clocks", "there.png", "é.png", "embed-fragment-repeated")
	if got := strings.Count(body, `class="image-missing"`); got != 1 {
		t.Errorf("%d pictures are marked missing, want the one the vault does not hold", got)
	}
	holds(t, "the excerpt", body, "FIRST")
	lacks(t, "the excerpt", body, "SECOND")
}

func TestTheNotePageNamesTheFieldTheRulesRefuse(t *testing.T) {
	const lesson = "---\ntype: lesson\ncreated: 2026-06-01\n"
	for _, tt := range []struct {
		name, note string
		says, not  []string
	}{
		{name: "a type the rules do not list", note: "---\ntype: memorandum\ncreated: 2026-06-01\n---\n", says: []string{"<code>type</code>", "memorandum", "<code>study-path</code>"}},
		{name: "a value off its list", note: lesson + "level: 123\n---\n", says: []string{"<code>level</code>", "<code>123</code>", "<code>fundamental</code>"}},
		{name: "markup in a value", note: lesson + "slug: '<b onclick=\"x\">y</b>'\n---\n", says: []string{"<code>slug</code>", "&lt;b onclick="}, not: []string{`<b onclick=`}},
		{name: "a field nobody declared", note: lesson + "extra: 1\n---\n", says: []string{"<code>extra</code>"}},
		{name: "a field left out", note: "---\ntype: writing\n---\n", says: []string{"<code>created</code>"}},
		{name: "a concept with no source", note: "---\ntype: concept\ncreated: 2026-06-01\n---\n", says: []string{"<code>based_on, source_locator</code>"}},
		{
			name: "an unquoted link", note: "---\ntype: concept\ncreated: 2026-06-01\nbased_on: [[Note]]\n---\n",
			says: []string{"<code>based_on: [&#34;[[Note]]&#34;]</code>"}, not: []string{"schema.reference_nested_sequence"},
		},
		{
			name: "YAML that does not parse", note: "---\ntype: writing\n'<script>&': one\n'<script>&': two\n---\n",
			says: []string{"mapping key &#34;&lt;script&gt;&amp;&#34; already defined at line 3"}, not: []string{"schema.frontmatter", "<script>&"},
		},
		{name: "a fence that never closes", note: "---\ntype: writing\n--\n", says: []string{wording.FrontmatterNeverCloses.In(inEnglish)}, not: []string{"data-schema-notice"}},
		{name: "no block where one is asked for", note: "", says: []string{"no frontmatter block is present"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := writeNotes(t, map[string]string{"Writing/Odd.md": tt.note + "\nReadable body.\n"})
			contract := rules(t, "frontmatter_optional = true", "frontmatter_optional = false")
			body := page(t, open(t, root, contract), "/notes/Writing/Odd.md", inEnglish)
			holds(t, "the page", body, append(tt.says, "Readable body.")...)
			lacks(t, "the page", body, tt.not...)
		})
	}
}

func TestTOMLFieldsAreSaidNotToBeReadAndAreNotTheText(t *testing.T) {
	h := open(t, writeNotes(t, map[string]string{"post.md": "+++\ntitle = \"Molybdenum\"\n+++\n\nThe first paragraph.\n"}), nil)
	body := page(t, h, "/notes/post.md")
	lacks(t, "the page", body, "Molybdenum")
	holds(t, "note health", conditionsOf(t, body), wording.DiagFrontmatterTOMLNote.In(wording.ZhHant))
}

func TestANoteWithNothingToReadSaysSo(t *testing.T) {
	for content, empty := range map[string]bool{
		"": true, "---\nlang: ja\n---\n# Empty\n\n": true, "%%A hidden draft.%%\n": true,
		"%%\nNever closed.\n": false, "![An illustration](a.png)\n": false,
	} {
		body := page(t, open(t, writeNotes(t, map[string]string{"N.md": content, "a.png": "picture"}), nil), "/notes/N.md", inEnglish)
		if got := strings.Contains(body, "This note has no content yet."); got != empty {
			t.Errorf("a note of %q says it is empty = %v, want %v", content, got, empty)
		}
		lacks(t, "the page", body, "hidden draft", "Never closed")
	}
}

// The words read last are better than none, and the reader is told that is what
// they are.
func TestANoteThatShutAfterItWasReadIsShownAsItLastWas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := writeNotes(t, map[string]string{"n.md": "The words as first read.\n"})
		from := sources(t, root, nil)
		store := scan(t, from.Source, nil)
		from.Snapshot = store.Current
		lock(t, root, "n.md")
		go store.Run(t.Context())
		time.Sleep(time.Minute)
		holds(t, "the page", page(t, handlerOf(from), "/notes/n.md", inEnglish), "The words as first read.", "data-note-stale")
	})
}

func TestAFileTheReaderCannotOpenIsSaidOnEveryPageThatMeetsIt(t *testing.T) {
	root := writeNotes(t, map[string]string{"locked.md": "# Locked\n", "folder.md/inside.md": "# Inside\n", "fine.md": "# Fine\n"})
	lock(t, root, "locked.md")
	h := open(t, root, nil)
	got := serve(t, h, "/notes/locked.md", inEnglish)
	if got.Code != http.StatusNotFound {
		t.Errorf("GET the locked note = %d, want 404", got.Code)
	}
	holds(t, "the page of the locked note", got.Body.String(), wording.NotReadableKicker.In(inEnglish))
	if got := serve(t, h, "/raw/locked.md"); got.Code != http.StatusInternalServerError {
		t.Errorf("GET its raw address = %d, want 500: the file is there", got.Code)
	}
	holds(t, "the desk", page(t, h, "/", inEnglish), "locked.md: ")
	holds(t, "the health page", page(t, h, "/health", inEnglish), "locked.md", "permission denied")
	page(t, h, "/notes/fine.md")
	page(t, h, "/folders/folder.md")
}
