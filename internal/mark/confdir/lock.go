package confdir

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// ErrLocked means the lock is held by another process and did not come free in
// LockWait.
var ErrLocked = errors.New("the lock is held by another process")

const (
	// LockWait is how long a change waits for another process to finish its own.
	LockWait = 5 * time.Second
	// lockPause is how long a waiter sleeps between two looks at the lock, about
	// what another process's change takes to reach stable storage.
	lockPause = 5 * time.Millisecond
)

// locks holds a mutex for each lock file this process has asked for.
var locks sync.Map

// Exclusive runs change holding the lock called name in dir, so that a file read
// inside change and replaced there is replaced from what it holds now. The
// command line and the running server are two processes over one directory, and
// without this the later of two changes would write over the earlier.
//
// The changes of one process wait for each other on a mutex, and only the one
// whose turn it is asks the system, which holds its lock on an open handle and
// lets it go when the process ends, however it ends. The lock file is made by the
// first change and never removed: a waiter that had opened a removed one would
// lock a file no longer at that name.
func Exclusive(dir Dir, name string, change func() error) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := dir.named(); err != nil {
		return err
	}
	held, _ := locks.LoadOrStore(dir.Join(name), new(sync.Mutex))
	turn := held.(*sync.Mutex) //nolint:forcetypeassert,errcheck // the map holds nothing else
	turn.Lock()
	defer turn.Unlock()
	return whileLocked(dir, name, change)
}

func whileLocked(dir Dir, name string, change func() error) (err error) {
	if err = makeDurably(dir.path); err != nil {
		return fmt.Errorf("make the directory: %w", err)
	}
	file, err := openLock(dir, name)
	if err != nil {
		return fmt.Errorf("open the lock %s: %w", name, err)
	}
	// Closing the handle lets the lock go.
	defer func() { err = errors.Join(err, file.Close()) }()
	if err = waitLock(file); err != nil {
		return fmt.Errorf("take the lock %s: %w", name, err)
	}
	return change()
}

func waitLock(file *os.File) error {
	for deadline := time.Now().Add(LockWait); ; time.Sleep(lockPause) {
		taken, err := tryLock(file)
		switch {
		case err != nil || taken:
			return err
		case time.Now().After(deadline):
			return ErrLocked
		}
	}
}
