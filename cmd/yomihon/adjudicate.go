package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/schema"
)

// The front end of the three adjudicating commands: check, coverage and exists.
// It reads the words typed after the command, hands the check resolved options,
// and turns what comes back into output, a sentence and an exit code.

// commandArgs is what one command line says, whichever command it is for. A flag
// with one value that is given twice keeps the last.
type commandArgs struct {
	// given is every flag as it was met, for a command to refuse one that is
	// not its own.
	given    []string
	root     string
	format   *judge.Format
	all      bool
	deny     []string
	baseline string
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
	root, format := parsed.folder(), resolveFormat(parsed.format, stdoutIsTerminal)

	var payload egress.Payload
	var exit int
	switch command {
	case "check":
		payload, exit, err = judge.RunCheck(ctx, &judge.CheckOptions{
			Root:     root,
			Paths:    parsed.positionals,
			All:      parsed.all,
			Deny:     parsed.deny,
			Baseline: parsed.baseline,
			Format:   format,
		})
	case "coverage":
		payload, exit, err = judge.RunCoverage(ctx, &judge.CoverageOptions{Root: root, Format: format})
	case "exists":
		payload, exit, err = judge.RunExists(ctx, &judge.ExistsOptions{
			Root: root, Name: parsed.positionals[0], Format: format,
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

// folder is the vault the command reads: the one --root names, or the one it is
// run in.
func (args *commandArgs) folder() string { return cmp.Or(args.root, ".") }

// only refuses a flag that is not one of the command's own.
func (args *commandArgs) only(command string, own ...string) error {
	for _, flag := range args.given {
		if !slices.Contains(own, flag) {
			return fmt.Errorf("%s does not accept %s", command, flag)
		}
	}
	return nil
}

// validateCommandArgs refuses the flags and positionals a command does not own.
func validateCommandArgs(command string, args *commandArgs) error {
	if command == "check" {
		return args.only(command, "--root", "--format", "--all", "--deny", "--baseline")
	}
	if err := args.only(command, "--root", "--format"); err != nil {
		return err
	}
	if err := refuseMarkdown(command, args.format); err != nil {
		return err
	}
	switch {
	case command == "coverage" && len(args.positionals) > 0:
		return errors.New("coverage takes no positional arguments")
	case command == "exists" && len(args.positionals) != 1:
		return errors.New("exists takes exactly one name argument")
	case command == "exists":
		return refuseNoName(args.positionals[0])
	default:
		return nil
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
			parsed.all = parsed.all || name == "--all"
			parsed.export = parsed.export || name == "--export"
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
			continue
		}
		parsed.given = append(parsed.given, name)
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

func (args *commandArgs) setFlag(name, value string) error {
	switch name {
	case "--root":
		args.root = value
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

// rulesGuidance follows a refusal for a rules file that could not be used. The
// reason stays out of it, because it would quote the rules.
const rulesGuidance = "  The rules file is at " + schema.ContractRelPath + " and yomihon could not use it.\n" +
	"  The reason is not printed here, since it would quote the rules to a program.\n" +
	"  yomihon serve --root <dir> states it on the page, and logs it at startup.\n"

// commandError says why a command did not run. An error may spell a name from
// the vault, so it is written as one line no terminal acts on.
func commandError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "yomihon: %s\n", egress.Line(err.Error())) //nolint:errcheck // an already-failing command has no second channel for a stderr failure
	if errors.Is(err, egress.ErrUnavailable) && !errors.Is(err, egress.ErrUndeclared) {
		_, _ = fmt.Fprint(stderr, rulesGuidance) //nolint:errcheck // the same already-failing channel
	}
	return 2
}
