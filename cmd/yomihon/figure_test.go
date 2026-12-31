package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/approval"
	"github.com/koopa0/yomihon/internal/mark/confdir"
)

const approvalFigure = "<!doctype html><p>x</p><script>fetch('https://outside.test/a')</script>\n"

// approvalDigits is what a person types to approve that figure.
func approvalDigits() string {
	sum := sha256.Sum256([]byte(approvalFigure))
	return hex.EncodeToString(sum[:])[:confirmDigits]
}

func approvalVault(t *testing.T) (root, configDir string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "vault")
	writeFiles(t, root, map[string]string{
		"Figures/moving.html":  approvalFigure,
		"Figures/still.html":   "<p>no script</p>",
		"Figures/refused.html": "<iframe src=//outside.test/></iframe><script>x()</script>",
		"README.md":            "home\n",
	})
	return root, t.TempDir()
}

func runApproval(t *testing.T, root, configDir string, interactive bool, typed string, args ...string) (exit int, out, errOut string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exit = runFigureCommand(t.Context(), args[0], append([]string{"--root", root}, args[1:]...), &figureIO{
		in: strings.NewReader(typed), out: &stdout, errOut: &stderr, interactive: interactive,
	}, confdir.At(configDir), time.Now)
	return exit, stdout.String(), stderr.String()
}

func approvedHere(t *testing.T, root, configDir string) bool {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	approvals, err := approval.Open(confdir.At(configDir), resolved)
	if err != nil {
		t.Fatal(err)
	}
	approved, _, err := approvals.Approved("Figures/moving.html", sha256.Sum256([]byte(approvalFigure)))
	if err != nil {
		t.Fatal(err)
	}
	return approved
}

func TestAFigureIsApprovedOnlyByAPersonWhoTypesItsDigits(t *testing.T) {
	t.Parallel()
	root, configDir := approvalVault(t)
	for _, tt := range []struct {
		name     string
		terminal bool
		typed    string
		args     []string
		exit     int
		says     string
		approved bool
	}{
		{"no terminal", false, approvalDigits(), []string{approveFigureCommand, "Figures/moving.html"}, 2, "needs a person at a terminal", false},
		{"a flag to skip the question", true, approvalDigits(), []string{approveFigureCommand, "--yes", "Figures/moving.html"}, 2, "unknown flag", false},
		{"the wrong digits", true, "deadbeef", []string{approveFigureCommand, "Figures/moving.html"}, 1, "nothing was approved", false},
		{"the digits", true, approvalDigits(), []string{approveFigureCommand, "Figures/moving.html"}, 0, "Approved Figures/moving.html", true},
		{"revoked", false, "", []string{revokeFigureCommand, "Figures/moving.html"}, 0, "Revoked the approval", false},
		{"revoked again", false, "", []string{revokeFigureCommand, "Figures/moving.html"}, 0, "had no approval", false},
		{"a figure that is not shown", true, "\n", []string{approveFigureCommand, "Figures/refused.html"}, 1, "<iframe>", false},
		{"a figure with no script", true, "\n", []string{approveFigureCommand, "Figures/still.html"}, 1, "nothing to approve", false},
		{"a file that is not there", true, "\n", []string{approveFigureCommand, "Figures/missing.html"}, 2, "not a file this vault serves", false},
		{"a note", true, "\n", []string{approveFigureCommand, "README.md"}, 2, "is not a figure", false},
		{"a file outside the folder", true, "\n", []string{approveFigureCommand, "../outside.html"}, 2, "is not a figure", false},
	} {
		exit, out, errOut := runApproval(t, root, configDir, tt.terminal, tt.typed+"\n", tt.args...)
		if exit != tt.exit || !strings.Contains(out+errOut, tt.says) {
			t.Errorf("%s = %d, %q; want %d saying %q", tt.name, exit, out+errOut, tt.exit, tt.says)
		}
		if got := approvedHere(t, root, configDir); got != tt.approved {
			t.Fatalf("%s left the figure approved = %t", tt.name, got)
		}
	}
}

