package judge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/vault"
)

// One name as a Linux keyboard writes it, and the same name as a macOS-to-Linux
// copy or a git checkout leaves it.
const (
	collidingComposed   = "\u304c.md"
	collidingDecomposed = "\u304b\u3099.md"

	// 表 in Shift-JIS, whose second byte is a backslash.
	notUTF8 = "\x95\x5c.md"
)

// A name the reader cannot use is one finding, and every command answers for
// the rest of the folder. The finding names it only where the contract lets
// the path be said, whichever kind of name it is.
func TestANameThatCannotBeReadIsAFindingAndStopsNoCommand(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeTestContract(t, root, []string{"Diary"})
	write(t, root, "Notes/ok.md", "---\ntitle: Readable\n---\n")
	for _, dir := range []string{"Notes", "Diary"} {
		write(t, root, dir+"/"+collidingComposed, "---\ntitle: Composed\n---\n")
		write(t, root, dir+"/"+collidingDecomposed, "---\ntitle: Decomposed\n---\n")
		if err := os.WriteFile(filepath.Join(root, dir, notUTF8), []byte("x"), 0o600); err != nil {
			t.Skipf("this filesystem takes no name that is not UTF-8: %v", err)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, "Diary")); err != nil || len(entries) != 3 {
		t.Skipf("this filesystem folds the two spellings into one: %d entries, %v", len(entries), err)
	}

	payload, err := runPrepared(t.Context(), t, "check", root, "", actionHooks{}, nil)
	if err != nil {
		t.Fatalf("check error = %v", err)
	}
	if strings.Contains(string(payload), "Diary") {
		t.Errorf("check names the withheld folder: %s", payload)
	}
	type finding struct {
		RuleID   RuleID `json:"rule_id"`
		Path     string `json:"path"`
		Evidence string `json:"evidence"`
	}
	var skipped []finding
	for line := range strings.Lines(string(payload)) {
		var f finding
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("check printed %q: %v", line, err)
		}
		if f.RuleID == RuleScanSkipped {
			skipped = append(skipped, f)
		}
	}
	if len(skipped) != 2 || skipped[0].Path != "Notes/%95%5C.md" || skipped[1].Path != "Notes/"+collidingComposed {
		t.Fatalf("scan.skipped findings = %+v, want the two under Notes and none under the withheld folder", skipped)
	}
	for _, raw := range []string{collidingComposed, collidingDecomposed} {
		if !strings.Contains(skipped[1].Evidence, vault.Spelled("Notes/"+raw)) {
			t.Errorf("evidence %q does not spell %q", skipped[1].Evidence, raw)
		}
	}

	for _, command := range []string{"coverage", "exists"} {
		if _, err := runPrepared(t.Context(), t, command, root, "Readable", actionHooks{}, nil); err != nil {
			t.Errorf("%s error = %v", command, err)
		}
	}
}
