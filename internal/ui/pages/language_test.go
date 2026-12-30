package pages

import (
	"bytes"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

// TestReadingPageInterfaceBlocksDeclareTheInterfaceLanguage holds the language
// boundary inside the article of a note that declared one of its own. The
// article speaks the author's language, and each block the page adds inside it
// out of yomihon's own words — the schema findings, the file row, the sentence
// about a file that could not be re-read, the foot of the article and the
// status bar — declares the interface language again; the colophon declares it
// once for all of its own words. Without that a Japanese
// note has its Chinese or English chrome announced to assistive technology as
// Japanese.
//
// The neighbour titles at the foot are the other authors' words, so they carry
// what those notes declared and nothing where they declared nothing: the reset
// above them must not hand them a language nobody chose.
//
// The run walks both languages the chrome speaks, which is what separates a
// block that follows the reader from one that merely agrees with the default.
// Each expectation is a whole opening tag, the only way to say which element is
// being asked about.
func TestReadingPageInterfaceBlocksDeclareTheInterfaceLanguage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		lang wording.Lang
		tag  string
	}{
		{name: "Traditional Chinese chrome", lang: wording.ZhHant, tag: "zh-Hant"},
		{name: "English chrome", lang: wording.En, tag: "en"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			view := NoteView{
				Title:        "L01 わたしは学生です",
				RelPath:      "Writing/lessons/japanese/L01.md",
				Language:     "ja",
				Type:         "lesson",
				Draft:        true,
				ObsidianHref: "obsidian://open?path=/vault/Writing/lessons/japanese/L01.md",
				Stale:        true,
				VerifiedOn:   "2026-07-10",
				VerifiedAt:   "2026-07-10",
				SchemaNotices: []SchemaNotice{{Says: []wording.SchemaPart{
					{Text: "mystery_key", Code: true},
					{Text: " is not a field the rules file knows."},
				}}},
				Prev:        nav.NoteRef{Name: "L00 はじめに", RelPath: "Writing/lessons/japanese/L00.md", Language: "ja"},
				Next:        nav.NoteRef{Name: "L02", RelPath: "Writing/lessons/japanese/L02.md"},
				StepsLabel:  "Japanese course",
				StepsCourse: true,
			}
			var buf bytes.Buffer
			if err := Note(view, layouts.Chrome{Lang: tt.lang}).Render(t.Context(), &buf); err != nil {
				t.Fatalf("render: %v", err)
			}
			html := buf.String()
			for _, want := range []string{
				`<article class="y-article" lang="ja">`,
				`<div class="y-headnotes" lang="` + tt.tag + `"><p class="y-headnote" data-note-stale>`,
				// The colophon is yomihon's own words and declares the interface
				// language once for everything in it; the path's dd is the
				// note's own path and carries none — the literal string between
				// them is the proof, since a lang attribute sneaking onto the <a>
				// would break this exact match.
				`<footer class="y-colophon" lang="` + tt.tag + `">`,
				`<dt class="y-offscreen">` + wording.RawFile.In(tt.lang) + `</dt><dd><a class="y-colophon__path" href="/raw/Writing/lessons/japanese/L01.md">`,
				`<a class="y-colophon__door" lang="` + tt.tag + `" href="obsidian://open?path=/vault/Writing/lessons/japanese/L01.md">`,
				`<nav class="y-steps y-steps--course" aria-label="Japanese course">`,
				`<p class="y-notewhere" lang="` + tt.tag + `">`,
				`data-note-draft>`,
				`<span class="y-steps__name" lang="ja"><span class="y-steps__dir" aria-hidden="true">←</span> L00 はじめに</span>`,
				`<span class="y-steps__name">L02 <span class="y-steps__dir" aria-hidden="true">→</span></span>`,
			} {
				if !strings.Contains(html, want) {
					t.Errorf("the reading page is missing %q; html = %q", want, html)
				}
			}
			// The facts stand inside the colophon, which restores the
			// interface's language inside an article written in the note's own,
			// so nothing in them may still be announced in the note's language.
			at := strings.Index(html, `class="y-colophon__facts"`)
			if at < 0 {
				t.Fatalf("the reading page carries no facts; html = %q", html)
			}
			facts, _, closed := strings.Cut(html[at:], "</dl>")
			if !closed {
				t.Fatalf("the facts never close; html = %q", html)
			}
			if strings.Contains(facts, `lang="ja"`) {
				t.Errorf("the facts announce yomihon's own words in the note's language; facts = %q", facts)
			}
			if end := strings.Index(html, `class="y-colophon"`); end < 0 || !strings.Contains(html[end:at], `lang="`+tt.tag+`"`) {
				t.Errorf("the colophon does not restore the interface language %q before the facts", tt.tag)
			}
		})
	}
}

