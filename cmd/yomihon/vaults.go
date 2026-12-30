package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/vaults"
	"github.com/koopa0/yomihon/internal/vault"
)

// vaultsCommand lists the vaults the reader has opened, and removes one. Adding
// one is `yomihon <dir>`: a folder joins the list by being read, and nothing
// else makes yomihon read a path.
const vaultsCommand = "vaults"

const removeVerb = "remove"

// stillServed is said after a removal while a yomihon is running: a vault it
// serves is served until it ends. It may not serve this one, whose port was taken
// or whose folder it refused, which is a reason to remove a vault.
const stillServed = "a yomihon is running; if it serves this vault, it goes on until you stop it"

// vaultsLine is one vault as the command prints it as JSON.
type vaultsLine struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Address string `json:"address"`
}

// runVaults is the command. It works with or without a running yomihon, since
// both read the same list.
func runVaults(args []string, cfg config, stdout, stderr io.Writer, stdoutIsTerminal bool) int {
	parsed, err := parseCommandArgs(args)
	if err != nil {
		return commandError(stderr, err)
	}
	removing := len(parsed.positionals) > 0 && parsed.positionals[0] == removeVerb
	if removing {
		parsed.positionals = parsed.positionals[1:]
	}
	if err = checkVaultsArgs(&parsed, removing); err != nil {
		return commandError(stderr, err)
	}
	format := resolveFormat(parsed.format, stdoutIsTerminal)
	if cfg.configDir.IsZero() {
		return commandError(stderr, fmt.Errorf("no configuration directory, so no list of vaults is kept: %s", cfg.noConfigDir))
	}
	store, err := vaults.Open(cfg.configDir, nil, func(line string) {
		_, _ = fmt.Fprintln(stderr, egress.Line(line)) //nolint:errcheck // a line about the list that cannot be written has nowhere else to go
	})
	if err != nil {
		return commandError(stderr, fmt.Errorf("open the list of vaults: %w", err))
	}
	if removing {
		return removeVault(store, parsed.positionals[0], format, stdout, stderr)
	}
	return listVaults(store, format, stdout, stderr)
}

func checkVaultsArgs(parsed *commandArgs, removing bool) error {
	if err := parsed.only(vaultsCommand, "--format"); err != nil {
		return err
	}
	switch {
	case removing && len(parsed.positionals) != 1:
		return errors.New("usage: yomihon vaults remove [--format json|human] <name|path>")
	case !removing && len(parsed.positionals) > 0:
		return errors.New("usage: yomihon vaults [--format json|human]")
	}
	return refuseMarkdown(vaultsCommand, parsed.format)
}

func listVaults(store *vaults.Store, format judge.Format, stdout, stderr io.Writer) int {
	list, err := store.List()
	if err != nil {
		return commandError(stderr, fmt.Errorf("read the list of vaults: %w", err))
	}
	lines := make([]vaultsLine, 0, len(list))
	for i := range list {
		lines = append(lines, lineOf(&list[i]))
	}
	if format == judge.FormatJSON {
		return printJSON(lines, stdout, stderr)
	}
	if len(lines) == 0 {
		if _, err = fmt.Fprintln(stdout, "No vaults yet. Read a folder to add it: yomihon <dir>"); err != nil {
			return commandError(stderr, fmt.Errorf("write output: %w", err))
		}
		return 0
	}
	table := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	for i := range lines {
		if _, err = fmt.Fprintf(table, "%s\t%s\t%s\n", egress.Line(lines[i].Name), egress.Line(vault.Tilde(lines[i].Path)), lines[i].Address); err != nil {
			return commandError(stderr, fmt.Errorf("write output: %w", err))
		}
	}
	if err = table.Flush(); err != nil {
		return commandError(stderr, fmt.Errorf("write output: %w", err))
	}
	return 0
}

func printJSON(value any, stdout, stderr io.Writer) int {
	if err := json.NewEncoder(stdout).Encode(value); err != nil {
		return commandError(stderr, fmt.Errorf("write output: %w", err))
	}
	return 0
}

// removeVault takes one vault out of the list and answers with it. Only the list
// entry goes: its marks stay where they are, and are there when the folder is
// read again.
func removeVault(store *vaults.Store, which string, format judge.Format, stdout, stderr io.Writer) int {
	list, err := store.List()
	if err != nil {
		return commandError(stderr, fmt.Errorf("read the list of vaults: %w", err))
	}
	chosen, err := pickVault(list, which)
	if err != nil {
		return commandError(stderr, err)
	}
	if err = store.Remove(chosen.ID); err != nil {
		return commandError(stderr, fmt.Errorf("remove the vault: %w", err))
	}
	if _, running := store.Running(); running {
		_, _ = fmt.Fprintf(stderr, "yomihon: %s\n", stillServed) //nolint:errcheck // the vault is removed; a failing stderr has no second channel
	}
	if format == judge.FormatJSON {
		return printJSON(lineOf(&chosen), stdout, stderr)
	}
	if _, err = fmt.Fprintf(stdout, "removed %s  %s\n", egress.Line(chosen.Name), egress.Line(vault.Tilde(chosen.Path))); err != nil {
		return commandError(stderr, fmt.Errorf("write output: %w", err))
	}
	return 0
}

// pickVault finds the vault a reader means by a name or a path. A folder that
// exists is spelled the way the list spells it before it is compared, so a
// relative path or one through a link finds its vault; a name that two vaults
// share is refused, since the path tells them apart.
func pickVault(list []vaults.Entry, which string) (vaults.Entry, error) {
	byPath := ""
	if _, resolved, err := vault.ResolveRoot(which); err == nil {
		byPath = resolved
	}
	var found []vaults.Entry
	for i := range list {
		if list[i].Path == which || (byPath != "" && list[i].ID == confdir.VaultID(byPath)) {
			return list[i], nil
		}
		if list[i].Name == which {
			found = append(found, list[i])
		}
	}
	switch len(found) {
	case 0:
		return vaults.Entry{}, fmt.Errorf("no vault in the list is called or is at %q", which)
	case 1:
		return found[0], nil
	default:
		paths := make([]string, 0, len(found))
		for i := range found {
			paths = append(paths, found[i].Path)
		}
		slices.Sort(paths)
		return vaults.Entry{}, fmt.Errorf("%d vaults are called %q; give the path of one: %s", len(found), which, strings.Join(paths, ", "))
	}
}

func lineOf(e *vaults.Entry) vaultsLine {
	return vaultsLine{Name: e.Name, Path: e.Path, Address: addressOf(e.Port)}
}

func addressOf(port int) string {
	return fmt.Sprintf("http://127.0.0.1:%d/", port)
}
