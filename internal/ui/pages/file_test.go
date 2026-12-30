package pages

import (
	"net/http/httptest"
	"testing"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

func TestAFileIsShownAsWhatItIs(t *testing.T) {
	t.Parallel()
	const raw = "/raw/a/b%20c"
	for kind, tt := range map[FileKind]struct{ has, gone []string }{
		FileSource:   {[]string{"<pre>source</pre>"}, []string{"<p>body</p>", raw}},
		FileDocument: {[]string{"<p>body</p>", `href="` + raw + `"`, "data-ruby-toggle"}, []string{"<pre>source</pre>"}},
		FileImage:    {[]string{`<img src="` + raw + `" alt="b c"`}, []string{"<p>body</p>"}},
		FilePDF:      {[]string{`<iframe class="y-fileframe" src="` + raw + `" title="b c"`}, []string{"<p>body</p>"}},
		FileInfo:     {[]string{`href="` + raw + `"`, "1.5 MiB (1,572,864 bytes)", "text/csv", wording.NoReaderForFile.In(wording.En)}, []string{"<p>body</p>", "/health"}},
	} {
		view := FileView{Kind: kind, Title: "b c", RelPath: "a/b c", Size: 3 << 19, ContentType: "text/csv", SourceHTML: "<pre>source</pre>", BodyHTML: "<p>body</p>"}
		if kind == FileDocument {
			view.BodyHTML += "<ruby>a<rt>b</rt></ruby>"
		}
		page := draw(t, File(view, layouts.Chrome{Lang: wording.En, Vault: "V"}))
		inOrder(t, page, `<a href="/">V</a>`, `<a href="/folders/a">a</a>`, `<h1 class="y-title">b c</h1>`)
		contains(t, page, tt.has...)
		lacks(t, page, tt.gone...)
	}
	for n, want := range map[int64]string{1: "1 byte", 1023: "1,023 bytes", 1024: "1.0 KiB (1,024 bytes)", 5 << 30: "5.0 GiB (5,368,709,120 bytes)"} {
		if got := humanSize(n, wording.En); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
	if got := readingLimit(4 << 20); got != "4 MiB" {
		t.Errorf("readingLimit = %q", got)
	}
}

func TestThePracticeCardCarriesItsPatternWithoutTheScript(t *testing.T) {
	t.Parallel()
	page := draw(t, SlotMachine(&drill.Sidecar{Patterns: []drill.Pattern{
		{ID: "p1", Template: "{N}を{V}", GlossZH: "g", Slots: map[string]drill.Position{
			"N": {LabelZH: "名", Color: "blue", Fills: []drill.Fill{{JP: "本", Reading: "ほん", ZH: "書"}, {JP: "水", Reading: "みず", ZH: "水"}}},
			"V": {LabelZH: "動", Color: "red", Fills: []drill.Fill{{JP: "読む", Reading: "よむ", ZH: "讀"}}},
		}},
		{ID: "p2", Template: "{N}", Slots: map[string]drill.Position{"N": {Fills: []drill.Fill{{JP: "本"}}}}},
	}}, "nonce", wording.En))
	inOrder(t, page, `aria-labelledby="slot-pattern-1"`, `<script nonce="nonce" type="application/json" class="y-slotdata">{`, `id="slot-pattern-1" lang="ja"`,
		`data-slot-key="N"`, `<option value="1"><span lang="ja">水</span>`, `data-slot-key="V"`, `class="y-slotoutput" lang="ja"`, "<ruby><span>本</span><rt>ほん</rt></ruby>", "を", "<rt>よむ</rt>",
		`data-slot-action="speak"`, `data-slot-action="shuffle"`, `role="status" aria-live="polite"`, `aria-labelledby="slot-pattern-2"`)
}

func TestListeningReadsTheMarkedParagraphsOfEachLesson(t *testing.T) {
	t.Parallel()
	view := ListenView{Title: "P", PathHref: "/courses/P.md", Lessons: []ListenLesson{{Title: "One", Href: "/notes/1.md", Paragraphs: []string{`<p><ruby>a<rt>b</rt></ruby><button data-tts="a"></button></p>`}}, {Title: "Two", Href: "/notes/2.md"}}}
	page := draw(t, Listen(view, layouts.Chrome{Lang: wording.En, Ruby: "on"}))
	inOrder(t, page, "data-readaloud-stop=", `href="/courses/P.md"`, `data-ruby-toggle aria-pressed="true"`, "data-readaloud-bar", `href="/notes/1.md"`, `data-tts="a"`, `href="/notes/2.md"`)
	view.Lessons = nil
	page = draw(t, Listen(view, layouts.Chrome{Lang: wording.En}))
	contains(t, page, "y-listen__none")
	lacks(t, page, "data-readaloud-bar", "data-ruby-toggle")
}

// The settings work without a script: a form that says where to go back to,
// and one that puts everything back.
func TestTheSettingsAreAPlainForm(t *testing.T) {
	t.Parallel()
	option := []PreferenceOption{{Value: "a", Label: "A", Checked: true, Stores: true}, {Value: "", Label: "B", Unset: true}}
	page := draw(t, Preferences(PreferencesView{ReturnTo: "/notes/a.md", Reading: "/notes/a.md", Fields: []PreferenceField{
		{Name: "one", Legend: "One", Options: option}, {Name: "two", Legend: "Two", Group: "G", Note: "Why.", Options: option}, {Name: "three", Legend: "Three", Group: "G", Options: option},
	}}, layouts.Chrome{Lang: wording.En}))
	inOrder(t, page, `<form method="post" action="/preferences"`, "<legend>One</legend>", `<input type="radio" name="one" value="a" checked data-pref-stores>`, `value="" data-pref-unset>`,
		`aria-labelledby="pref-group-two"`, `<h2 id="pref-group-two">G</h2>`, `id="pref-note-two">Why.`, `name="two" value="a" checked data-pref-stores aria-describedby="pref-note-two">`, "<legend>Three</legend>", `</section>`,
		`name="next" value="/notes/a.md"`, `href="/notes/a.md"`, `name="next" value="/notes/a.md"`, `name="reset" value="1"`)
	lacks(t, page, "pref-group-three", "pref-group-one")
}

func TestPagesThatStandInForAnother(t *testing.T) {
	t.Parallel()
	chrome := layouts.Chrome{Lang: wording.En}
	contains(t, draw(t, Scanning(ScanningView{VaultPath: "/v", Folder: "Notes", Done: 3, Total: 9}, chrome)), `max="9" value="3"`, "<code data-scanning-folder>Notes</code>", "/v")
	contains(t, draw(t, Scanning(ScanningView{}, chrome)), `max="1" value="0"`, `<p class="y-scanning__count" hidden>`)
	contains(t, draw(t, VaultUnreadable(VaultUnreadableView{VaultPath: "/v", Reason: "permission denied"}, chrome)), "/v", "permission denied")

	response := httptest.NewRecorder()
	if err := WriteCoursesClosed(t.Context(), response, Fault{Quoted: "line 24"}, chrome); err != nil {
		t.Fatal(err)
	}
	if response.Code != 503 || response.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("withheld courses answer %d %q", response.Code, response.Header().Get("Content-Type"))
	}
	contains(t, response.Body.String(), "line 24")

	thought := ThoughtView{SourceTitle: "S", SourceHref: "/notes/s.md", Markdown: "# T\n<x>", EditorHref: "obsidian://new?a=b"}
	contains(t, draw(t, Thought(thought, chrome)), `href="/notes/s.md"`, "<code data-thought-markdown># T\n&lt;x&gt;</code>", `href="obsidian://new?a=b"`, "data-thought-copy>")
	thought.EditorHref = ""
	lacks(t, draw(t, Thought(thought, chrome)), "obsidian:")

	contains(t, draw(t, PreviewFragment(PreviewView{RelPath: "a.md", Title: "A", Section: "S", Language: "ja", BodyHTML: "<p>x</p>", Notice: "cut"})), `lang="ja"`, `href="/notes/a.md"`, ">S</span>", "<p>x</p>", "cut")
}
