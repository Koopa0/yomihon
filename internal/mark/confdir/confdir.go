// Package confdir is the directory under the platform's configuration
// directory that holds the files yomihon keeps for one vault, and the only code
// that writes into it.
//
// It knows nothing of what the files hold. A reader of marks or of figure
// approvals asks it for the directory, reads a file through a cap and installs
// a new one by rename, or appends to one; the shape of the bytes is theirs.
// Keeping the writes here means the promise that yomihon writes only under the
// configuration directory rests on one package rather than on every one that has
// a file.
//
// What it works on is a Dir, which only Home and VaultDir make. A function that
// changes a file takes one and never a path, so every write lands in a directory
// one of the two named. They make it inside a ConfigDir and never from a string,
// and a ConfigDir is made by Platform, from what the platform names, or by At,
// which shipped code may not call. Whether the platform's answer and a folder
// are one inside the other is a question about the disk, which
// ConfigDir.Classify answers for each place that serves the folder or writes
// for it.
package confdir

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/koopa0/yomihon/internal/mark/atomicfile"
	"github.com/koopa0/yomihon/internal/vault"
)

// ErrNotNamed means a directory was asked for without both of the things that
// name it: where this platform keeps a program's own files, and which vault the
// files belong to. The zero ConfigDir is the first of them missing.
var ErrNotNamed = errors.New("the vault's files need a configuration directory and a vault root")

// ErrTooLarge means a file is longer than the limit it was read under. It is
// the answer for a file this program did not write, so it is read as damaged
// rather than taken in whole.
var ErrTooLarge = errors.New("the file is longer than its limit")

// ErrNotRegular means the name is something other than a file: a named pipe, a
// device, a directory. Opening a named pipe could wait for ever for a writer
// that never comes, so a name that a look finds is not a regular file is
// refused without being opened, and read as damaged. One put in place of the
// file between the look and the open is opened: only a program of the reader's
// own can do that, and nothing yomihon reads carries a named pipe there.
var ErrNotRegular = errors.New("the name is not a regular file")

// nameLength is how much of the vault digest names the directory. Half of the
// digest distinguishes any two folders a person has, and a directory name is
// read by people who have to find it to delete it.
const nameLength = 32

// Dir is a directory of yomihon's own under the configuration directory: the
// reader's home, or one vault's directory inside it. Home and VaultDir are the
// only ways to have one, and nothing outside this package can fill one in or
// change where it points, so the compiler keeps every change to a file inside a
// directory one of them named, and they name one only inside a ConfigDir. The
// zero Dir names nothing and is refused by everything here.
type Dir struct{ path string }

// Path is where the directory is, for a message that tells the reader which
// file to look at. It is a string and changes nothing.
func (d Dir) Path() string { return d.path }

// Join is the path of a file inside the directory, for the same use as Path.
func (d Dir) Join(name string) string { return filepath.Join(d.path, name) }

// named refuses the zero Dir, which would put a file beside whatever folder the
// process happened to start in.
func (d Dir) named() error {
	if d.path == "" {
		return fmt.Errorf("%w: no directory", ErrNotNamed)
	}
	return nil
}

// Home is the directory yomihon keeps everything of the reader's in: the
// per-vault directories VaultDir names, and the files that belong to the reader
// and not to one vault, such as the list of vaults they have opened.
//
// The zero ConfigDir is refused rather than defaulted, for the reason VaultDir
// gives.
func Home(configDir ConfigDir) (Dir, error) {
	if configDir.IsZero() {
		return Dir{}, fmt.Errorf("%w: no configuration directory", ErrNotNamed)
	}
	return Dir{path: filepath.Join(configDir.dir, "yomihon")}, nil
}

// VaultID is what names one vault: the directory Dir gives it, and the id the
// list of vaults gives it. They are the same name so that a vault added again
// after it was removed finds its marks where it left them, and so that a page
// can hold the id without holding the path.
//
// The name is derived from the vault root rather than spelled from it: a path
// is not a safe directory name, and two vaults must land in two directories.
// The root is normalized to NFC first, because a folder reached by two
// spellings of the same name is one vault and would otherwise be given two
// directories with two different sets of marks in them. The name says nothing
// about which vault it belongs to, which is what the vault field inside each
// file is for.
func VaultID(vaultRoot string) string {
	sum := sha256.Sum256([]byte(vault.NormalizeNFC(vaultRoot)))
	return hex.EncodeToString(sum[:])[:nameLength]
}

