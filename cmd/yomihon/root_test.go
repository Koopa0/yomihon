package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestServeRootPrecedence locks how the served folder is chosen. The first
// version of this answered the complaint halfway: it added a flag but kept a
// path compiled into the binary as the default, so a reader who named nothing
// still got one particular person's vault instead of the folder they were
// standing in — while this program's own check and search commands had always
// read the current directory. Naming a folder needs no flag now, and naming
// nothing means here.
func TestServeRootPrecedence(t *testing.T) {
	// Not parallel: the precedence under test is partly environmental, and
	// t.Setenv cannot run inside a parallel test.
	tests := []struct {
		name     string
		args     []string
		env      string
		want     string
		wantHere bool
		wantErr  bool
	}{
		{name: "flag names the folder", args: []string{"--root", "/tmp/flag"}, want: "/tmp/flag"},
		{name: "inline flag names the folder", args: []string{"--root=/tmp/flag"}, want: "/tmp/flag"},
		{name: "empty flag value is refused", args: []string{"--root", ""}, wantErr: true},
		{name: "empty inline root is refused", args: []string{"--root="}, wantErr: true},
		{name: "a trailing root flag is refused", args: []string{"--root"}, wantErr: true},
		{name: "two root flags are refused", args: []string{"--root=first", "--root=second"}, wantErr: true},
		{name: "a root flag and positional conflict", args: []string{"--root=first", "second"}, wantErr: true},
		{name: "extra positionals are refused", args: []string{"first", "second"}, wantErr: true},
		{name: "a terminator does not hide extra positionals", args: []string{"--", "first", "-second"}, wantErr: true},
		{name: "a terminator introduces a dash named folder", args: []string{"--", "-vault"}, want: "-vault"},
		{name: "a terminator keeps remaining flags positional", args: []string{"--", "--root=vault"}, want: "--root=vault"},
		{name: "a terminator with no folder means here", args: []string{"--"}, wantHere: true},
		{name: "a spaced flag accepts a dash named value", args: []string{"--root", "-vault"}, want: "-vault"},
		{name: "a flag consumes a terminator as its value", args: []string{"--root", "--"}, want: "--"},
		{name: "an inline root can precede a terminator", args: []string{"--root=vault", "--"}, want: "vault"},
		{name: "format belongs to adjudication", args: []string{"--format=json"}, wantErr: true},
		{name: "all belongs to adjudication", args: []string{"--all"}, wantErr: true},
		{name: "deny belongs to adjudication", args: []string{"--deny=warn"}, wantErr: true},
		{name: "baseline belongs to adjudication", args: []string{"--baseline=old.jsonl"}, wantErr: true},
		{name: "a bare directory is the folder to read", args: []string{"/tmp/flag"}, want: "/tmp/flag"},
		{name: "unknown flag is refused", args: []string{"--vault", "/tmp/flag"}, wantErr: true},
		{name: "an environment that used to name the folder no longer does", args: nil, env: "/tmp/env", wantHere: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("YOMIHON_ROOT", tt.env)
			got, err := serveRoot(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("serveRoot(%q) = %q, want an error", tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("serveRoot(%q) error = %v", tt.args, err)
			}
			want := tt.want
			if tt.wantHere {
				want, err = os.Getwd()
				if err != nil {
					t.Fatalf("Getwd() error = %v", err)
				}
			}
			if got != want {
				t.Errorf("serveRoot(%q) = %q, want %q", tt.args, got, want)
			}
		})
	}
}

// TestServeHelpNamesEveryWayToChooseTheFolder locks the help text against the
// thing it exists to prevent: a first run where the reader cannot discover how
// to point the tool at their own folder.
func TestServeHelpNamesEveryWayToChooseTheFolder(t *testing.T) {
	t.Parallel()

	text, handled, err := helpRequest([]string{"serve", "--help"})
	if err != nil || !handled {
		t.Fatalf("helpRequest(serve --help) = handled %t, err %v", handled, err)
	}
	for _, want := range []string{"<dir>", "standing in", "--root"} {
		if !strings.Contains(text, want) {
			t.Errorf("serve help does not name %q; text = %q", want, text)
		}
	}
}

