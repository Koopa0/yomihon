package atomicfile

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Sync puts the entries of dir on stable storage: a file just made or renamed
// in it is there after a power cut. Windows flushes only a handle that may
// write, which os.Root does not open for a folder, so the folder is opened again
// by its path. Nothing is written through the handle.
func Sync(dir *os.Root) error {
	path, err := windows.UTF16PtrFromString(dir.Name())
	if err != nil {
		return err
	}
	folder, err := windows.CreateFile(path, windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	return errors.Join(windows.FlushFileBuffers(folder), windows.CloseHandle(folder))
}

// passes says whether a rename that failed is worth trying again. Windows
// refuses a rename over a file someone has open to read until they close it. A
// permission that is missing refuses it the same way, and is reported after the
// same few tries.
func passes(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