// VaultDir is where this vault's files sit inside configDir.
//
// The zero ConfigDir and an empty vault root are refused rather than
// defaulted. A path built from no configuration directory is a relative one,
// which would put the reader's files beside whatever folder the process
// happened to start in and look like it had worked.
func VaultDir(configDir ConfigDir, vaultRoot string) (Dir, error) {
	if vaultRoot == "" {
		return Dir{}, fmt.Errorf("%w: configuration directory %q, no vault root", ErrNotNamed, configDir.dir)
	}
	home, err := Home(configDir)
	if err != nil {
		return Dir{}, err
	}
	return Dir{path: filepath.Join(home.path, VaultID(vaultRoot))}, nil
}

// Read returns the file called name in dir, refusing one longer than limit
// bytes with ErrTooLarge and a name that is not a regular file with
// ErrNotRegular. A link to a regular file is read where it leads. A file that
// is not there answers an error that satisfies errors.Is(err, os.ErrNotExist).
func Read(dir Dir, name string, limit int64) ([]byte, error) {
	if err := dir.named(); err != nil {
		return nil, err
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	path := dir.Join(name)
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s", ErrNotRegular, name)
	}
	file, err := os.Open(path) // #nosec G304 -- a file of this vault's own directory under the configuration directory
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: %d bytes", ErrTooLarge, limit)
	}
	return data, nil
}

// Replace installs data as the file called name in dir, whole, making dir on
// the first write so that a reader who keeps nothing leaves nothing behind. Nil
// means the file is on stable storage; an error means the file holds what it
// held, unless it is one of syncing the directory after.
//
// Everything is owner-only: what a reader is partway through is theirs.
func Replace(dir Dir, name string, data []byte) error {
	if err := checkName(name); err != nil {
		return err
	}
	return within(dir, func(root *os.Root) error { return atomicfile.Replace(root, name, data, 0o600) })
}

// Append adds data to the end of the file called name in dir, making both on the
// first write. Nil means data is on stable storage. A machine that stops part
// way can leave the first part of data at the end of the file.
func Append(dir Dir, name string, data []byte) error {
	if err := checkName(name); err != nil {
		return err
	}
	return within(dir, func(root *os.Root) error {
		if info, err := root.Lstat(name); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("%w: %s", ErrNotRegular, name)
		}
		file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		if err == nil {
			err = file.Sync()
		}
		if err = errors.Join(err, file.Close()); err != nil {
			return fmt.Errorf("append to %s: %w", name, err)
		}
		return atomicfile.Sync(root)
	})
}

// within runs change on dir opened, making it first if it is not there.
func within(dir Dir, change func(root *os.Root) error) error {
	if err := dir.named(); err != nil {
		return err
	}
	if err := makeDurably(dir.path); err != nil {
		return fmt.Errorf("make the directory: %w", err)
	}
	root, err := os.OpenRoot(dir.path)
	if err != nil {
		return err
	}
	return errors.Join(change(root), root.Close())
}

// makeDurably makes path and each directory above it that is not there, and
// syncs the one above each it makes, so that a file synced in path is not lost
// with a directory whose own entry never reached stable storage.
func makeDurably(path string) error {
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(path)
	if err := makeDurably(parent); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	return errors.Join(atomicfile.Sync(root), root.Close())
}

// checkName refuses anything that is not one file name inside the directory it
// is given, so that no caller can reach outside it by the name it passes.
func checkName(name string) error {
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("%q is not a file name inside the directory", name)
	}
	return nil
}

// Remove deletes the file called name in dir. A file that is not there is
// already what was asked for.
func Remove(dir Dir, name string) error {
	if err := dir.named(); err != nil {
		return err
	}
	if err := checkName(name); err != nil {
		return err
	}
	if err := os.Remove(dir.Join(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Rename renames the file called from in dir to the name to, replacing one
// that is already there. It is how a file that cannot be read as what it should
// be is kept for the reader to open, without ever being read in whole or
// deleted. A file that is not there is already renamed.
func Rename(dir Dir, from, to string) error {
	if err := dir.named(); err != nil {
		return err
	}
	if err := checkName(from); err != nil {
		return err
	}
	if err := checkName(to); err != nil {
		return err
	}
	if err := os.Rename(dir.Join(from), dir.Join(to)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Stat is the file called name in dir as the system describes it, without
// reading it: what a poller asks first, so a file that has not changed costs
// one system call and not a parse. A file that is not there answers an error
// that satisfies errors.Is(err, os.ErrNotExist).
func Stat(dir Dir, name string) (fs.FileInfo, error) {
	if err := dir.named(); err != nil {
		return nil, err
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	return os.Stat(dir.Join(name))
}
