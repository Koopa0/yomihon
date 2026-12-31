//go:build unix

package machinefile_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Opening a named pipe waits for the other end, which never comes: it costs that
// file and not the others.
func TestANamedPipeIsNotWaitedOn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	folder := folderIn(t, root)
	if err := folder.Replace(id, []byte("read")); err != nil {
		t.Fatal(err)
	}
	marks := filepath.Join(root, "reader-notes", ".yomihon", "marks")
	if err := syscall.Mkfifo(filepath.Join(marks, "00000000.jsonl"), 0o600); err != nil {
		t.Skipf("no named pipes here: %v", err)
	}
	if err := os.WriteFile(filepath.Join(marks, "notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := folder.Read()
	if err != nil || len(files) != 2 || files[0].Err == nil || string(files[1].Data) != "read" {
		t.Errorf("Read = %+v, %v; want the pipe refused and the file read", files, err)
	}
}
