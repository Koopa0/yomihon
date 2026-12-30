package render_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// A paragraph written over several source lines reads as one line. Between
// words that take spaces the break is one; in Chinese and Japanese it is
// nothing, and the searchable text has to say the same as the page.
func TestALineBreakInTheSourceIsASpaceOnlyBetweenWordsThatTakeOne(t *testing.T) {
	t.Parallel()
	r := newRenderer(t, []graph.NoteInput{{RelPath: "筆記.md"}, {RelPath: "Go.md"}}, nil, nil)
	tests := []struct{ name, body, html, plain string }{
		{"chinese", "讓第一級\n也帶著", "讓第一級也帶著", "讓第一級也帶著"},
		{"japanese", "本を\nカタログで\nさがす。", "本をカタログでさがす。", "本をカタログでさがす。"},
		{"full-width punctuation and a bracket", "他說，\n「好」", "他說，「好」", "他說，「好」"},
		{"full-width punctuation before a latin word", "他用，\nGo", "他用，Go", "他用，Go"},
		{"a dash and an ellipsis", "他說——\n好……\n再說", "他說——好……再說", "他說——好……再說"},
		{"after bold", "**粗體**\n後文", "<strong>粗體</strong>後文", "粗體後文"},
		{"before bold", "前文\n**粗體**", "前文<strong>粗體</strong>", "前文粗體"},
		{"inside a highlight", "==劃了\n一線==", "<mark>劃了一線</mark>", "==劃了一線=="},
		{"a link to a note", "請看\n[[筆記]]\n的說明", `請看<a href="/notes/%E7%AD%86%E8%A8%98.md" class="wikilink">筆記</a>的說明`, "請看筆記的說明"},
		{"a link to a note with a latin name", "請看\n[[Go]]\n的說明", "請看\n" + `<a href="/notes/Go.md" class="wikilink">Go</a>` + "\n的說明", "請看\nGo\n的說明"},
		{"english", "It ends here.\nNext, one,\ntwo", "It ends here.\nNext, one,\ntwo", "It ends here.\nNext, one,\ntwo"},
		{"korean", "책을\n읽다", "책을\n읽다", "책을\n읽다"},
		{"latin before chinese", "用 Go\n寫的", "用 Go\n寫的", "用 Go\n寫的"},
		{"a break the author asked for", "第一行  \n第二行", "第一行<br>\n第二行", "第一行\n第二行"},
		{"code", "`甲`\n`乙`", "<code>甲</code>\n<code>乙</code>", "甲\n乙"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff("<p>"+tt.html+"</p>\n", r.HTML("Note.md", "", tt.body, wording.ZhHant).HTML); diff != "" {
				t.Errorf("HTML(%q) (-want +got):\n%s", tt.body, diff)
			}
			if diff := cmp.Diff(tt.plain, render.PlainText(tt.body)); diff != "" {
				t.Errorf("PlainText(%q) (-want +got):\n%s", tt.body, diff)
			}
		})
	}
}
