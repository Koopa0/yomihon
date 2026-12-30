package pages

import (
	"errors"
	"testing"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/wording"
)

// TestFaultOf holds each cause to one statement: a cause with words of its own
// is said in the reader's language, quoting only the error behind it, and one
// with none is quoted. A claim that holds states nothing.
func TestFaultOf(t *testing.T) {
	t.Parallel()
	refused := schema.Unreadable(errors.New("line 24: unknown key")).Claim()
	refusedSays := wording.JoinGuide(wording.ContractUnreadable, wording.RestartOnceMended, wording.En)
	tests := []struct {
		name   string
		claims []schema.Claim
		want   Fault
	}{
		{"nothing asserted", []schema.Claim{{}}, Fault{}},
		{"a refused rules file", []schema.Claim{refused}, Fault{Said: refusedSays, Quoted: "line 24: unknown key"}},
		{"one cause closing three claims", []schema.Claim{refused, refused, refused}, Fault{Said: refusedSays, Quoted: "line 24: unknown key"}},
		{"a rejected declaration", []schema.Claim{schema.Rejected("invalid templates")}, Fault{Quoted: "invalid templates"}},
		{"two rejected declarations", []schema.Claim{schema.Rejected("a"), schema.Rejected("b"), schema.Rejected("a")}, Fault{Quoted: "a; b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := FaultOf(wording.En, tt.claims...); got != tt.want {
				t.Errorf("FaultOf() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
