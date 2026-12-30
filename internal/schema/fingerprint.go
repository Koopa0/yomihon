package schema

import (
	"context"
	"crypto/sha256"

	"github.com/koopa0/yomihon/internal/vault"
)

// policySource binds a startup-derived capability to the exact contract file it
// came from, so no later consumer reconstructs provenance from a vault root.
type policySource struct {
	reader *vault.Reader
	entry  vault.Entry
	digest [sha256.Size]byte
}

// reread reports whether the contract file still carries the bytes the policy
// was derived from. A file that cannot be read at all answers neither way and
// says so through the error: an absent name is what a save-by-rename leaves for
// a few microseconds, and counting that instant as drift would close a
// capability for the life of the process over bytes nobody touched.
func (s *policySource) reread() (bool, error) {
	// A checkout or a save-by-rename moves the file's time and object without
	// changing a byte, so whatever regular file now carries the name is read.
	current, err := s.reader.Refresh(s.entry)
	if err != nil {
		return false, err
	}
	data, err := s.reader.ReadPrefix(context.Background(), current, maxContractBytes+1)
	if err != nil {
		return false, err
	}
	return sha256.Sum256(data) == s.digest, nil
}
