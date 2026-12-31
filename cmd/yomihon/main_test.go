package main

import (
	"bufio"
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/schema"
)

func buildYomihonBinary(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "yomihon")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".") // #nosec G204 -- a fixed tool and a path of this test's
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
	return binary
}

func isolatedUserEnv(home string) []string {
	return []string{"HOME=" + home, "USERPROFILE=" + home, "PATH=" + os.Getenv("PATH")}
}

func runYomihonBinary(t *testing.T, binary string, args, env []string) (exit int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(t.Context(), binary, args...) // #nosec G204 -- the binary this test built
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &out, &errOut
	if err := cmd.Run(); err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			t.Fatalf("run yomihon %v: %v", args, err)
		}
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// startYomihonBinary serves a folder until the test ends or stops it, and
// answers the address it printed.
func startYomihonBinary(t *testing.T, binary string, env []string, root string) (server *exec.Cmd, address string, exited <-chan error) {
	t.Helper()
	server = exec.CommandContext(t.Context(), binary, root) // #nosec G204 -- the binary this test built and a folder it made
	server.Env = env
	var logged lockedBuffer
	server.Stderr = &logged
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("server stderr:\n%s", logged.String())
		}
	})
	stdout, err := server.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read the address: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, _ = io.Copy(io.Discard, stdout) //nolint:errcheck // the end of the process is what this waits for
		done <- server.Wait()
	}()
	return server, strings.TrimSpace(line), done
}

// TestTheBinaryAnswersWithoutTouchingTheReadersHome runs the built program
// where its exit status, its two outputs and what it leaves behind all count.
func TestTheBinaryAnswersWithoutTouchingTheReadersHome(t *testing.T) {
	t.Parallel()
	binary := buildYomihonBinary(t)
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	version := fmt.Sprintf("yomihon %s %s/%s\n", info.Main.Version, runtime.GOOS, runtime.GOARCH)
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		schema.ContractRelPath: fixtureRules(t) + "\n[privacy]\nnever_egress_dirs = []\n",
		"Writing/Present.md":   "---\ntype: lesson\ncreated: 2026-01-01\n---\n[[Nobody Wrote This]]\n",
	})
	file := filepath.Join(folder, "Writing", "Present.md")
	for _, tt := range []struct {
		args           []string
		exit           int
		stdout, stderr string
	}{
		{args: []string{"--help"}, stdout: "Usage:"},
		{args: []string{"check", "--help"}, stdout: "Usage:"},
		{args: []string{"--version"}, stdout: version},
		{args: []string{"check", "--root", folder}, stdout: `{"`},
		{args: []string{"serv"}, exit: 2, stderr: `yomihon: "serv" is neither a command nor a folder`},
		{args: []string{"serve", "one", "two"}, exit: 2, stderr: "yomihon: usage: "},
		{args: []string{"serve", file}, exit: 2, stderr: fmt.Sprintf("yomihon: %q is not a folder\n", file)},
		{args: []string{folder}, exit: 2, stderr: `yomihon: YOMIHON_PORT "not-a-port" must be an integer from 0 to 65535`},
	} {
		home := t.TempDir()
		exit, stdout, stderr := runYomihonBinary(t, binary, tt.args, append(isolatedUserEnv(home), "YOMIHON_PORT=not-a-port"))
		if exit != tt.exit || !strings.HasPrefix(stdout, tt.stdout) || !strings.HasPrefix(stderr, tt.stderr) || (stdout == "") == (stderr == "") {
			t.Errorf("yomihon %q = exit %d, stdout %q, stderr %q; want %d, %q, %q", tt.args, exit, stdout, stderr, tt.exit, tt.stdout, tt.stderr)
		}
		if tt.stdout == `{"` && !json.Valid([]byte(strings.SplitN(stdout, "\n", 2)[0])) {
			t.Errorf("a pipe is given %q, want the format for programs", stdout)
		}
		if entries, readErr := os.ReadDir(home); readErr != nil || len(entries) != 0 {
			t.Errorf("yomihon %q left %v in the reader's home, %v", tt.args, entries, readErr)
		}
	}
}

func TestTheArgumentsSayWhatIsAskedFor(t *testing.T) {
	t.Parallel()
	here := t.TempDir()
	for _, tt := range []struct {
		argv    []string
		command string
		args    []string
	}{
		{nil, "serve", nil},
		{[]string{here}, "serve", []string{here}},
		{[]string{"serve", here}, "serve", []string{here}},
		{[]string{"check", "--all"}, "check", []string{"--all"}},
		{[]string{"serv"}, "serv", nil},
	} {
		if command, args := dispatch(tt.argv); command != tt.command || !slices.Equal(args, tt.args) {
			t.Errorf("dispatch(%q) = %q %q, want %q %q", tt.argv, command, args, tt.command, tt.args)
		}
	}
	for _, tt := range []struct {
		args  []string
		topic string
	}{
		{[]string{"check", "--root", "notes", "--help"}, "check"},
		{[]string{"help", "vaults", "remove"}, "vaults"},
		{[]string{here, "--help"}, "serve"},
		// A note may be called help, and a typo is reported as one.
		{[]string{"exists", "--", "--help"}, ""},
		{[]string{"exists", "help"}, ""},
		{[]string{"chekc", "--help"}, ""},
	} {
		if text, handled, err := helpRequest(tt.args); err != nil || handled != (tt.topic != "") || text != commandHelp[tt.topic] {
			t.Errorf("helpRequest(%q) = %.40q, %t, %v; want the help of %q", tt.args, text, handled, err, tt.topic)
		}
	}
}