// TestBrowserCopyUsesTraditionalChinese keeps machine tokens independent from
// the human-facing labels, guidance, diagnostics, and accessible explanations
// rendered around them.
func TestBrowserCopyUsesTraditionalChinese(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		render    func(*bytes.Buffer) error
		want      []string
		forbidden []string
	}{
		{
			name: "file information",
			render: func(buf *bytes.Buffer) error {
				return fileInfo(FileView{Title: "blob", Size: 2, ContentType: "application/octet-stream"}, wording.ZhHant).Render(t.Context(), buf)
			},
			want:      []string{"沒有這種檔案的閱讀器", "2 位元組", "開啟原始檔"},
			forbidden: []string{"no reader here", "2 bytes", "Open raw bytes"},
		},
		{
			name: "search",
			render: func(buf *bytes.Buffer) error {
				return SearchResults(SearchView{Query: "needle", Unavailable: wording.MetadataSearchUnavailable.In(wording.ZhHant), Fault: Fault{Quoted: "technical diagnostic"}}, wording.ZhHant).Render(t.Context(), buf)
			},
			want:      []string{"依欄位篩選目前無法使用", `lang="en"`},
			forbidden: []string{"Metadata search unavailable", "Search is temporarily unavailable"},
		},
		{
			name: "study path warning",
			render: func(buf *bytes.Buffer) error {
				return entryRow(PathEntryView{Name: "Missing", Kind: nav.EntryAmbiguous}, wording.ZhHant).Render(t.Context(), buf)
			},
			want:      []string{`data-resolution="ambiguous"`, `title="目標有歧義"`, ">有歧義</span>"},
			forbidden: []string{`title="Target is ambiguous"`, ">ambiguous</span>"},
		},
		{
			name: "render diagnostics",
			render: func(buf *bytes.Buffer) error {
				view := NoteView{
					Diagnostic: "frontmatter is not valid YAML: detail",
					RenderDiagnostics: []render.Diagnostic{{
						Kind:    render.DiagWikilinkBroken,
						Target:  "Missing",
						Message: "wikilink does not resolve",
					}},
				}
				return diagnostics(view, wording.ZhHant).Render(t.Context(), buf)
			},
			want:      []string{"frontmatter 不是有效的 YAML", "這個 wikilink 或嵌入的目標尚未建立", `lang="en"`},
			forbidden: []string{"Diagnostics", "Contract unavailable", "not a governable artifact"},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			if err := tt.render(&buf); err != nil {
				t.Fatalf("render: %v", err)
			}
			html := buf.String()
			for _, want := range tt.want {
				if !strings.Contains(html, want) {
					t.Errorf("rendered browser copy is missing %q; html = %q", want, html)
				}
			}
			for _, forbidden := range tt.forbidden {
				if strings.Contains(html, forbidden) {
					t.Errorf("rendered browser copy retains legacy English %q; html = %q", forbidden, html)
				}
			}
		})
	}
}

func TestSlotMachineRestoresChromeLanguage(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := SlotMachine(&drill.Sidecar{}, "response-nonce", wording.ZhHant).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render slot machine: %v", err)
	}
	if html := buf.String(); !strings.Contains(html, `<section class="y-slotmachine" lang="zh-Hant" aria-label="句型練習">`) {
		t.Errorf("slot-machine chrome does not declare Traditional Chinese: %q", html)
	}
}

func TestSlotMachineDataCarriesTheResponseNonce(t *testing.T) {
	t.Parallel()
	view := &drill.Sidecar{Patterns: []drill.Pattern{{
		ID:       "plain",
		Template: "plain sentence",
		GlossZH:  "普通句子",
	}}}
	var buf bytes.Buffer
	if err := SlotMachine(view, "response-nonce", wording.ZhHant).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render slot machine: %v", err)
	}
	if html := buf.String(); !strings.Contains(html, `<script nonce="response-nonce" type="application/json" class="y-slotdata">`) {
		t.Errorf("slot data has no response nonce: %q", html)
	}
}
