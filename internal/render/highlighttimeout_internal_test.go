package render

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
)

// TestReshapeHighlighterFailureDropsTheInput holds the reason that reaches a
// page or a log: chroma's timeout text names the code that timed out, and that
// must not travel with the diagnostic.
func TestReshapeHighlighterFailureDropsTheInput(t *testing.T) {
	t.Parallel()
	const secret = "secret-fence-input-must-not-leak"
	err := fmt.Errorf("YomihonTimeoutLock: state root: matching %q: match timeout after 250ms on input `%s`", "(a+)+b", secret)
	got := reshapeHighlighterFailure(err)
	if got != highlightTimeoutReason {
		t.Errorf("reshapeHighlighterFailure() = %q, want %q", got, highlightTimeoutReason)
	}
	if strings.Contains(got, secret) || strings.Contains(got, "on input") {
		t.Errorf("reshaped reason leaked highlighter input: %q", got)
	}
}

// TestALexerThatPanicsLeavesNoHalfWrittenBlock holds the plain fence to what
// it replaces: no HTML from the attempt, and a reason without the code in it.
func TestALexerThatPanicsLeavesNoHalfWrittenBlock(t *testing.T) {
	t.Parallel()
	const secret = "secret-fence-input-must-not-leak"
	out, reason := highlightCode(func(yield func(chroma.Token) bool) {
		yield(chroma.Token{Type: chroma.Text, Value: "written before"})
		panic("unknown state " + secret)
	})
	if out != nil {
		t.Errorf("highlightCode() left %q", out)
	}
	if reason != highlightFailedReason {
		t.Errorf("highlightCode() reason = %q, want %q", reason, highlightFailedReason)
	}
}