func TestServeReadsTheFolderNamedOrTheOneItStandsIn(t *testing.T) {
	t.Parallel()
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		args []string
		want string
	}{
		{nil, here},
		{[]string{"notes"}, "notes"},
		{[]string{"--root", "notes"}, "notes"},
		{[]string{"--root=notes"}, "notes"},
		{[]string{"--", "-notes"}, "-notes"},
		{[]string{"--root", ""}, ""},
		{[]string{"--root"}, ""},
		{[]string{"--root=first", "--root=second"}, "second"},
		{[]string{"--root=first", "second"}, ""},
		{[]string{"first", "second"}, ""},
		{[]string{"--all"}, ""},
		{[]string{"--unknown"}, ""},
	} {
		if got, rootErr := serveRoot(tt.args); got != tt.want || (rootErr != nil) != (tt.want == "") {
			t.Errorf("serveRoot(%q) = %q, %v; want %q", tt.args, got, rootErr, tt.want)
		}
	}
}

func TestTheConfigurationIsCheckedBeforeServing(t *testing.T) {
	root := t.TempDir()
	for value, want := range map[string]string{"": defaultPort, "0": "0", "65535": "65535", "65536": "", "-1": "", "0x26c4": ""} {
		t.Setenv("YOMIHON_PORT", value)
		cfg, err := loadConfig(root)
		if cfg.port != want || (operatorFault(err) != nil) != (want == "") {
			t.Errorf("YOMIHON_PORT=%q = port %q, %v; want %q", value, cfg.port, err, want)
		}
	}
	t.Setenv("YOMIHON_PORT", "")
	writeFile(t, root, "Note.md", "# Note\n")
	refused := []string{filepath.Join(root, "nowhere"), filepath.Join(root, "Note.md")}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0); err != nil {
			t.Fatal(err)
		}
		refused = append(refused, locked)
	}
	for _, folder := range refused {
		if _, err := loadConfig(folder); operatorFault(err) == nil || !strings.Contains(err.Error(), strconv.Quote(folder)) {
			t.Errorf("loadConfig(%q) = %v, want a refusal that names the folder", folder, err)
		}
	}
}

func TestAPersonIsGivenTextAndAProgramJSON(t *testing.T) {
	t.Parallel()
	machine, person := judge.FormatJSON, judge.FormatHuman
	for _, tt := range []struct {
		named    *judge.Format
		terminal bool
		want     judge.Format
	}{{&machine, true, judge.FormatJSON}, {&person, false, judge.FormatHuman}, {nil, true, judge.FormatHuman}, {nil, false, judge.FormatJSON}} {
		if got := resolveFormat(tt.named, tt.terminal); got != tt.want {
			t.Errorf("resolveFormat(%v, %t) = %v, want %v", tt.named, tt.terminal, got, tt.want)
		}
	}
}

// TestAFolderIsReadWithNothingKeptWhereNoConfigurationDirectoryIsNamed also
// stands in the folder being read with a home named relative to it, where
// keeping anything would write into the vault.
func TestAFolderIsReadWithNothingKeptWhereNoConfigurationDirectoryIsNamed(t *testing.T) {
	for _, home := range []string{"", "."} {
		t.Run("HOME="+home, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, governedFiles(t))
			t.Chdir(root)
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("AppData", home)
			before := vaultState(t, root)
			cfg, err := loadConfig(root)
			if err != nil || !cfg.configDir.IsZero() || cfg.noConfigDir == "" || !userConfig().configDir.IsZero() {
				t.Fatalf("loadConfig = %+v, %v; want no configuration directory and why", cfg, err)
			}
			site := openReadingSite(t, cfg.root, cfg.configDir, slog.New(slog.DiscardHandler))
			if page := readingPage(t, site, "/notes/Concepts/alpha.md"); strings.Contains(page, "data-mark-control") {
				t.Error("a note offers to keep a place there is nowhere to keep")
			}
			req := siteRequest(t, http.MethodPut, mark.BookmarkPath, strings.NewReader(bookmarkBody("Concepts/alpha.md")))
			req.Header.Set("Content-Type", "application/json")
			if kept := serve(site, req); kept.Code != http.StatusNotFound && kept.Code != http.StatusMethodNotAllowed {
				t.Errorf("PUT /bookmark = %d, want an address that is not there", kept.Code)
			}
			assertSameVault(t, before, vaultState(t, root))
		})
	}
}