// TestThePersonIsShownEverythingThatWouldRun holds the report to the bytes that
// are approved, with nothing in them the terminal would act on.
func TestThePersonIsShownEverythingThatWouldRun(t *testing.T) {
	t.Parallel()
	root, configDir := approvalVault(t)
	sum := sha256.Sum256([]byte(approvalFigure))
	for _, tt := range []struct {
		command, path, content string
		says                   []string
	}{
		{approveFigureCommand, "moving.html", approvalFigure, []string{
			hex.EncodeToString(sum[:]), "Scripts  1 inline", "\n    https://outside.test/a\n", "fetch", "not a security boundary",
			"Script 1 of 1, 31 characters, exactly as approved:\n    | fetch('https://outside.test/a')\n",
		}},
		{approveFigureCommand, "hidden.html", "<script>ok()\x1b[2K\x1b[1Ahidden()</script><script>a = '\u202e' + b</script>", []string{
			"Script 1 of 2, 20 characters, exactly as approved:\n    | ok()\\x1b[2K\\x1b[1Ahidden()\n",
			"Script 2 of 2, 11 characters, exactly as approved:\n    | a = '\\u202e' + b\n",
			"The 2 script(s) above, 31 characters in all",
		}},
		// JavaScript ends a line, and so a comment, at these two characters.
		{approveFigureCommand, "spoof.html", "<script>// draws\u2028location.href=1\u2029go()\u200d</script>", []string{
			"    | // draws\\u2028\n    | location.href=1\\u2029\n    | go()\\u200d\n",
		}},
		{approveFigureCommand, "addressed.html", "<script>go(\"https://evil.test/\x1b[2K\u202e\")</script>", []string{"\n    https://evil.test/\\x1b[2K\\u202e"}},
		{approveFigureCommand, "turned\u202elmth.html", approvalFigure, []string{"Path     Figures/turned\\u202elmth.html\n"}},
		{approveFigureCommand, "plain\u202e.html", "<p>x</p>", []string{"Figures/plain\\u202e.html has no inline script"}},
		{approveFigureCommand, "meta.html", "<meta http-equiv=\"re\x1b[2Kfresh\u202e\" content=\"0\"><p>x</p>", []string{"\\x1b[2kfresh\\u202e"}},
		{approveFigureCommand, "none\x1b[2K\n.html", "", []string{"Figures/none\\x1b[2K\\x0a.html is not a file"}},
		{revokeFigureCommand, "none\x1b[2K.html", "", []string{"Figures/none\\x1b[2K.html had no approval"}},
	} {
		if tt.content != "" {
			writeFile(t, root, "Figures/"+tt.path, tt.content)
		}
		_, out, errOut := runApproval(t, root, configDir, true, "no\n", tt.command, "Figures/"+tt.path)
		for _, want := range tt.says {
			if !strings.Contains(out+errOut, want) {
				t.Errorf("%s %q does not say %q:\n%s", tt.command, tt.path, want, out+errOut)
			}
		}
		if strings.ContainsAny(out+errOut, "\x1b\u202e\u2028\u2029\u200d") {
			t.Errorf("%s %q hands the terminal a control or direction character:\n%q", tt.command, tt.path, out+errOut)
		}
	}
}

// promptWatcher calls seen once the question is on the screen.
type promptWatcher struct{ seen func() }

func (w *promptWatcher) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "To approve, type") {
		w.seen()
	}
	return len(p), nil
}

func TestApprovalStopsWhenAskedTo(t *testing.T) {
	t.Parallel()
	silent, hold := io.Pipe()
	t.Cleanup(func() { _ = hold.Close() }) //nolint:errcheck // a pipe's close never fails
	for name, typed := range map[string]io.Reader{"nothing typed": silent, "digits typed": strings.NewReader(approvalDigits() + "\n")} {
		root, configDir := approvalVault(t)
		ctx, cancel := context.WithCancel(t.Context())
		exit := runFigureCommand(ctx, approveFigureCommand, []string{"--root", root, "Figures/moving.html"}, &figureIO{
			in: typed, out: &promptWatcher{seen: cancel}, errOut: io.Discard, interactive: true,
		}, confdir.At(configDir), time.Now)
		cancel()
		if exit != 1 || approvedHere(t, root, configDir) {
			t.Errorf("%s: a stopped command = %d, want 1 and nothing approved", name, exit)
		}
	}
}
