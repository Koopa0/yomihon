package mark

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// Store is what the reader keeps for one vault under the configuration
// directory of the person running it, beside the vault's ledger: the bookmark and
// the finished notes, in progress.json.
//
// It holds nothing in memory. The file on disk is the record, so a reader who
// deletes it has deleted it, rather than arguing with a copy this process is
// still holding. A reader who sets nothing leaves no directory behind: it is
// created by the first write.
type Store struct {
	// configDir is kept to name the directory of the vault's earlier path, which
	// Adopt reads.
	configDir confdir.ConfigDir
	dir       confdir.Dir
	// vaultRoot is written inside the file, because the directory holding it is
	// named after a digest.
	vaultRoot string
}

// Open names this vault's marks. It reads and creates nothing.
//
// configDir is the platform's configuration directory, resolved once by the
// command that composes this — reading the environment is the process's own
// business, and a package handed a directory cannot widen the surface the
// command promises. It is a confdir.ConfigDir and not a string, so the vault
// root cannot be passed in its place. vaultRoot is the resolved absolute root
// being served, which names which vault these marks belong to. The zero
// ConfigDir and an empty root are refused with ErrNotNamed.
func Open(configDir confdir.ConfigDir, vaultRoot string) (*Store, error) {
	dir, err := confdir.VaultDir(configDir, vaultRoot)
	if err != nil {
		return nil, err
	}
	return &Store{configDir: configDir, dir: dir, vaultRoot: vaultRoot}, nil
}

// Dir is the directory this keeps its files in. It is what the interface names
// when it tells a reader where their marks live.
func (s *Store) Dir() string {
	return s.dir.Path()
}

// exclusive runs change as the only writer of this vault's progress.json,
// in this process and in any other on the same directory: a change reads a file
// and replaces it whole, so one that read before another replaced would write
// the other's away. confdir lets this process's changes through one at a time
// in the order they asked. The store's methods take no context, so the wait for
// the lock is bounded by confdir.LockWait alone.
func (s *Store) exclusive(change func() error) error {
	return confdir.Exclusive(context.Background(), s.dir, progressLock, confdir.LockWait, change)
}

// loadProgress reads progress.json. When it is not there the reader has kept
// nothing.
func (s *Store) loadProgress() (progress, error) {
	data, err := confdir.Read(s.dir, progressFile, maxProgressFileBytes)
	switch {
	case err == nil:
		return decodeProgress(data)
	case errors.Is(err, os.ErrNotExist):
		return progress{}, nil
	default:
		return progress{}, fmt.Errorf("%w: %s: %w", ErrUnreadable, progressFile, err)
	}
}

// saveProgress replaces progress.json with p, or refuses it unchanged. The
// caller holds the lock and read p from loadProgress under it.
func (s *Store) saveProgress(p progress) error {
	data, err := encode(&progressDocument{Version: documentVersion, Vault: s.vaultRoot, Bookmark: p.bookmark, Finished: p.finished})
	if err != nil {
		return err
	}
	return confdir.Replace(s.dir, progressFile, data)
}
