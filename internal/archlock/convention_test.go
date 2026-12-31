package archlock

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

const (
	module = "github.com/koopa0/yomihon"
	// repoRoot is where this package's tests walk from.
	repoRoot = "../.."
)

// repositoryFiles lists the files of the module's own source that keep
// accepts, by their paths from the repository root. docs/ holds prose alone.
func repositoryFiles(t *testing.T, keep func(name string) bool) []string {
	t.Helper()
	var paths []string
	err := fs.WalkDir(os.DirFS(repoRoot), ".", func(path string, d fs.DirEntry, err error) error {
		name := d.Name()
		switch {
		case err != nil:
			return err
		case d.IsDir() && path != "." && (strings.HasPrefix(name, ".") || path == "docs" || slices.Contains([]string{"node_modules", "bin", "testdata"}, name)):
			return fs.SkipDir
		case !d.IsDir() && keep(name):
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the repository: %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("no file was read, so a check over them would pass for nothing")
	}
	return paths
}

// refuseLines fails for each line of the shipped files with one of extensions
// that wrong accepts. What a tool wrote is not read.
func refuseLines(t *testing.T, rule string, wrong func(line string) bool, extensions ...string) {
	t.Helper()
	for _, path := range repositoryFiles(t, func(name string) bool {
		return slices.Contains(extensions, filepath.Ext(name)) &&
			!strings.HasSuffix(name, "_test.go") && !strings.HasSuffix(name, "_templ.go") && !strings.HasSuffix(name, "_string.go")
	}) {
		data, err := os.ReadFile(filepath.Join(repoRoot, path)) // #nosec G304 -- a path this walk produced under the repository root
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if wrong(line) {
				t.Errorf("%s:%d %s\n\t%s", path, i+1, rule, strings.TrimSpace(line))
			}
		}
	}
}

// A script is one file for every reader, so words written into it reach half of
// them in the other language. A comment is held to it too, since nothing here
// can tell one from a string.
func TestNoScriptCarriesASentenceOfItsOwn(t *testing.T) {
	t.Parallel()
	refuseLines(t, "a reader's words belong in internal/wording, rendered onto the element this script reads them from", func(line string) bool {
		return strings.ContainsFunc(line, func(r rune) bool {
			return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
				r >= 0x3000 && r <= 0x30ff || r >= 0xff00 && r <= 0xffef // their punctuation, and the full-width forms
		})
	}, ".js")
}

// A phrase resolved before anybody asked was written for the reader the author
// had in mind.
func TestNoSentenceChoosesALanguageBeforeItsReaderArrives(t *testing.T) {
	t.Parallel()
	refuseLines(t, "a sentence must carry both languages until the surface that knows the reader resolves it", func(line string) bool {
		return strings.Contains(line, ".In(wording.ZhHant)") || strings.Contains(line, ".In(wording.En)")
	}, ".go", ".templ")
}
