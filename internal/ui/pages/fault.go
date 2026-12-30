package pages

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

// Fault is why a page withheld something. Said is the reader's own sentence,
// with the step that mends it where there is one; Quoted is the account the
// rules file or its reader gave, as written. The zero Fault states nothing.
type Fault struct {
	Said   string
	Quoted string
}

// Stated reports whether there is anything to say.
func (f Fault) Stated() bool { return f != Fault{} }

// FaultOf words the claims a page's content depends on. Every surface that
// states why something is missing asks here, so a reader who meets one cause on
// the desk and again on a course page is told one thing. One cause commonly
// closes several claims, and is stated once.
//
// Which claims a page passes is settled by one rule: those that could empty or
// degrade something it draws, and no others.
func FaultOf(lang wording.Lang, claims ...schema.Claim) Fault {
	var said, quoted []string
	for _, claim := range claims {
		if claim.Trustworthy() {
			continue
		}
		s, q := "", claim.Diagnostic()
		switch claim.Reason() {
		case schema.ReasonContractUnreadable:
			s, q = wording.JoinGuide(wording.ContractUnreadable, wording.RestartOnceMended, lang), causeText(claim)
		case schema.ReasonContractOutOfReach:
			if errors.Is(claim.Cause(), fs.ErrNotExist) {
				s, q = wording.ContractGone.In(lang), ""
			} else {
				s, q = wording.ContractOutOfReach.In(lang), causeText(claim)
			}
		case schema.ReasonContractChanged:
			s, q = wording.JoinGuide(wording.ContractChanged, wording.RestartYomihon, lang), ""
		case schema.ReasonUnstated:
		}
		said = appendDistinct(said, s)
		quoted = appendDistinct(quoted, q)
	}
	return Fault{Said: strings.Join(said, " "), Quoted: strings.Join(quoted, "; ")}
}

func causeText(claim schema.Claim) string {
	if cause := claim.Cause(); cause != nil {
		return cause.Error()
	}
	return ""
}

func appendDistinct(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// WriteCoursesClosed answers a request for a course while the rules that name
// the courses cannot be used: the content type, the 503 status, and the page,
// in that order. It is not a not-found page, because the address is not what is
// wrong, and a 404 would send the reader looking for a typo.
func WriteCoursesClosed(
	ctx context.Context,
	w http.ResponseWriter,
	fault Fault,
	//nolint:gocritic // hugeParam: the component this hands it to takes it by
	// value, and a pointer here would let a caller keep changing what the
	// renderer is already writing out.
	chrome layouts.Chrome,
) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	return CoursesClosed(fault, chrome).Render(ctx, w)
}
