package schema

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
)

// undeclaredPrivacyDiagnostic is said only about a contract that exists and
// left the section out. Egress stays closed either way: permission is positive
// authority and silence is not permission.
const undeclaredPrivacyDiagnostic = "the rules file declares no privacy policy; agent-facing output disabled until it does"

const stalePrivacyDiagnostic = "vault privacy policy source changed after startup; agent-facing output disabled until restart"

// PrivacyPolicy is the vault contract's fail-closed egress capability. Its zero
// value is unavailable, and callers ask the positive EgressAllowed question so
// a missing or invalid policy cannot be mistaken for permission. It is the one
// capability where an unclaimed declaration and a rejected one behave alike;
// only the reporting differs.
//
// What it binds is what leaves for somewhere else: the output of the check,
// coverage, exists and marks commands, and the text a page hands the clipboard
// with its source, which is written to be pasted. Reading is not that. The pages
// serve every note the folder holds, so a note withheld here is still served to
// the reader at the keyboard, without the control that copies it. Binding the
// reading too would be a different decision, not a repair to this one.
type PrivacyPolicy struct {
	state *privacyPolicyState
}

type privacyPolicyState struct {
	neverEgressDirs []string
	source          *policySource
	claim           Claim
	// undeclared marks the one rejection whose repair can be named without
	// quoting the contract: the section is missing, so there is nothing of the
	// vault's own to quote.
	undeclared bool
	// withoutRules marks the policy of a folder that carries no rules file.
	withoutRules bool
	stale        atomic.Bool
}

// Claim reports how far the privacy declaration got.
func (p PrivacyPolicy) Claim() Claim {
	if p.state == nil {
		return Claim{}
	}
	if p.state.stale.Load() {
		return changedClaim(stalePrivacyDiagnostic)
	}
	return p.state.claim
}

// Available reports whether the contract declared a valid privacy policy.
func (p PrivacyPolicy) Available() bool {
	return p.Claim().held()
}

// Undeclared reports whether the contract exists and left the [privacy]
// section out. It is the one refusal a command may explain in full, since the
// repair — declaring the section — quotes nothing the vault wrote.
func (p PrivacyPolicy) Undeclared() bool {
	return p.state != nil && p.state.undeclared
}

// Diagnostic explains why the privacy policy could not be honoured. It is empty
// when the policy was read cleanly and empty when nothing declared one.
func (p PrivacyPolicy) Diagnostic() string {
	return p.Claim().Diagnostic()
}

// EgressAllowed reports whether rel is a valid vault-relative path outside
// every never-egress directory. The unavailable and malformed-path cases are
// deliberately false: permission is positive authority, never the absence of
// a deny match.
func (p PrivacyPolicy) EgressAllowed(rel string) bool {
	if !p.Available() {
		return false
	}
	withheld, valid := inDeclaredDir(rel, p.state.neverEgressDirs)
	return valid && !withheld
}

// WithheldDirs is the declared never_egress_dirs, normalized as EgressAllowed
// compares them, or nil while the declaration is not held. The slice is the
// caller's own.
func (p PrivacyPolicy) WithheldDirs() []string {
	if !p.Available() {
		return nil
	}
	return slices.Clone(p.state.neverEgressDirs)
}

// SameDirName reports whether two composed path components name the same
// directory. It is the one comparison every vault directory scope makes, so no
// scope drifts from another on how a directory name is spelled.
//
// Case folds because a case-insensitive filesystem opens the same file under
// any case spelling; strings.EqualFold folds per rune, so ß matches ẞ but never
// "ss". Composition is not folded here: the loader composes every directory a
// contract declares, and each scope composes the path it is asked about.
func SameDirName(a, b string) bool {
	return strings.EqualFold(a, b)
}

// pathHasFoldedPrefix reports whether rel is dir itself or a path below it,
// comparing whole components with [SameDirName]. The fold is unconditional,
// including on case-sensitive filesystems. Exclusion policies therefore exclude
// all case aliases, and domain-root validation rejects declarations that would
// become ambiguous on a case-insensitive filesystem.
func pathHasFoldedPrefix(rel, dir string) bool {
	relComponents := strings.Split(rel, "/")
	dirComponents := strings.Split(dir, "/")
	return len(relComponents) >= len(dirComponents) && sameDirs(relComponents[:len(dirComponents)], dirComponents)
}

// sameDirs reports whether two equally long runs of path components name the
// same directories, one [SameDirName] at a time.
func sameDirs(a, b []string) bool {
	return slices.EqualFunc(a, b, SameDirName)
}

// privacyWithoutRules is the policy of a folder known to carry no rules file:
// nothing is withheld, so every path may be said. It is not the zero value,
// which stays unavailable for every other way a policy can be missing: a rules
// file that could not be read may withhold ground this process never learned.
func privacyWithoutRules() PrivacyPolicy {
	return PrivacyPolicy{state: &privacyPolicyState{claim: heldClaim(), withoutRules: true}}
}

// WithoutRules reports whether p is the policy of a folder that carries no
// rules file, so a command can say that nothing is withheld because nothing was
// declared.
func (p PrivacyPolicy) WithoutRules() bool {
	return p.state != nil && p.state.withoutRules
}

// ValidateSource returns p only while the contract source it was derived from
// is unchanged. Copies of one Contract share a one-way stale latch, so once any
// consumer observes drift all agent-facing output stays unavailable. A source
// that cannot be read at all withholds this caller's answer and nothing more:
// it is no evidence the declaration was withdrawn, and the next caller reads
// the file again. The policy of a folder with no rules file has no source, and
// whether one has appeared is asked with LoadForAgents.
func (p PrivacyPolicy) ValidateSource() PrivacyPolicy {
	if p.state == nil || !p.state.claim.held() || p.state.stale.Load() || p.state.withoutRules {
		return p
	}
	same, err := p.state.source.reread()
	if err != nil {
		return PrivacyPolicy{state: &privacyPolicyState{claim: outOfReachClaim(err)}}
	}
	if !same {
		p.state.stale.Store(true)
	}
	return p
}

func invalidPrivacyPolicy(format string, args ...any) PrivacyPolicy {
	return PrivacyPolicy{state: &privacyPolicyState{claim: Rejected(fmt.Sprintf("invalid privacy policy: "+format, args...))}}
}
