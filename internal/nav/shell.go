package nav

import "github.com/koopa0/yomihon/internal/schema"

// Shell is the snapshot-derived state shared by the topbar and sidebar, handed
// to a handler as one value so navigation and the governed flag cannot come
// from different snapshot reads. Governed says whether anything claimed
// authority over this vault.
type Shell struct {
	Nav      *Model
	Governed bool
	// VaultName is what the vault goes by, empty where its path yields no name.
	VaultName string
	// Marks is how many marks the reader has, which is what the marks page
	// lists. The generation does not hold them; whoever builds the shell asks.
	Marks int
}

// WithoutInstanceProjections returns a shell whose navigation and topbar carry
// no instance-derived state. Direct file and folder navigation remain in the
// model; the supplied claim records why instance projections closed and, when
// it carries one, the sentence to show.
func (s Shell) WithoutInstanceProjections(claim schema.Claim) Shell {
	s.Nav = s.Nav.WithoutInstanceProjections(Close(claim))
	return s
}
