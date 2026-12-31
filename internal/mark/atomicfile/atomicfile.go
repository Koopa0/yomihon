// Package atomicfile replaces one file in a folder whole. It is told the folder
// as an open os.Root, so what it may write is what its caller opened: package
// confdir hands it a directory under the configuration directory, package
// machinefile the marks folder of a vault, and internal/archlock lets no other
// package name it.
package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// Replace installs data as the file called name in dir, by way of a temporary
// file beside it, so that a machine that stops part way leaves the old file or
// the new one and never part of either. Nil means the file is on stable storage.
//
// The temporary file has one name for each file, so one a crash left is taken
// away by the next write. Callers that may write one file at the same time hold
// a lock; without it one of the two fails.
func Replace(dir *os.Root, name string, data []byte, mode fs.FileMode) error {
	temporary := "." + name + ".tmp"
	if err := dir.Remove(temporary); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("write %s: %w", name, err)
	}
	file, err := dir.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err == nil {
		err = rename(dir, temporary, name)
	}
	if err != nil {
		_ = dir.Remove(temporary) //nolint:errcheck // the failure to write is what the caller acts on, and the next write removes it
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err = Sync(dir); err != nil {
		return fmt.Errorf("sync the folder of %s: %w", name, err)
	}
	return nil
}

// rename is tried again for up to a third of a second where the failure is one
// that passes, which only Windows has.
func rename(dir *os.Root, from, to string) error {
	const attempts = 8
	for attempt := 1; ; attempt++ {
		err := dir.Rename(from, to)
		if err == nil || attempt == attempts || !passes(err) {
			return err
		}
		time.Sleep(time.Duration(attempt) * 10 * time.Millisecond)
	}
}
