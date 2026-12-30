package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/schema"
)

// The front end of the three adjudicating commands — check, coverage and
// exists. It reads the words typed after the command, decides which folder to
// judge, hands the engine already-resolved options, and turns what comes back
// into stdout bytes, stderr sentences and a process exit code.
//
// It lives here rather than in the engine because this is where the usage
// strings live, and a parser that disagrees with the usage string it is
// documented by fails nowhere. The engine keeps the judging and the frozen
// output; every word that is only a word because a person typed it at a shell —
// the flag spellings, the working directory, the paragraph after a refusal —
// belongs to the binary.

// commandArgs holds the common flags parsed from a serve, check, coverage, or exists
// invocation and the positionals owned by that invocation.
type commandArgs struct {
	root string
	// serve refuses repeated roots; the adjudicating commands keep the last.
	rootCount int
	format    *outputFormat
	all       bool
	deny      []string
	baseline  string
	// adopt is the path a vault had before it moved; only marks takes it.
	adopt string
	// export is the flag only marks takes, which prints the reader's own words.
	export      bool
	positionals []string
}

// runCommand parses and runs one adjudicating command. It writes only the
// command's frozen payload to stdout, writes usage or tool failures to stderr,
// and returns the process exit code: 0 for success, 1 for a gate hit or missing
// note, and 2 for an invalid invocation or tool failure.
func runCommand(
	ctx context.Context,
	command string,
	args []string,
	stdout, stderr io.Writer,
	stdoutIsTerminal bool,
) int {
	parsed, err := parseCommandArgs(args)
	if err != nil {
		return commandError(stderr, err)
	}
	if err = validateCommandArgs(command, &parsed); err != nil {
		return commandError(stderr, err)
	}
	if parsed.root == "" {
		parsed.root, err = os.Getwd()
		if err != nil {
			return commandError(stderr, fmt.Errorf("resolve working directory: %w", err))
		}
	}
	format := engineFormat(resolveFormat(parsed.format, stdoutIsTerminal))

	var payload egress.Payload
	var exit int
	switch command {
	case "check":
		payload, exit, err = judge.RunCheck(ctx, &judge.CheckOptions{
			Root:     parsed.root,
			Paths:    parsed.positionals,
			All:      parsed.all,
			Deny:     parsed.deny,
			Baseline: parsed.baseline,
			Format:   format,
		})
	case "coverage":
		payload, exit, err = judge.RunCoverage(ctx, &judge.CoverageOptions{Root: parsed.root, Format: format})
	case "exists":
		payload, exit, err = judge.RunExists(ctx, &judge.ExistsOptions{
			Root: parsed.root, Name: parsed.positionals[0], Format: format,
		})
	default:
		return commandError(stderr, fmt.Errorf("unknown command %q", command))
	}
	if err != nil {
		return commandError(stderr, err)
	}
	if _, err := payload.WriteTo(stdout); err != nil {
		return commandError(stderr, fmt.Errorf("write output: %w", err))
	}
	return exit
}

// validateCommandArgs refuses flags and positionals a command does not own.
// Each of the three takes a different subset of one flag set, and the usage
// strings beside this file are where a reader learns which.
func validateCommandArgs(command string, args *commandArgs) error {
	if args.adopt != "" {
		return fmt.Errorf("%s does not accept --adopt", command)
	}
	if args.export {
		return fmt.Errorf("%s does not accept --export", command)
	}
	switch command {
	case "check":
		return scopeIsNotTheVaultItself(args.positionals)
	case "coverage":
		if err := refuseCheckFlags(command, args); err != nil {
			return err
		}
		if len(args.positionals) > 0 {
			return errors.New("coverage takes no positional arguments")
		}
		return nil
	case "exists":
		if err := refuseCheckFlags(command, args); err != nil {
			return err
		}
		if len(args.positionals) != 1 {
			return errors.New("exists takes exactly one name argument")
		}
		return refuseNoName(args.positionals[0])
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

// refuseNoName refuses what no note can be called: an empty name, which a shell
// variable never set writes, and a wikilink, which names a note inside brackets.
// Answering either with "none does" would let a write through that is gated on
// that answer.
func refuseNoName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return errors.New("exists needs a name, and the one given is empty")
	case strings.HasPrefix(name, "[[") && strings.HasSuffix(name, "]]"):
		return errors.New("exists takes a name without its brackets, such as Start")
	default:
		return nil
	}
}

// refuseCheckFlags refuses on coverage and exists the flags only check takes.
func refuseCheckFlags(command string, args *commandArgs) error {
	switch {
	case args.all:
		return fmt.Errorf("%s does not accept --all", command)
	case len(args.deny) > 0:
		return fmt.Errorf("%s does not accept --deny", command)
	case args.baseline != "":
		return fmt.Errorf("%s does not accept --baseline", command)
	}
	return refuseMarkdown(command, args.format)
}

