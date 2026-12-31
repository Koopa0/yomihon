//go:build unix

package atomicfile

import (
	"errors"
	"os"
)

// Sync puts the entries of dir on stable storage: a file just made or renamed
// in it is there after a power cut.
func Sync(dir *os.Root) error {
	folder, err := dir.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

// passes says whether a rename that failed is worth trying again. On Unix a
// file someone has open does not stop a rename over it.
func passes(error) bool { return false }
