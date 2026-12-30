package lexical

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestFold(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		left, right string
		meet        bool
	}{
		{"\u039f\u0394\u039f\u03a3", "\u03bf\u03b4\u03bf\u03c2", true}, // both sigmas
		{"\u017ftop", "Stop", true},                                    // long s
		{"\u1e9e", "\u00df", true},                                     // capital sharp s
		{"\u0345", "\u03b9", true},                                     // the iota orbit begins with a mark
		{"\uff27\uff4f\uff13\uff08", "go3(", true},                     // fullwidth ASCII
		{"\u304b\u3099", "\u304c", true},                               // decomposed kana
		{"\u03b1\u03b9", "\u1fb3", false},                              // which must not compose with the vowel before it
		{"\u0130", "i", false},
		{"\u0131", "i", false},
		{"\u00df", "ss", false},
		{"\uff76", "\u30ab", false}, // halfwidth katakana
		{"\uff8a\uff9e", "\u30d0", false},
	} {
		if left, right := Fold(tt.left), Fold(tt.right); (left == right) != tt.meet {
			t.Errorf("Fold(%+q) = %+q, Fold(%+q) = %+q; want the same: %t", tt.left, left, tt.right, right, tt.meet)
		}
	}
}

// Matching runs on a folded copy whose length differs from the note's own, so
// every row whose fold grows, shrinks or drops a break has to come back whole.
func TestMarkHits(t *testing.T) {
	t.Parallel()
	hit := func(s string) HitRun { return HitRun{Text: s, Hit: true} }
	text := func(s string) HitRun { return HitRun{Text: s} }
	for _, tt := range []struct {
		text, query string
		want        []HitRun
	}{
		{"B-tree vs GIN, gin", "gin", []HitRun{text("B-tree vs "), hit("GIN"), text(", "), hit("gin")}},
		{"索引 index 說明", `"索引 index" index`, []HitRun{hit("索引 index"), text(" 說明")}},
		{"a semantic\tretrieval log", "「semantic　retrieval」", []HitRun{text("a "), hit("semantic\tretrieval"), text(" log")}},
		{"semantic log retrieval", `"semantic retrieval"`, nil},
		{"", "a", nil},
		{"Ⱥ zap", "zap", []HitRun{text("Ⱥ "), hit("zap")}},
		{"\x80 zap", "zap", []HitRun{text("\x80 "), hit("zap")}},
		{"ſſ zap", "zap", []HitRun{text("ſſ "), hit("zap")}},
		{"ſ 筆記", "s", []HitRun{hit("ſ"), text(" 筆記")}},
		{"本品不建議用於\n兒童使用。", "不建議用於兒童", []HitRun{text("本品"), hit("不建議用於\n兒童"), text("使用。")}},
	} {
		if diff := cmp.Diff(tt.want, MarkHits(tt.text, Parse(tt.query).Tokens())); diff != "" {
			t.Errorf("MarkHits(%q, %q) mismatch (-want +got):\n%s", tt.text, tt.query, diff)
		}
	}
}

func TestMarkTagHits(t *testing.T) {
	t.Parallel()
	want := []HitRun{{Text: "Haiku", Hit: true}, {Text: " anthology"}}
	if diff := cmp.Diff(want, MarkTagHits("Haiku anthology", Parse("＃ＨＡＩＫＵ").Tokens())); diff != "" {
		t.Errorf("MarkTagHits() mismatch (-want +got):\n%s", diff)
	}
	if got := MarkTagHits("haiku", []string{"#"}); got != nil {
		t.Errorf("a lone hash marks %+v, want nothing", got)
	}
}
