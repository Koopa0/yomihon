//go:build unix

package confdir_test

import (
	"errors"
	"syscall"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/confdir"
)

// Opening a named pipe waits for the other end, which never comes.
func TestANamedPipeIsRefusedAndNotWaitedOn(t *testing.T) {
	t.Parallel()
	dir := homeIn(t, t.TempDir())
	if err := confdir.Replace(dir, "f", nil); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(dir.Join("pipe"), 0o600); err != nil {
		t.Skipf("no named pipes here: %v", err)
	}
	if _, err := confdir.Read(dir, "pipe", 10); !errors.Is(err, confdir.ErrNotRegular) {
		t.Errorf("Read = %v, want ErrNotRegular", err)
	}
	if err := confdir.Append(dir, "pipe", []byte("x")); !errors.Is(err, confdir.ErrNotRegular) {
		t.Errorf("Append = %v, want ErrNotRegular", err)
	}
}