// scopeIsNotTheVaultItself refuses a scope written as an absolute path, before
// any folder is opened, and names the word to move. The command takes two
// directory-shaped words that read alike: the vault, after --root, and a
// filter, spelled from the vault's own root. Refusing here rather than in the
// engine keeps a reader outside their vault from being told it has no contract.
func scopeIsNotTheVaultItself(positionals []string) error {
	for _, p := range positionals {
		if !filepath.IsAbs(p) && !strings.HasPrefix(p, "/") {
			continue
		}
		return fmt.Errorf(
			"path filter %q is an absolute path, and a filter names part of the vault from the vault's own root, such as %s; the vault itself goes after --root",
			p, vaultRelativeScope)
	}
	return nil
}

// vaultRelativeScope stands in for a real path in the refusal above. It is a
// shape rather than a name taken from any particular vault: the directories a
// reader keeps notes in are theirs to name, and quoting one they do not have
// would send them looking for it. The engine's own refusals reach for an
// example of the same shape; neither is authority for the other, since an
// example of a well-formed path is not vocabulary anything has to agree on.
const vaultRelativeScope = `"Notes" or "Notes/topic.md"`

// parseCommandArgs accepts both --flag value and --flag=value spellings. An
// unknown flag, a missing value, or an empty value is an error. A -- argument
// ends flag parsing; every remaining argument is positional.
func parseCommandArgs(args []string) (commandArgs, error) {
	var parsed commandArgs
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			parsed.positionals = append(parsed.positionals, args...)
			return parsed, nil
		}
		name, inline, hasInline := strings.Cut(arg, "=")
		switch name {
		case "--all", "--export":
			if hasInline {
				return parsed, fmt.Errorf("flag %s takes no value", name)
			}
			parsed.setSwitch(name)
		case "--root", "--baseline", "--deny", "--format", "--adopt":
			value, rest, err := commandFlagValue(name, inline, hasInline, args)
			if err != nil {
				return parsed, err
			}
			args = rest
			if err := parsed.setFlag(name, value); err != nil {
				return parsed, err
			}
		default:
			if strings.HasPrefix(arg, "-") {
				return parsed, fmt.Errorf("unknown flag %q; see \"yomihon <command> --help\"", arg)
			}
			parsed.positionals = append(parsed.positionals, arg)
		}
	}
	return parsed, nil
}

func commandFlagValue(name, inline string, hasInline bool, rest []string) (value string, remaining []string, err error) {
	switch {
	case hasInline:
		value, remaining = inline, rest
	case len(rest) == 0:
		return "", rest, fmt.Errorf("flag %s needs a value", name)
	default:
		value, remaining = rest[0], rest[1:]
	}
	if value == "" {
		return "", remaining, fmt.Errorf("flag %s needs a non-empty value", name)
	}
	return value, remaining, nil
}

// setSwitch sets a flag that takes no value.
func (args *commandArgs) setSwitch(name string) {
	switch name {
	case "--all":
		args.all = true
	case "--export":
		args.export = true
	}
}

func (args *commandArgs) setFlag(name, value string) error {
	switch name {
	case "--root":
		args.root = value
		args.rootCount++
	case "--baseline":
		args.baseline = value
	case "--adopt":
		args.adopt = value
	case "--deny":
		args.deny = append(args.deny, value)
	case "--format":
		format, ok := parseFormat(value)
		if !ok {
			return fmt.Errorf("invalid --format %q; use json, human, or md", value)
		}
		args.format = &format
	}
	return nil
}

// engineFormat is the judge's name for the shape a command was asked for.
func engineFormat(f outputFormat) judge.Format {
	switch f {
	case formatJSON:
		return judge.FormatJSON
	case formatHuman:
		return judge.FormatHuman
	case formatMarkdown:
		return judge.FormatMarkdown
	default:
		panic(fmt.Sprintf("main: unknown outputFormat: %d", int(f)))
	}
}

// contractGuidance is the paragraph a person needs after a refusal a program
// only needs the first line of. Naming where the contract belongs is not the
// redaction these commands refuse: what they withhold is an account of an
// existing file's keys, which is vault content, and a path is not.
func contractGuidance(err error) string {
	switch {
	case errors.Is(err, egress.ErrUndeclared):
		return ""
	case errors.Is(err, egress.ErrUnavailable):
		return "  The rules file is at " + schema.ContractRelPath + " and yomihon could not use it.\n" +
			"  The reason is not printed here: this command's output is written for a program to\n" +
			"  read, and stating the reason would quote the rules back out under exactly the\n" +
			"  policy that is missing. Read it where reading is the point: yomihon serve\n" +
			"  --root <dir> states the cause on the page, and the server logs it at startup.\n"
	default:
		return ""
	}
}

// commandError says why a command did not run. An error may spell a name from
// the vault, so it is written as one line no terminal acts on.
func commandError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "yomihon: %s\n", escapeTerminal(err.Error())) //nolint:errcheck // an already-failing command has no second channel for a stderr failure
	if guidance := contractGuidance(err); guidance != "" {
		_, _ = fmt.Fprint(stderr, guidance) //nolint:errcheck // the same already-failing channel
	}
	return 2
}
