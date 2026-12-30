package assets

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// What was fetched or generated is not edited by hand, and each directory of it
// lists the checksums that say so.
func TestCommittedFilesMatchTheirChecksumLists(t *testing.T) {
	t.Parallel()
	beside := map[string]bool{"SHA256SUMS": true, "README.md": true, "LICENSE.txt": true}
	for _, dir := range []string{"icons", "art", "fonts", "js/mermaid"} {
		listed, err := Files.ReadFile(dir + "/SHA256SUMS")
		if err != nil {
			t.Fatal(err)
		}
		var held strings.Builder
		err = fs.WalkDir(Files, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || beside[path.Base(name)] {
				return err
			}
			data, err := Files.ReadFile(name)
			fmt.Fprintf(&held, "%x  %s\n", sha256.Sum256(data), strings.TrimPrefix(name, dir+"/"))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(string(listed), held.String()); diff != "" {
			t.Errorf("%s (-listed +committed):\n%s", dir, diff)
		}
	}
}

// The binary is what is handed on, so the notices the licences ask for have to
// be inside it.
func TestVendoredFilesCarryTheirLicences(t *testing.T) {
	t.Parallel()
	for file, notice := range map[string]string{
		"fonts/LICENSE.txt":  "SIL OPEN FONT LICENSE",
		"js/mermaid/LICENSE": "The MIT License",
		"css/reset.css":      "Copyright (c) Tailwind Labs, Inc.",
	} {
		text, err := Files.ReadFile(file)
		if err != nil || !strings.Contains(string(text), notice) {
			t.Errorf("%s does not carry %q (%v)", file, notice, err)
		}
	}
}
