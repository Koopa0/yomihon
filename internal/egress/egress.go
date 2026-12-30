// Package egress is the one place the rules file's privacy half is read for an
// output that leaves this process, and the only way such an output gets out.
//
// Every agent-facing command (check, coverage, exists, marks) opens a Gate
// before it reads a note, asks it before it says a path or a title, has it
// mask the links in a body it prints, and seals what it assembled through it.
// What the rules file's [privacy] section withholds reaches none of them, and
// that is a property of this package rather than of each command remembering
// it: a payload can only be written once the gate has looked at the rules file
// again, and the archlock walk holds every caller to the same extractor and the
// same writer.
package egress

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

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

// ErrRulesFileUnknown reports a folder whose surroundings could not be looked at
// to see whether a rules file governs it. It names no path.
var ErrRulesFileUnknown = errors.New("yomihon could not tell whether a rules file lies above or inside this folder, because a folder could not be listed")

// NoRulesFile is what a command says, at the top of what it prints for a
// person, about a folder that has no rules file. It is not a refusal: a folder
// that declared nothing withholds nothing, and the commands read it as they read
// any other.
const NoRulesFile = "No rules file in this folder: nothing is withheld."

// Link is one link a piece of text writes: the name or path it addresses, and
// the bytes it occupies, an embed's "!" and the display text included. Start and
// End are byte offsets into the text it was read from.
type Link struct {
	Target     string
	Start, End int
}

// Targets is the name or path each of links addresses, in order.
func Targets(links []Link) []string {
	targets := make([]string, len(links))
	for i, link := range links {
		targets[i] = link.Target
	}
	return targets
}

// LinkTargets reads the links a piece of text writes, in every syntax a page
// renders as a link, with where each sits. It is a named type, and not a bare
// function at the call site, so that what Open is handed says what it has to
// be: an extractor that reads fewer links than the page does lets a withheld
// name through. The archlock walk holds every production caller to the judge's.
type LinkTargets func(text string) []Link

// Gate is the privacy authority one agent-facing output is made under: the
// rules file as it stood when the command began, and the means to ask it again.
type Gate struct {
	// root is the folder the command was asked about.
	root    string
	rules   *schema.Contract
	privacy schema.PrivacyPolicy
	links   LinkTargets
	// withheld is the declared directories, read once so that matching a title
	// does not copy the list for each one.
	withheld []string
}

// Open reads the rules file for reader and looks at it for the first time. A
// folder with no rules file gets a gate that withholds nothing, once it has been
// looked at above and inside; every other way a rules file can be missing or
// unusable is a refusal, because that folder may withhold ground this process
// never learned. links is what Spells and Body read links out of text with.
func Open(ctx context.Context, reader *vault.Reader, links LinkTargets) (*Gate, error) {
	if links == nil {
		panic("egress: Open needs the link extractor")
	}
	rules, privacy, err := schema.LoadForAgents(ctx, reader)
	near, found := errors.AsType[*schema.RulesFileNearbyError](err)
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// A stopped command is not a fault in the rules file, and a reader who
		// interrupted it is owed their own words rather than the privacy
		// refusal.
		return nil, err
	case found:
		return nil, rulesNearby(reader.Name(), near.Folder)
	case errors.Is(err, schema.ErrRulesFileUnknown):
		return nil, ErrRulesFileUnknown
	case err != nil:
		// The decoder's own words are deliberately dropped. A parse failure
		// names keys from the rules file, and this face exists to hand its
		// output to an agent, so explaining the fault here would send vault
		// content out under exactly the policy that is missing. The operator
		// reads the cause where reading is the point: the server states it on
		// the page and logs it at startup.
		return nil, ErrUnavailable
	}
	gate := &Gate{root: reader.Name(), rules: rules, privacy: privacy, links: links, withheld: privacy.WithheldDirs()}
	if err := gate.Check(); err != nil {
		return nil, err
	}
	return gate, nil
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
// rules file as it stands now. The look is made through a Reader of its own: in a
// folder with no rules file it watches every folder it enters, and a watch left
// on the Reader a server reads with would be paid for by every scan after it.
func Allowing(ctx context.Context, reader *vault.Reader) func(rel string) bool {
	refuse := func(string) bool { return false }
	own, err := vault.Open(reader.Name())
	if err != nil {
		return refuse
	}
	_, privacy, err := schema.LoadForAgents(ctx, own)
	if errors.Join(err, own.Close()) != nil {
		return refuse
	}
	return privacy.EgressAllowed
}

// Offered reports whether a page may draw a control that hands out rel, from the
// policy the page was built under and without a look at the disk. It says what to
// draw and not what to send: the route that answers the control asks Allowed.
func Offered(privacy schema.PrivacyPolicy, governed bool, rel string) bool {
	return !governed || privacy.EgressAllowed(rel)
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
// this gate was opened on. It is what Seal asks after an output exists, and
// what a run that fails asks before it says what failed.
func (g *Gate) Check() error {
	privacy := g.privacy.ValidateSource()
	switch {
	case privacy.RulesFileNearby() != "":
		return rulesNearby(g.root, privacy.RulesFileNearby())
	case privacy.Available():
		return nil
	case privacy.Undeclared():
		return ErrUndeclared
	default:
		return ErrUnavailable
	}
}
