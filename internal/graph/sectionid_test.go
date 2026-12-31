package graph_test

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/koopa0/yomihon/internal/graph"
)

// Decomposed forms are written as escapes, since a source file cannot show
// which form it carries.
func TestSectionID(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, heading, id string }{
		{"words", "  CJK 標題  ", "cjk-標題"},
		{"a punctuation run is one separator", "What's -- under_score!", "what-s-under-score"},
		{"numbers that are not digits", "x² ½", "x²-½"},
		{"only punctuation", "!!!", "section"},
		{"empty", "", "section"},
		{"fullwidth letters", "ＦＵＬＬ", "ｆｕｌｌ"},
		{"decomposed Latin", "Man\u0303ana", "ma\u00f1ana"},
		{"decomposed kana", "\u304b\u3099\u3093", "\u304c\u3093"},
		{"a capital that composes only once folded", "Y\u030a", "\u1e99"},
		{"dotted I", "I\u0307", "i"},
		{"final sigma", "\u03c2", "\u03c2"},
		{"Hindi vowels", "!हिन्दी_दु?", "हिन्दी-दु"},
		{"Thai tone", "ปู่", "ปู่"},
		{"variation selector of a letter", "葛\U000e0100城", "葛\U000e0100城"},
		{"kana combining mark", "か\u309a行", "か\u309a行"},
		{"enclosing mark", "A\u20dd", "a"},
		{"emoji presentation", "\u26a0\ufe0f Warning", "warning"},
		{"keycap", "1\ufe0f\u20e3 Step one", "1-step-one"},
		{"text presentation", "a\ufe0e b", "a-b"},
		{"mark on a dropped symbol", "\u2192\u0301 x", "x"},
	} {
		if got := graph.SectionID(tt.heading); got != tt.id {
			t.Errorf("%s: SectionID(%q) = %q, want %q", tt.name, tt.heading, got, tt.id)
		}
	}
}

func TestFoldFragment(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ input, want string }{
		{"^Y\u030a-1", "^\u1e99-1"},
		{"I\u0307!", "i!"},
		{"\u2192\u030aY", "\u2192\u030ay"},
	} {
		if got := graph.FoldFragment(tt.input); got != tt.want {
			t.Errorf("FoldFragment(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func FuzzSectionID(f *testing.F) {
	for _, seed := range []string{"Y\u030a0000000000", "की", "葛\U000e0100城", "A\u20dd", "a_ b! Ⅲ", "1\ufe0f\u20e3 Step one", "", "\xff\u0301"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, heading string) {
		if len(heading) > 32<<10 {
			return
		}
		id := graph.SectionID(heading)
		if id == "" || !utf8.ValidString(id) || strings.HasPrefix(id, "-") || strings.HasSuffix(id, "-") || strings.Contains(id, "--") {
			t.Fatalf("SectionID(%q) = %q, want a valid nonempty id with single internal separators", heading, id)
		}
		previous := '-'
		for _, r := range id {
			if r != '-' && !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) {
				t.Errorf("SectionID(%q) = %q, contains disallowed character %U", heading, id, r)
			}
			if unicode.IsMark(r) && (previous == '-' || unicode.Is(unicode.Me, r) || r == '\ufe0e' || r == '\ufe0f') {
				t.Errorf("SectionID(%q) = %q, keeps mark %U that belongs to nothing kept", heading, id, r)
			}
			previous = r
		}
		if second := graph.SectionID(id); second != id {
			t.Errorf("SectionID(%q) = %q, want canonical id %q unchanged", id, second, id)
		}
	})
}
