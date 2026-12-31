package confdir

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// openLock opens the lock file in dir, making it if it is not there. Windows has
// no flag that refuses a link, so it is opened through a root of dir, which
// refuses one that leads out of it.
func openLock(dir Dir, name string) (*os.File, error) {
	root, err := os.OpenRoot(dir.path)
	if err != nil {
		return nil, err
	}
	file, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600)
	if closeErr := root.Close(); closeErr != nil && err == nil {
		return nil, errors.Join(closeErr, file.Close())
	}
	return file, err
}

// tryLock takes the exclusive lock on file if it is free, without waiting, and
// says whether it did.
func tryLock(file *os.File) (bool, error) {
	const all = ^uint32(0) // the whole of the file, however long
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, all, all, new(windows.Overlapped))
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
