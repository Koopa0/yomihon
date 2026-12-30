// Package egress is the one place the rules file's privacy half is read for an
// output that leaves this process, and the only way such an output gets out.
//
// Every agent-facing command (check, coverage, exists, marks) opens a Gate
// before it reads a note, asks it before it says a path or a title, and seals
// what it assembled through it. What the rules file's [privacy] section
// withholds reaches none of them, and that is a property of this package rather
// than of each command remembering it: a payload can only be written once the
// gate has looked at the rules file again, and the archlock walk holds every
// caller to the same extractor and the same writer.
package egress

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// ErrUnavailable reports a rules file that exists and could not be honoured.
// The reason is deliberately not carried: a decoder's account of an existing
// rules file's keys would quote vault content back out under exactly the
// policy that is missing. The paragraph a person is owed is the binary's.
var ErrUnavailable = errors.New("privacy authority unavailable; agent-facing output disabled")

// ErrUndeclared is the refusal for a rules file that exists and leaves the
// [privacy] section out. It is a case of ErrUnavailable, and the one that says
// its reason and its repair: the section is missing, so neither quotes anything
// the vault wrote.
var ErrUndeclared error = undeclared{}

type undeclared struct{}

func (undeclared) Error() string {
	return "the rules file declares no privacy policy, so nothing is given to a program to read; add a [privacy] table with never_egress_dirs = [] to " +
		schema.ContractRelPath + ", naming in that list any directory whose notes must never leave this machine"
}

func (undeclared) Is(target error) bool { return target == ErrUnavailable }

// ErrRulesFileNearby reports a folder with no rules file of its own that sits
// inside a vault or holds one. What that rules file withholds is not known to
// this run, so nothing is read. The refusal a command gives is a case of it that
// says which folder the vault is: that name is not one its rules can withhold,
// and it is the word the person has to type.
var ErrRulesFileNearby = errors.New("a rules file lies above or inside this folder")

type nearby struct{ sentence string }

func (e nearby) Error() string { return e.sentence }

func (nearby) Is(target error) bool { return target == ErrRulesFileNearby }

// rulesNearby is the refusal of root, whose rules are those of the vault at folder.
func rulesNearby(root, folder string) error {
	const repair = "run yomihon from that folder, or pass it as --root"
	switch rel, err := filepath.Rel(root, folder); {
	case err == nil && rel == ".":
		// Found where this folder's own rules file goes, and not read as one: a
		// different letter case, or something other than a file on the way to it.
		return nearby{"this folder's rules file could not be used; it has to be an ordinary file at " + schema.ContractRelPath + ", in that letter case"}
	case err == nil && filepath.IsLocal(rel):
		return nearby{fmt.Sprintf("this folder holds the vault at %q, which has rules of its own; %s", folder, repair)}
	default:
		return nearby{fmt.Sprintf("this folder is inside the vault at %q, whose rules govern it; %s", folder, repair)}
	}
}

// NoRulesFile is what a command says, at the top of what it prints for a
// person, about a folder that has no rules file. It is not a refusal: a folder
// that declared nothing withholds nothing, and the commands read it as they read
// any other.
const NoRulesFile = "No rules file in this folder: nothing is withheld."

// Gate is the privacy authority one agent-facing output is made under: the
// rules file as it stood when the command began, and the means to ask it again.
type Gate struct {
	rules   *schema.Contract
	privacy schema.PrivacyPolicy
	links   func(text string) []string
	// withheld is the declared directories, read once so that matching a title
	// does not copy the list for each one.
	withheld []string
	// again reads the rules file anew, for a folder that had none to compare.
	again func() (*schema.Contract, schema.PrivacyPolicy, error)
}

// Open reads the rules file for reader. links reads the names a text's wikilinks
// address, as the check reads them; it is handed in because the check itself
// opens a gate, and the archlock walk holds every caller to judge.LinkTargets.
func Open(ctx context.Context, reader *vault.Reader, links func(text string) []string) (*Gate, error) {
	load := func() (*schema.Contract, schema.PrivacyPolicy, error) { return load(ctx, reader) }
	rules, privacy, err := load()
	if err != nil {
		return nil, err
	}
	return &Gate{rules: rules, privacy: privacy, links: links, withheld: privacy.WithheldDirs(), again: load}, nil
}

