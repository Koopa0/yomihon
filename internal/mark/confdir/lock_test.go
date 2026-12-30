package confdir

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

// holderVar names the directory in which this test binary, run again, takes
// x.lock and holds it until it is killed.
const holderVar = "YOMIHON_TEST_LOCK_HOLDER"

func TestMain(m *testing.M) {
	if dir := os.Getenv(holderVar); dir != "" {
		err := Exclusive(context.Background(), Dir{dir}, "x.lock", 0, func() error {
			fmt.Println("held") //nolint:forbidigo // what the parent process reads
			_, readErr := io.Copy(io.Discard, os.Stdin)
			return readErr
		})
		fmt.Fprintln(os.Stderr, "the holder was not killed:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func homeIn(t *testing.T) Dir {
	t.Helper()
	home, err := Home(At(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(home.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestAnotherProcessIsKeptOutUntilTheHolderDies(t *testing.T) {
	t.Parallel()
	dir := homeIn(t)
	holder := exec.CommandContext(t.Context(), os.Args[0]) // #nosec G204 G702 -- this test binary, run again as the holder
	holder.Env = append(os.Environ(), holderVar+"="+dir.Path())
	holder.Stderr = os.Stderr
	out, outErr := holder.StdoutPipe()
	in, inErr := holder.StdinPipe()
	if err := errors.Join(outErr, inErr, holder.Start()); err != nil {
		t.Fatal(err)
	}
	defer in.Close() //nolint:errcheck // open until the test is over, so that the holder waits
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatalf("the holder said %q, %v", line, err)
	}
	if _, err := Acquire(t.Context(), dir, "x.lock", 0); !errors.Is(err, ErrLocked) {
		t.Fatalf("Acquire of a lock another process holds = %v, want ErrLocked", err)
	}
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := Exclusive(t.Context(), dir, "x.lock", LockWait, func() error { return nil }); err != nil {
		t.Errorf("once the holder was killed Exclusive = %v, want the lock", err)
	}
	_ = holder.Wait() //nolint:errcheck // it was killed
}

// TestAClaimWaitsForAHeldLockAndNoLongerThanItWasGiven waits behind a claim of
// this process and behind another's, which only the file says.
func TestAClaimWaitsForAHeldLockAndNoLongerThanItWasGiven(t *testing.T) {
	t.Parallel()
	for name, hold := range map[string]func(ctx context.Context, dir Dir) (release func() error, err error){
		"held in this process": func(ctx context.Context, dir Dir) (func() error, error) {
			lock, err := Acquire(ctx, dir, "x.lock", 0)
			if err != nil {
				return nil, err
			}
			return lock.Release, nil
		},
		"held in another": func(_ context.Context, dir Dir) (func() error, error) {
			file, err := openLock(dir, "x.lock")
			if err != nil {
				return nil, err
			}
			if taken, lockErr := tryLock(file); lockErr != nil || !taken {
				return nil, errors.Join(lockErr, errors.New("not taken"), file.Close())
			}
			return func() error { return errors.Join(unlock(file), file.Close()) }, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				dir := homeIn(t)
				release, err := hold(t.Context(), dir)
				if err != nil {
					t.Fatal(err)
				}
				began := time.Now()
				if _, err = Acquire(t.Context(), dir, "x.lock", 3*time.Second); !errors.Is(err, ErrLocked) || time.Since(began) != 3*time.Second {
					t.Errorf("Acquire of a lock held throughout = %v after %v, want ErrLocked after 3s", err, time.Since(began))
				}
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				began = time.Now()
				if _, err = Acquire(ctx, dir, "x.lock", time.Minute); !errors.Is(err, ctx.Err()) || errors.Is(err, ErrLocked) || time.Since(began) != time.Second {
					t.Errorf("Acquire whose context ended = %v after %v, want the context's error after 1s", err, time.Since(began))
				}
				released := make(chan error, 1)
				time.AfterFunc(10*time.Second, func() { released <- release() })
				began = time.Now()
				lock, err := Acquire(t.Context(), dir, "x.lock", time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				if waited := time.Since(began); waited < 10*time.Second || waited > 10*time.Second+lastPause {
					t.Errorf("a lock let go after 10s was taken after %v", waited)
				}
				if err = errors.Join(<-released, lock.Release()); err != nil {
					t.Fatal(err)
				}
				// A free lock is taken whatever the context says.
				if lock, err = Acquire(ctx, dir, "x.lock", 0); err != nil {
					t.Fatalf("Acquire of a free lock = %v", err)
				}
				if err = lock.Release(); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestALockDoesNotFollowALinkAndGivesItsTurnBack(t *testing.T) {
	t.Parallel()
	dir := homeIn(t)
	outside := filepath.Join(t.TempDir(), "made.lock")
	if err := os.Symlink(outside, dir.Join("x.lock")); err != nil {
		t.Skipf("this platform or user cannot make a link: %v", err)
	}
	if _, err := Acquire(t.Context(), dir, "x.lock", 0); err == nil || errors.Is(err, ErrLocked) {
		t.Fatalf("Acquire through a link = %v, want it refused", err)
	}
	if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Acquire made %s through a link: %v", outside, err)
	}
	if err := os.Remove(dir.Join("x.lock")); err != nil {
		t.Fatal(err)
	}
	lock, err := Acquire(t.Context(), dir, "x.lock", 0)
	if err != nil {
		t.Fatalf("Acquire after a claim that could not open the lock = %v", err)
	}
	if err = lock.Release(); err != nil {
		t.Fatal(err)
	}
}
