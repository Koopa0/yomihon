package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/schema"
)

func TestTwoDashesEndTheFlags(t *testing.T) {
	t.Parallel()
	got, err := parseCommandArgs([]string{"--root=first", "--root", "second", "note", "--", "--root=other", "--", "--all"})
	if err != nil {
		t.Fatal(err)
	}
	want := commandArgs{given: []string{"--root", "--root"}, root: "second", positionals: []string{"note", "--root=other", "--", "--all"}}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(commandArgs{})); diff != "" {
		t.Errorf("parseCommandArgs mismatch (-want +got):\n%s", diff)
	}
}

// adjudicate runs one command on root and answers its exit and what it wrote.
func adjudicate(t *testing.T, command, root string, args ...string) (exit int, stdout, stderr string) {
	t.Helper()
	var out, errs bytes.Buffer
	exit = runCommand(t.Context(), command, append([]string{"--root=" + root, "--format=json"}, args...), &out, &errs, false)
	return exit, out.String(), errs.String()
}

func TestACommandRefusesWhatItDoesNotTake(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for _, tt := range []struct {
		args string // the command first
		want string
	}{
		{"exists", "exists takes exactly one name argument"},
		{"exists| ", "exists needs a name, and the one given is empty"},
		{"exists|[[Start]]", "exists takes a name without its brackets, such as Start"},
		{"exists|--all|a", "exists does not accept --all"},
		{"exists|--format=md|a", "exists does not accept --format md"},
		{"coverage|a", "coverage takes no positional arguments"},
		{"coverage|--deny|warn", "coverage does not accept --deny"},
		{"coverage|--baseline|old.jsonl", "coverage does not accept --baseline"},
		{"check|--adopt|/earlier", "check does not accept --adopt"},
		{"check|--export", "check does not accept --export"},
		{"check|--mystery", `unknown flag "--mystery"`},
		{"check|--root", "flag --root needs a value"},
		{"check|--root=", "flag --root needs a non-empty value"},
		{"check|--all=yes", "flag --all takes no value"},
		{"check|--format=yaml", `invalid --format "yaml"`},
		{"check|" + folder, `path filter "` + folder + `" is an absolute path, and a filter names part of the vault from the vault's own root, such as "Notes" or "Notes/topic.md"; the vault itself goes after --root`},
	} {
		args := strings.Split(tt.args, "|")
		var stdout, stderr bytes.Buffer
		exit := runCommand(t.Context(), args[0], args[1:], &stdout, &stderr, false)
		if exit != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "yomihon: "+tt.want) {
			t.Errorf("%q = %d, stdout %q, stderr %q; want 2, nothing, %q", args, exit, stdout.String(), stderr.String(), tt.want)
		}
	}
}

// TestACommandReadsNothingUnderRulesItCannotUse is the third promise at the
// three commands a program calls: nothing is said, and the refusal repeats
// nothing the rules file wrote.
func TestACommandReadsNothingUnderRulesItCannotUse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, rules string
		says        []string
	}{
		{"not a rules file", "[SECRET-token\n", []string{"could not use it", schema.ContractRelPath, "yomihon serve"}},
		{"a key nothing reads", "SecretKey = \"SECRET-token\"\n[privacy]\nnever_egress_dirs = [\"PrivateFolder\"]\n", []string{"could not use it"}},
		{"no privacy table", "[types.note]\n", []string{"add a [privacy] table"}},
	} {
		for _, command := range []string{"check", "coverage", "exists"} {
			root := t.TempDir()
			writeFile(t, root, schema.ContractRelPath, tt.rules)
			writeFile(t, root, "PrivateFolder/candidate.md", "words\n")
			var args []string
			if command == "exists" {
				args = []string{"candidate"}
			}
			exit, stdout, stderr := adjudicate(t, command, root, args...)
			if exit != 2 || stdout != "" {
				t.Errorf("%s with %s = %d, %q; want 2 and nothing", command, tt.name, exit, stdout)
			}
			for _, said := range tt.says {
				if !strings.Contains(stderr, said) {
					t.Errorf("%s with %s says %q, want it to say %q", command, tt.name, stderr, said)
				}
			}
			for _, leaked := range []string{"SecretKey", "SECRET-token", "PrivateFolder", "candidate"} {
				if strings.Contains(stderr, leaked) {
					t.Errorf("%s with %s repeats %q: %s", command, tt.name, leaked, stderr)
				}
			}
		}
	}
}