// load reads the rules file for reader. A folder with none gets a policy that
// withholds nothing, once it has been looked at above and inside; every other
// way a rules file can be missing or unusable is a refusal, because that folder
// may withhold ground this process never learned.
func load(ctx context.Context, reader *vault.Reader) (*schema.Contract, schema.PrivacyPolicy, error) {
	rules, privacy, err := schema.LoadForAgents(ctx, reader)
	near, found := errors.AsType[*schema.RulesFileNearbyError](err)
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// A stopped command is not a fault in the rules file, and a reader who
		// interrupted it is owed their own words rather than the privacy
		// refusal.
	case found:
		err = rulesNearby(reader.Name(), near.Folder)
	case errors.Is(err, schema.ErrRulesFileUnknown):
		// What it names is known to be withheld by nothing, which
		// schema.ErrRulesFileUnknown says why.
	case err != nil:
		// The decoder's own words are deliberately dropped. A parse failure
		// names keys from the rules file, and this face exists to hand its
		// output to an agent, so explaining the fault here would send vault
		// content out under exactly the policy that is missing. The operator
		// reads the cause where reading is the point: the server states it on
		// the page and logs it at startup.
		err = ErrUnavailable
	case privacy.Undeclared():
		err = ErrUndeclared
	case !privacy.Available():
		err = ErrUnavailable
	}
	if err != nil {
		return nil, schema.PrivacyPolicy{}, err
	}
	return rules, privacy, nil
}

// Allowed reports whether the rules file of the folder reader reads lets rel be
// said in a place a program reads, for a caller that has no output of its own to
// seal. A folder with no rules file withholds nothing; one whose rules file
// cannot be honoured, or that sits inside or above another's, answers no, as
// Open refuses it, because it may withhold ground this process never learned.
func Allowed(ctx context.Context, reader *vault.Reader, rel string) bool {
	return Allowing(ctx, reader)(rel)
}

// Allowing is Allowed for a caller with several notes to ask about, all under the
// rules file as it stands now.
func Allowing(ctx context.Context, reader *vault.Reader) func(rel string) bool {
	_, privacy, err := load(ctx, reader)
	if err != nil {
		return func(string) bool { return false }
	}
	return privacy.EgressAllowed
}

// Offered reports whether a page may draw a control that hands out rel, from the
// policy the page was built under and without a look at the disk. It says what to
// draw and not what to send: the route that answers the control asks Allowed.
func Offered(privacy schema.PrivacyPolicy, governed bool, rel string) bool {
	return !governed || privacy.EgressAllowed(rel)
}

// Missing returns the withheld folders that the vault, asked by present, does
// not have. The real folder behind a misspelt name is withheld from nobody.
func Missing(privacy schema.PrivacyPolicy, present func(dir string) bool) []string {
	return slices.DeleteFunc(privacy.WithheldDirs(), present)
}

// Rules is the rules file's other half, read in the same load: the scan
// boundary, the roles and the governance a command needs besides the privacy
// declaration. It is nil for a folder with no rules file, which its own
// accessors answer for.
func (g *Gate) Rules() *schema.Contract {
	return g.rules
}

// Allows reports whether rel may be said in an output: it is a valid
// vault-relative path outside every withheld directory. Permission is positive
// authority, so an unavailable gate allows nothing.
func (g *Gate) Allows(rel string) bool {
	return g.privacy.EgressAllowed(rel)
}

// WithoutRules reports whether this folder carries no rules file, which every
// output for a person says first.
func (g *Gate) WithoutRules() bool {
	return g.privacy.WithoutRules()
}

// Check looks at the rules file again and refuses if it is no longer the one
// this gate was opened on, or if a folder that had none has one now, or is found
// inside a vault or above one. It is what Seal asks after an output exists, and
// what a run that fails asks before it says what failed.
func (g *Gate) Check() error {
	if g.WithoutRules() {
		rules, _, err := g.again()
		if err == nil && rules != nil {
			err = ErrUnavailable
		}
		return err
	}
	if !g.privacy.ValidateSource().Available() {
		return ErrUnavailable
	}
	return nil
}
