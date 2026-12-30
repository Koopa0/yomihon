package snapshot

import (
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/schema"
)

// Shell is the navigation and contract state every full page draws around its
// own content, from this generation and the contract authority captured for the
// same request. folder is the name the vault goes by when its README wrote no
// title.
func (g *Generation) Shell(folder string, authority schema.Authority) nav.Shell {
	projected := nav.Shell{
		Nav:      g.Navigation(),
		Governed: authority.Governed(),
		Vault:    nav.Vault{Name: g.VaultTitle(folder), Notes: g.NoteCount()},
	}
	// Either authority refusing closes the instance-derived navigation and
	// counts: the two are sampled at different instants and both must answer.
	if claim := authority.Claim(); !claim.Trustworthy() {
		return projected.WithoutInstanceProjections(claim)
	}
	if policy := g.ArtifactPolicy(); !policy.Trustworthy() {
		return projected.WithoutInstanceProjections(policy.Claim())
	}
	return projected
}
