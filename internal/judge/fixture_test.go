package judge

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/schema"
)

// everyFolder is the line of the shared contract that names the folders judged.
const everyFolder = `checked = ["Concepts", "Sources", "Maps", "Writing", "Synthesis", "Inbox"]`

// contractText is the schema package's own contract withholding dirs, with each
// pair of edits replacing one text by another.
func contractText(tb testing.TB, withheld []string, edits ...string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("..", "schema", "testdata", "vault", filepath.FromSlash(schema.ContractRelPath)))
	if err != nil {
		tb.Fatalf("read contract: %v", err)
	}
	quoted := make([]string, len(withheld))
	for i, dir := range withheld {
		quoted[i] = strconv.Quote(dir)
	}
	return edited(tb, string(data), edits...) + "\n[privacy]\nnever_egress_dirs = [" + strings.Join(quoted, ", ") + "]\n"
}

func edited(tb testing.TB, text string, edits ...string) string {
	tb.Helper()
	for pair := range slices.Chunk(edits, 2) {
		if !strings.Contains(text, pair[0]) {
			tb.Fatalf("the text to edit does not hold %q", pair[0])
		}
		text = strings.Replace(text, pair[0], pair[1], 1)
	}
	return text
}

// folder is a vault to judge. With no contract of its own it gets the shared
// one, judging every folder and withholding those named.
type folder struct {
	files    map[string]string
	contract string
	withheld []string
	sealed   []string // files and folders this process may not read
}

func (f folder) write(tb testing.TB) string {
	tb.Helper()
	root := tb.TempDir()
	if f.contract == "" {
		f.contract = contractText(tb, f.withheld, everyFolder, "checked = []")
	}
	write(tb, root, schema.ContractRelPath, f.contract)
	for rel, content := range f.files {
		write(tb, root, rel, content)
	}
	for _, rel := range f.sealed {
		seal(tb, filepath.Join(root, filepath.FromSlash(rel)))
	}
	return root
}

func write(tb testing.TB, root, rel, content string) {
	tb.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		tb.Fatalf("mkdir for %q: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		tb.Fatalf("write %q: %v", rel, err)
	}
}

// seal takes every permission from path for the rest of the test. It fails where
// the request does nothing, as it does for root: the test would assert against a
// vault it never broke.
func seal(tb testing.TB, path string) {
	tb.Helper()
	if err := os.Chmod(path, 0); err != nil {
		tb.Fatalf("Chmod(%q, 0): %v", path, err)
	}
	tb.Cleanup(func() {
		if err := os.Chmod(path, 0o700); err != nil && !os.IsNotExist(err) { // #nosec G302 -- TempDir cleanup has to enter a directory
			tb.Errorf("restore %q: %v", path, err)
		}
	})
	if file, err := os.Open(path); err == nil { // #nosec G304 -- the path is this test's own temporary file
		tb.Fatalf("this process can still open %q after taking every permission from it (closed: %v)", path, file.Close())
	}
}

// written reads a command's sealed payload.
func written(tb testing.TB, payload egress.Payload, exit int, err error) (out string, code int) {
	tb.Helper()
	if err != nil {
		tb.Fatalf("the command refused: %v", err)
	}
	var buf bytes.Buffer
	if _, err := payload.WriteTo(&buf); err != nil {
		tb.Fatalf("write the payload: %v", err)
	}
	return buf.String(), exit
}

func check(tb testing.TB, o *CheckOptions) (out string, exit int) {
	tb.Helper()
	payload, exit, err := RunCheck(tb.Context(), o)
	return written(tb, payload, exit, err)
}

func exists(tb testing.TB, o *ExistsOptions) (out string, exit int) {
	tb.Helper()
	payload, exit, err := RunExists(tb.Context(), o)
	return written(tb, payload, exit, err)
}

func coverage(tb testing.TB, o *CoverageOptions) string {
	tb.Helper()
	payload, exit, err := RunCoverage(tb.Context(), o)
	out, exit := written(tb, payload, exit, err)
	if exit != 0 {
		tb.Errorf("coverage exit = %d, want 0", exit)
	}
	return out
}

// findings are what check says about root, read back from its JSON.
func findings(tb testing.TB, root string) []Finding {
	tb.Helper()
	out, _ := check(tb, &CheckOptions{Root: root, All: true})
	return decode(tb, out)
}

func decode(tb testing.TB, out string) []Finding {
	tb.Helper()
	var all []Finding
	for line := range strings.Lines(out) {
		var wire struct {
			Finding

			Severity string `json:"severity"`
		}
		if err := json.Unmarshal([]byte(line), &wire); err != nil {
			tb.Fatalf("check printed %q: %v", line, err)
		}
		severity, ok := severityFromKeyword(wire.Severity)
		if !ok {
			tb.Fatalf("check printed the severity %q", wire.Severity)
		}
		wire.Finding.Severity = severity
		all = append(all, wire.Finding)
	}
	return all
}

// said is each finding of the rules that start with a prefix, or of them all, as
// its rule, field and target, marked when it only informs.
func said(all []Finding, prefixes ...string) []string {
	var out []string
	for i := range all {
		f := &all[i]
		if len(prefixes) > 0 && !slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(string(f.RuleID), p) }) {
			continue
		}
		text := string(f.RuleID)
		if f.Field != nil {
			text += " " + *f.Field
		}
		if f.Target != nil {
			text += " " + *f.Target
		}
		if f.Severity == SeverityInfo {
			text += " (info)"
		}
		out = append(out, text)
	}
	return out
}