// TestServeHelpNamesThePortTheServerBinds ties the help line to the port the
// configuration actually falls back to. The number used to be written in both
// places independently, so nothing caught a change to one of them, and a help
// line naming a port the server does not listen on is worse than no help line
// at all: the operator trusts it over the source.
func TestServeHelpNamesThePortTheServerBinds(t *testing.T) {
	// Not parallel: the fallback only runs when the environment names no
	// port, and t.Setenv cannot run inside a parallel test.
	t.Setenv("YOMIHON_PORT", "")

	cfg, err := loadConfig(t.TempDir())
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if cfg.port != defaultPort {
		t.Fatalf("loadConfig() port = %q, want the default %q", cfg.port, defaultPort)
	}
	if want := "(default " + cfg.port + ")"; !strings.Contains(commandHelp["serve"], want) {
		t.Errorf("serve help does not contain %q; text = %q", want, commandHelp["serve"])
	}
}

// Naming no folder means the one the reader is standing in. It used to mean a
// path compiled into the binary, which is the author's own setup wearing the
// costume of a default: anyone else's first run read a directory they had
// never mentioned.
func TestServeRootDefaultsToHere(t *testing.T) {
	// Not parallel: it clears an environment variable, and t.Setenv cannot
	// run inside a parallel test.
	t.Setenv("YOMIHON_ROOT", "")
	here, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	got, err := serveRoot(nil)
	if err != nil {
		t.Fatalf("serveRoot(nil) error = %v", err)
	}
	if got != here {
		t.Errorf("serveRoot(nil) = %q, want the current directory %q", got, here)
	}
	if strings.Contains(got, "obsidian") {
		t.Errorf("serveRoot(nil) = %q, which still reaches for one particular vault", got)
	}
}

// Reading a folder is what this program is for, so it is what the bare command
// does — in the folder you are standing in, the way tools that serve a
// directory behave and the way this program's own check and search commands
// already behaved while serve alone insisted on a subcommand and a flag.
func TestDispatch(t *testing.T) {
	t.Parallel()

	here := t.TempDir()
	tests := []struct {
		name     string
		argv     []string
		wantCmd  string
		wantArgs []string
	}{
		{name: "nothing means serve here", wantCmd: "serve"},
		{name: "a directory means serve it", argv: []string{here}, wantCmd: "serve", wantArgs: []string{here}},
		{name: "serve stays explicit", argv: []string{"serve", here}, wantCmd: "serve", wantArgs: []string{here}},
		{name: "a command is a command", argv: []string{"check", "--all"}, wantCmd: "check", wantArgs: []string{"--all"}},
		// A command name wins over a directory of the same name, so a folder
		// called check cannot capture the command; naming it needs the
		// explicit form, which is why that form stays.
		{name: "search keeps its own arguments", argv: []string{"search", "kafka"}, wantCmd: "search", wantArgs: []string{"kafka"}},
		// Neither a command nor a directory: saying so beats serving the
		// current folder under a name the reader plainly did not mean.
		{name: "a typo is neither", argv: []string{"serv"}, wantCmd: "serv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotCmd, gotArgs := dispatch(tt.argv)
			if gotCmd != tt.wantCmd {
				t.Errorf("dispatch(%q) command = %q, want %q", tt.argv, gotCmd, tt.wantCmd)
			}
			if len(gotArgs) != len(tt.wantArgs) {
				t.Fatalf("dispatch(%q) args = %q, want %q", tt.argv, gotArgs, tt.wantArgs)
			}
			for i := range gotArgs {
				if gotArgs[i] != tt.wantArgs[i] {
					t.Errorf("dispatch(%q) args = %q, want %q", tt.argv, gotArgs, tt.wantArgs)
					break
				}
			}
		})
	}
}

// A folder that is not there, is a file or may not be read is a slip of the operator's, told
// in a line that names it and not as a failure of the program.
func TestAFolderThatCannotBeReadIsRefusedByName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	note := filepath.Join(dir, "Q.md")
	if err := os.WriteFile(note, []byte("# Q\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused := []string{filepath.Join(dir, "nowhere"), note}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		locked := filepath.Join(dir, "locked")
		if err := os.Mkdir(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		refused = append(refused, locked)
	}
	for _, root := range refused {
		_, err := loadConfig(root)
		if fault := operatorFault(err); fault == nil || !strings.Contains(fault.Error(), strconv.Quote(root)) {
			t.Errorf("loadConfig(%q) = %v, want a refusal that names the folder", root, err)
		}
	}
}
