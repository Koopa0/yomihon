// Package machinefile is the one code that may write inside a vault, and the one
// file it may write there: this computer's own file of marks, at
// reader-notes/.yomihon/marks/<machine id>.jsonl.
//
// It knows nothing of what the file holds, and it takes no lock: a caller that
// reads the file before it replaces it holds one around both.
package machinefile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"runtime"
	"strings"

	"github.com/koopa0/yomihon/internal/mark/atomicfile"
	"github.com/koopa0/yomihon/internal/vault"
)

// marksFolder is the folder of the machine files, and onTheWay each folder down
// to it. The scan leaves the first of them out, so it never reads what is
// written here.
const marksFolder = vault.ReaderFolder + "/.yomihon/marks"

var onTheWay = []string{vault.ReaderFolder, vault.ReaderFolder + "/.yomihon", marksFolder}

// extension is what every machine file's name ends in.
const extension = ".jsonl"

// MaxFileBytes is the most a machine file may hold, written or read. Another
// computer's file is not one this program is known to have written.
const MaxFileBytes = 16 << 20

var (
	// ErrNotAFolder means a name on the way to the machine files is a link, or
	// something else that is not a folder. A link is refused wherever it points:
	// one to a folder of notes would have the marks written among them.
	ErrNotAFolder = errors.New("is a link or not a folder")
	// ErrMoved means the vault's folder is no longer at the path it was opened
	// from, so the path would open another.
	ErrMoved = errors.New("the vault's folder is no longer where it was opened")
	// ErrReadOnly means the folder the file goes in has no write permission.
	ErrReadOnly = errors.New("the reader folder is read only")
	// ErrTooLarge means a file is longer than MaxFileBytes.
	ErrTooLarge = errors.New("the machine file is longer than its limit")
)

// machineID is what a machine id is: eight lowercase hexadecimal digits, chosen
// at random once for each computer and vault.
var machineID = regexp.MustCompile(`^[0-9a-f]{8}$`)

// ValidID says id is one a machine file can be named by.
func ValidID(id string) bool { return machineID.MatchString(id) }

// Folder is the marks folder of one vault. Of makes one, from the vault the
// server opened; the zero Folder is refused by everything here.
type Folder struct{ vault *vault.Reader }

// Of is the marks folder of the vault r reads. It looks at nothing: each method
// opens the vault again, at the path r was opened from, and refuses one that is
// not the folder r holds.
func Of(r *vault.Reader) Folder { return Folder{vault: r} }

// open opens the vault, and looks at each folder on the way to the marks. deepest
// is the last one that is there, and found says that it is the marks folder.
func (f Folder) open() (root *os.Root, deepest fs.FileInfo, found bool, err error) {
	root, err = os.OpenRoot(f.vault.Name())
	if err != nil {
		return nil, nil, false, fmt.Errorf("open the vault: %w", err)
	}
	deepest, found, err = f.look(root)
	if err != nil {
		return nil, nil, false, errors.Join(err, root.Close())
	}
	return root, deepest, found, nil
}

func (f Folder) look(root *os.Root) (deepest fs.FileInfo, found bool, err error) {
	same, err := f.vault.SameRoot(root)
	if err == nil && !same {
		err = ErrMoved
	}
	if err == nil {
		deepest, err = root.Stat(".")
	}
	if err != nil {
		return nil, false, err
	}
	for _, name := range onTheWay {
		info, err := root.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return deepest, false, nil
		case err != nil:
			return nil, false, err
		case !info.IsDir():
			return nil, false, fmt.Errorf("%s %w", name, ErrNotAFolder)
		}
		deepest = info
	}
	return deepest, true, nil
}

// Writable is nil where the machine file could be written, and why not
// otherwise. It asks the folder's mode and writes nothing, so a mount or an
// access list that refuses a write is met when the write is made. On Windows a
// folder's read-only attribute stops nothing.
func (f Folder) Writable() error {
	root, deepest, _, err := f.open()
	if err != nil {
		return err
	}
	if err := root.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" && deepest.Mode().Perm()&0o200 == 0 {
		return ErrReadOnly
	}
	return nil
}

// Replace installs data as the machine file of id, making the folders on the
// way on the first write. id is this computer's own, which nothing here can tell
// from another's.
func (f Folder) Replace(id string, data []byte) (err error) {
	switch {
	case !ValidID(id):
		return fmt.Errorf("%q is not a machine id", id)
	case len(data) > MaxFileBytes:
		return ErrTooLarge
	}
	root, _, found, err := f.open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if !found {
		if err = root.MkdirAll(marksFolder, 0o755); err != nil {
			return fmt.Errorf("make the marks folder: %w", err)
		}
	}
	marks, err := root.OpenRoot(marksFolder)
	if err != nil {
		return err
	}
	return errors.Join(atomicfile.Replace(marks, id+extension, data, 0o644), marks.Close())
}

// File is one machine file as Read found it.
type File struct {
	// ID is the machine id its name says.
	ID   string
	Data []byte
	// Err is why the file could not be read. The others are read all the same.
	Err error
}

// Read reads every machine file, in the order of their names. It makes nothing:
// a vault with no marks folder answers none.
func (f Folder) Read() (files []File, err error) {
	root, _, found, err := f.open()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if !found {
		return nil, nil
	}
	entries, err := fs.ReadDir(root.FS(), marksFolder)
	if err != nil {
		return nil, fmt.Errorf("list the marks folder: %w", err)
	}
	for _, entry := range entries {
		id, isMachineFile := strings.CutSuffix(entry.Name(), extension)
		if !isMachineFile || !ValidID(id) {
			continue
		}
		file := File{ID: id}
		// A named pipe would keep whoever opens it waiting.
		if entry.Type().IsRegular() {
			file.Data, file.Err = readWhole(root, marksFolder+"/"+entry.Name())
		} else {
			file.Err = errors.New("is not a regular file")
		}
		files = append(files, file)
	}
	return files, nil
}

func readWhole(root *os.Root, name string) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}
