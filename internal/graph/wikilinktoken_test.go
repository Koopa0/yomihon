package graph

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestWikilinkTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want []WikilinkToken
	}{
		{"an embed and a link", "a ![[b|c]] [[d#e]]", []WikilinkToken{{Start: 2, End: 10, Embed: true, Inner: "b|c"}, {Start: 11, End: 18, Inner: "d#e"}}},
		{"an array of numbers", "x = [[1,2],[1,100]]", nil},
		{"a link after stray brackets", "[[a [[b]]", []WikilinkToken{{Start: 4, End: 9, Inner: "b"}}},
		{"brackets in a name end the pair", "[[Target#^[note]|shown]]", nil},
		{"a name does not span lines", "[[a\nb]]", nil},
		{"an empty pair", "[[]]", nil},
	}
	for _, tt := range tests {
		if diff := cmp.Diff(tt.want, WikilinkTokens(tt.text), cmpopts.EquateEmpty()); diff != "" {
			t.Errorf("%s: WikilinkTokens(%q) mismatch (-want +got):\n%s", tt.name, tt.text, diff)
		}
		for _, token := range WikilinkTokens(tt.text) {
			if !strings.HasPrefix(tt.text[token.Open():], "[["+token.Inner) {
				t.Errorf("%s: Open() = %d, which is not where its [[ stands", tt.name, token.Open())
			}
		}
	}
}