// TestNoCommandLetsANameActOnATerminal gives every command that prints a name
// one with an escape sequence, a line break and a direction override in it, and
// check a link that holds a byte that is no character.
func TestNoCommandLetsANameActOnATerminal(t *testing.T) {
	t.Parallel()
	const loud = "a\x1b[2J\nb\u202e"
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		schema.ContractRelPath:                  fixtureRules(t) + "\n[privacy]\nnever_egress_dirs = []\n",
		"Concepts/" + loud + "/" + loud + ".md": "---\ntype: concept\ncreated: 2026-01-01\n---\n[[Gone" + loud + "]] [[Gone\u202e]] [[Gone\u202e]] [[Gone\x9b2J]]\n",
	})
	broken := t.TempDir()
	writeFile(t, broken, loud+"/"+schema.ContractRelPath, "")
	for _, line := range [][]string{
		{"check", root, "human"}, {"check", root, "md"}, {"coverage", root, "human"},
		{"exists", root, "human", loud}, {"exists", root, "human", "No " + loud},
		{"check", root, "human", "Concepts/" + loud + "/gone.md"}, {"check", root, "human", "--deny=" + loud}, {"coverage", broken, "human"},
	} {
		_, stdout, stderr := adjudicate(t, line[0], line[1], append([]string{"--format=" + line[2]}, line[3:]...)...)
		said := stdout + stderr
		if !strings.Contains(said, `\u202e`) {
			t.Errorf("%q does not show the name as it is:\n%q", line, said)
		}
		for _, r := range said {
			if r != '\n' && egress.ActsOnTerminal(r) || strings.Contains(said, "2J\nb") || !utf8.ValidString(said) {
				t.Errorf("%q prints what a terminal acts on:\n%q", line, said)
				break
			}
		}
	}
	configDir := t.TempDir()
	path := addVault(t, configDir, folderNamed(t, t.TempDir(), loud), someFreePort(t)).Path
	for _, args := range [][]string{nil, {"remove", path}} {
		if _, stdout, _ := runVaultsCommand(t, configDir, true, args...); !strings.Contains(stdout, `a\u001b[2J\nb\u202e`) {
			t.Errorf("vaults %q = %q", args, stdout)
		}
	}
}

func TestTheTypedWordsReachTheEngine(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	baseline := filepath.Join(t.TempDir(), "baseline.jsonl")
	writeFile(t, filepath.Dir(baseline), filepath.Base(baseline), `{"fingerprint":"c6a289a5d2524c77"}`+"\n")
	writeFiles(t, root, map[string]string{
		schema.ContractRelPath:    fixtureRules(t) + "\n[privacy]\nnever_egress_dirs = [\"Diary\"]\n",
		"Writing/-name.md":        "---\ntype: lesson\ncreated: 2026-01-01\nslug: present\n---\n[[Nobody Wrote This]]\n",
		"Diary/Private/Hidden.md": "# Hidden\n",
	})
	_, findings, _ := adjudicate(t, "check", root)
	if !strings.Contains(findings, `"severity":"error"`) {
		t.Fatalf("check found no error to deny: %s", findings)
	}
	for _, tt := range []struct {
		name, command string
		args          []string
		exit          int
		out, says     string
	}{
		{"a name a note answers to", "exists", []string{"--", "-name"}, 0, `{"query":"-name","matches":[{"path":"Writing/-name.md","field":"filename","value":"-name"}]}` + "\n", ""},
		{"a name nothing answers to", "exists", []string{"Nothing"}, 1, `{"query":"Nothing","matches":[]}` + "\n", ""},
		{"a name of withheld ground", "exists", []string{"Private/Hidden"}, 0, `{"query":"Private/Hidden","matches":[],"withheld":true}` + "\n", ""},
		{"findings that are not denied", "check", nil, 0, findings, ""},
		{"findings that are denied", "check", []string{"--deny=error"}, 1, findings, ""},
		{"a baseline of another version", "check", []string{"--baseline=" + baseline}, 2, "", "version"},
		{"a scope that names nothing", "check", []string{"Nowhere"}, 2, "", "names nothing in this vault"},
	} {
		exit, stdout, stderr := adjudicate(t, tt.command, root, tt.args...)
		if exit != tt.exit || stdout != tt.out || !strings.Contains(stderr, tt.says) || (tt.says == "") != (stderr == "") {
			t.Errorf("%s: %s %q = %d, %q, %q; want %d, %q, saying %q", tt.name, tt.command, tt.args, exit, stdout, stderr, tt.exit, tt.out, tt.says)
		}
	}
}
