//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package confdir

import (
	"errors"
	"os"
	"syscall"
)

// openLock opens the lock file in dir, making it if it is not there, and refuses
// a link left at the name, which would have the file made wherever it points. It
// is not opened through an os.Root: on macOS, two creates of one file at once
// through openat have been seen to answer that it does not exist.
func openLock(dir Dir, name string) (*os.File, error) {
	return os.OpenFile(dir.Join(name), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600) // #nosec G304 -- a lock file of the configuration directory
}

// tryLock takes the exclusive lock on file if it is free, without waiting, and
// says whether it did. It is flock and not fcntl, whose locks belong to the
// process and not to the handle.
func tryLock(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) // #nosec G115 -- a descriptor the system handed out fits an int
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	return err == nil, err
}
