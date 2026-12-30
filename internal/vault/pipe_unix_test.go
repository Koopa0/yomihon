//go:build unix

package vault

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
)

// Opening a pipe that nobody writes to would never return.
func TestANamedPipeIsNamedAndNotOpened(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t)
	if err := syscall.Mkfifo(filepath.Join(root, "pipe.md"), 0o600); err != nil {
		t.Skipf("this filesystem holds no named pipe: %v", err)
	}
	scan := available(t, reader)
	if skipped := scan.Skipped(); len(scan.Files()) != 0 || len(skipped) != 1 || skipped[0] != (SkipDiagnostic{path: "pipe.md", kind: SkipNotRegular}) {
		t.Errorf("the scan lists %v and skipped %v, want the pipe skipped", paths(scan), skipped)
	}
	if _, err := reader.Lookup("pipe.md"); !errors.Is(err, ErrNotRegular) {
		t.Errorf("Lookup = %v, want ErrNotRegular", err)
	}
}
