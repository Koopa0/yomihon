package nav

import (
	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/schema"
)

// EntryKind distinguishes a linked entry from each warning-row reason. Both row
// families carry it: what resolving a target found is one question on either.
type EntryKind uint8

const (
	// EntryResolved is a unique wikilink target that can be navigated to.
	EntryResolved EntryKind = iota
	// EntryUnresolved has no matching vault target.
	EntryUnresolved
	// EntryAmbiguous has several candidates and deliberately names none of them.
	EntryAmbiguous
	// EntryNonInstance resolves uniquely to a readable artifact that is outside
	// the governed instance set.
	EntryNonInstance
)

// entryKindOf classifies one resolved target, for a map's rows and a course's
// alike. A kind outside the resolver's closed set is a programming error, so it
// stops: calling it unresolved would blame an author for a note they wrote.
func entryKindOf(res graph.Resolution, policy schema.ArtifactPolicy) EntryKind {
	switch res.Kind {
	case graph.KindUnique:
		if policy.IsNonInstance(res.RelPath) {
			return EntryNonInstance
		}
		return EntryResolved
	case graph.KindAmbiguous:
		return EntryAmbiguous
	case graph.KindUnresolved:
		return EntryUnresolved
	default:
		panic("nav: unknown graph.Kind: " + res.Kind.String())
	}
}
