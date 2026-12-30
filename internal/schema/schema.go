// Package schema loads the vault's machine-readable contract
// (System/schemas/vault-schema.toml). It is the only package allowed to read
// that contract: nowhere else holds a second copy of an enum, a field list, or
// the role a note type plays.
package schema

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/koopa0/yomihon/internal/vault"
)

const (
	// ContractRelPath is where the contract lives inside the vault.
	ContractRelPath = "System/schemas/vault-schema.toml"

	// conceptType is the note type name yomihon reserves for distilled ideas,
	// spelled once so no face keeps a second copy. It is a name, not a role: a
	// contract that wants the concept sheets and the coverage report declares
	// a type of that name.
	conceptType = "concept"

	// lessonType is the type name a note is read as when no contract names a
	// type with the lesson role, so a note that calls itself a lesson keeps its
	// reading aids in a folder that declared nothing.
	lessonType = "lesson"
)

// Role is what a note type does in the reader, which a contract states beside
// the type. A type with no role is a plain note.
type Role string

const (
	// RoleLesson marks the units a course is made of: each carries a slug.
	RoleLesson Role = "lesson"
	// RoleCourse marks a course: an ordered list of units.
	RoleCourse Role = "course"
	// RoleMap marks an index of notes.
	RoleMap Role = "map"
	// RoleThought marks a reader's own source-linked thoughts.
	RoleThought Role = "thought"
)

// The heading and inline marks a contract that omits the keys is loaded with.
// They are this dialect's gap vocabulary, not a vault's: writing the key
// replaces them, and writing an empty list tracks no mark.
var (
	defaultPlannedGapMarks    = []string{"缺口", "待補", "待寫", "待整理", "待建"}
	defaultPlannedInlineMarks = []string{"待整理", "待建", "下一課"}
)

// DefaultPlannedGapMarks is the heading-mark list a contract that omits
// rules.planned_gap_marks is loaded with, cloned so a caller cannot change
// the loader's own copy.
func DefaultPlannedGapMarks() []string {
	return slices.Clone(defaultPlannedGapMarks)
}

// DefaultPlannedInlineMarks is the inline-mark list a contract that omits
// rules.planned_inline_marks is loaded with, cloned so a caller cannot change
// the loader's own copy.
func DefaultPlannedInlineMarks() []string {
	return slices.Clone(defaultPlannedInlineMarks)
}

// Contract is the validated, immutable vault authority, loaded with
// [LoadReader]. A nil *Contract answers as an ungoverned vault: every method is
// safe to call and returns what a folder that declared nothing declares: no
// vocabulary, no capability.
type Contract struct {
	declared   Definition
	typeByName map[string]int
	// slugPatterns are the types' slug patterns compiled, by type name.
	slugPatterns map[string]*regexp.Regexp
	// provenanceFields are the fields the concept rule names, which that type
	// may carry beside the fields it lists.
	provenanceFields []string
	// requiresFrontmatter is whether frontmatter_optional was written as false,
	// which one left out is not.
	requiresFrontmatter bool

	navigationRoles NavigationRoles
	knowledgeScope  KnowledgeScope
	artifactPolicy  ArtifactPolicy
	privacyPolicy   PrivacyPolicy
	journalDir      JournalDir
}

// Definition is the vocabulary a contract declares, each word in its one
// spelling. The types are in the order they were written and the enums in the
// order of their fields.
type Definition struct {
	Types   []TypeDefinition
	Enums   []EnumDefinition
	Fields  FieldDefinition
	Rules   Rules
	Folders Folders
}

// TypeDefinition is one note type as the contract declares it.
type TypeDefinition struct {
	Name        string   `toml:"-"`
	Role        Role     `toml:"role"`
	Required    []string `toml:"required"`
	Fields      []string `toml:"fields"`
	SlugPattern string   `toml:"slug_pattern"`
}

// EnumDefinition is the vocabulary a contract gives one frontmatter field, or
// the derived domain.
type EnumDefinition struct {
	Field  string
	Values []string
}

// FieldDefinition holds the fields every type may carry and the ones every
// note must carry.
type FieldDefinition struct {
	Common   []string `toml:"common"`
	Required []string `toml:"required"`
}

// Rules holds the structural rules a contract still states beside its types.
type Rules struct {
	ConceptRequiresProvenance []string `toml:"concept_requires_provenance"`
	PlannedGapMarks           []string `toml:"planned_gap_marks"`
	PlannedInlineMarks        []string `toml:"planned_inline_marks"`
}

// Folders are the directories and file names the contract names by what they
// are for. Which of them the contract wrote is not recoverable from here: a
// field left out and a field written empty read the same.
type Folders struct {
	Checked             []string `toml:"checked"`
	Ignored             []string `toml:"ignored"`
	Templates           []string `toml:"templates"`
	Journal             string   `toml:"journal"`
	DomainFrom          []string `toml:"domain_from"`
	SkippedFiles        []string `toml:"skipped_files"`
	FrontmatterOptional bool     `toml:"frontmatter_optional"`
}

type contractFile struct {
	Folders Folders                   `toml:"folders"`
	Enums   map[string][]string       `toml:"enums"`
	Fields  FieldDefinition           `toml:"fields"`
	Types   map[string]TypeDefinition `toml:"types"`
	Rules   Rules                     `toml:"rules"`
	Privacy toml.Primitive            `toml:"privacy"`
}

// ContractAbsent reports whether err from LoadReader means the folder carries no
// contract at all, as distinct from one that exists and could not be read.
// LoadReader says so only when its own lookup finds nothing at the path: a file
// found and gone by the time it is read, as a save by rename leaves for an
// instant, is refused by the reader as a changed entry and is never absent,
// which would withhold nothing from a folder that has rules.
func ContractAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

// LoadReader reads the contract through the same pinned vault capability that
// an agent-facing action uses for note collection and source revalidation.
func LoadReader(ctx context.Context, reader *vault.Reader) (*Contract, error) {
	entry, err := reader.Lookup(ContractRelPath)
	if err != nil {
		return nil, fmt.Errorf("resolve rules file: %w", err)
	}
	return loadEntry(ctx, reader, entry)
}

// LoadForAgents reads the rules file for a command whose output goes to a
// program, and returns the privacy policy that command is bound by. A folder
// known to carry no rules file gets a policy that withholds nothing, and a nil
// contract. Every other failure, a file that is there and cannot be read or one
// that vanished after it was found, returns an error and no policy, because that
// folder may withhold ground this process never learned.
func LoadForAgents(ctx context.Context, reader *vault.Reader) (*Contract, PrivacyPolicy, error) {
	contract, err := LoadReader(ctx, reader)
	switch {
	case err == nil:
		policy := contract.PrivacyPolicy()
		return contract, policy, nil
	case ContractAbsent(err):
		if nearby := rulesFileNearby(ctx, reader); nearby != nil {
			return nil, PrivacyPolicy{}, nearby
		}
		return nil, privacyWithoutRules(), nil
	default:
		return nil, PrivacyPolicy{}, err
	}
}

// maxContractBytes bounds the rules file the decoder is handed, whose cost grows
// with the square of its size when it nests or dots its keys as deep as it can.
// At this bound the worst such file takes a few seconds and a gigabyte, and
// one written for a vault is a few kilobytes: the starter in examples/vault,
// comments and all, is under a third of it.
const maxContractBytes = 16 << 10

var errContractTooLarge = fmt.Errorf("rules file is larger than %d bytes", maxContractBytes)

// The refusals of a contract whose keys cannot be read one way: a key nothing
// reads, and two spellings of one key the decoder would bind to one field.
var (
	errUnknownKeys = errors.New("unknown keys")
	errFoldedKeys  = errors.New("rules file keys differ only by letter case")
)

// ErrRulesFileUnknown is a folder whose surroundings could not be looked at, so
// it is not known to have no rules file. An error wrapping it may name what lies
// inside the folder and stopped the look: every folder on the way to it was
// looked in first and holds no rules file, so nothing withholds that name. What
// lies above the folder is not the reader's vault, and is not named.
var ErrRulesFileUnknown = errors.New("could not tell whether a rules file lies above or inside this folder")

// RulesFileNearbyError is a folder with no rules file of its own that sits inside
// a vault, or holds one.
type RulesFileNearbyError struct {
	// Folder is the folder the rules file governs, as an absolute path. It is the
	// first one met, above the folder or on the way down from it, so no rules file
	// withholds its name.
	Folder string
}

func (e *RulesFileNearbyError) Error() string {
	return "a rules file lies above or inside this folder"
}

// rulesFileNearby looks where the lookup at this folder's own rules path did
// not: above it, where a command started inside a vault's folder is governed by
// the vault's rules, and below it, where a command started above a vault would
// read that vault's withheld folders as ordinary ones. Either is refused whole,
// whatever letter case the rules path is spelled in, since the same files
// synced to a case-insensitive disk are read by it. Both looks are by name in
// the raw listing of each folder, so a rules file behind a symlink, an ignore
// rule or a folder that will not open is found or refused, never missed.
func rulesFileNearby(ctx context.Context, reader *vault.Reader) error {
	above, err := reader.AncestorHolds(ContractRelPath)
	if err != nil {
		return fmt.Errorf("%w, because a folder above it could not be listed", ErrRulesFileUnknown)
	}
	if above != "" {
		return &RulesFileNearbyError{Folder: above}
	}
	below, err := reader.HoldsBelow(ctx, ContractRelPath)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if unlisted, ok := errors.AsType[*fs.PathError](err); ok {
		return fmt.Errorf("%w, because %s could not be listed: %w", ErrRulesFileUnknown, unlisted.Path, unlisted.Err)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRulesFileUnknown, err)
	}
	if below != "" {
		return &RulesFileNearbyError{Folder: below}
	}
	return nil
}

// loadEntry reads and decodes the contract file a lookup has already found.
func loadEntry(ctx context.Context, reader *vault.Reader, entry vault.Entry) (*Contract, error) {
	data, err := reader.ReadPrefix(ctx, entry, maxContractBytes+1)
	if err != nil {
		return nil, fmt.Errorf("read rules file: %w", err)
	}
	source := &policySource{
		reader: reader,
		entry:  entry,
		digest: sha256.Sum256(data),
	}
	contract, err := decodeContract(data, source)
	if err != nil {
		return nil, fmt.Errorf("decode rules file: %w", err)
	}
	return contract, nil
}

func decodeContract(data []byte, source *policySource) (*Contract, error) {
	if len(data) > maxContractBytes {
		return nil, errContractTooLarge
	}
	var decoded contractFile
	tomlMeta, err := toml.Decode(string(data), &decoded)
	if err != nil {
		return nil, err
	}
	if err := validateDistinctKeys(tomlMeta.Keys()); err != nil {
		return nil, err
	}
	// The privacy section is read first, so that what is left undecoded in it is
	// what it does not know.
	privacy := decodePrivacy(&tomlMeta, decoded.Privacy, source)
	if unknown := unknownKeys(&tomlMeta, false); len(unknown) > 0 {
		return nil, fmt.Errorf("%w: %s", errUnknownKeys, formatContractKeys(unknown))
	}

	contract := &Contract{
		declared:            Definition{Fields: decoded.Fields, Rules: decoded.Rules, Folders: decoded.Folders},
		requiresFrontmatter: tomlMeta.IsDefined("folders", "frontmatter_optional") && !decoded.Folders.FrontmatterOptional,
		privacyPolicy:       privacy,
	}
	declared := &contract.declared
	if !tomlMeta.IsDefined("rules", "planned_gap_marks") {
		declared.Rules.PlannedGapMarks = DefaultPlannedGapMarks()
	}
	if !tomlMeta.IsDefined("rules", "planned_inline_marks") {
		declared.Rules.PlannedInlineMarks = DefaultPlannedInlineMarks()
	}
	foldWords(decoded.Enums[FieldType])
	if err := validateUniqueStrings("enums.type", decoded.Enums[FieldType]); err != nil {
		return nil, err
	}
	if err := contract.declareTypes(decoded.Types, decoded.Enums[FieldType], tomlMeta.Keys()); err != nil {
		return nil, err
	}
	contract.declareEnums(decoded.Enums)
	foldDeclaredWords(declared)
	if err := validateContractSemantics(contract); err != nil {
		return nil, err
	}
	if _, hasConcept := contract.typeByName[conceptType]; hasConcept {
		contract.provenanceFields = declared.Rules.ConceptRequiresProvenance
	}

	contract.navigationRoles = deriveNavigationRoles(declared.Types)
	contract.knowledgeScope = deriveKnowledgeScope(declared.Folders.Checked)
	contract.journalDir = deriveJournalDir(declared.Folders.Journal, tomlMeta.IsDefined("folders", "journal"))
	contract.artifactPolicy = deriveArtifactPolicy(declared.Folders.Templates, source)
	return contract, nil
}

// declareTypes lists the contract's note types in the order they were written,
// each under its one spelling. A type is declared by its own [types.<name>]
// table or by a place in enums.type, so a plain type with nothing to say needs
// no table of its own, and the two places name one type however each composes
// the word. Two tables composing one word are refused.
func (c *Contract) declareTypes(tables map[string]TypeDefinition, enumTypes []string, keys []toml.Key) error {
	byName := make(map[string]TypeDefinition, len(tables))
	for raw, table := range tables {
		name := NormalizeWord(raw)
		if name == "" {
			return errors.New("types: empty type name")
		}
		if _, duplicate := byName[name]; duplicate {
			return fmt.Errorf("types: duplicate type %q", name)
		}
		byName[name] = table
	}
	names := slices.Clone(enumTypes)
	for _, key := range keys {
		if len(key) < 2 || key[0] != "types" {
			continue
		}
		if name := NormalizeWord(key[1]); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	c.typeByName = make(map[string]int, len(names))
	c.slugPatterns = make(map[string]*regexp.Regexp)
	for i, name := range names {
		def := byName[name]
		def.Name = name
		c.typeByName[name] = i
		c.declared.Types = append(c.declared.Types, def)
	}
	return nil
}

// declareEnums keeps every vocabulary, sorted by field name so the order a
// note's values are checked in does not depend on map iteration, leaving out
// the type list, which the types themselves carry.
func (c *Contract) declareEnums(enums map[string][]string) {
	for _, field := range slices.Sorted(maps.Keys(enums)) {
		if field != FieldType {
			c.declared.Enums = append(c.declared.Enums, EnumDefinition{Field: field, Values: enums[field]})
		}
	}
}

// foldDeclaredWords folds every enum value, knowledge-layer folder and domain
// root this contract declares to one spelling, as declareTypes folds the type
// names, so a note's own value is the only side left to fold when something
// compares the two. A contract is written in an editor and a note's
// frontmatter is read back off a filesystem, and the two hand over different
// byte strings for the same word; a lookup keyed on the bytes then loses it.
// This runs before the contract is validated, so a contract declaring one word
// twice is refused as the duplicate it is. Case is left alone: two words
// differing only in case are two declarations the contract meant.
func foldDeclaredWords(declared *Definition) {
	for _, enum := range declared.Enums {
		foldWords(enum.Values)
	}
	foldWords(declared.Folders.Checked)
	foldWords(declared.Folders.DomainFrom)
}

func foldWords(words []string) {
	for i, word := range words {
		words[i] = NormalizeWord(word)
	}
}

// decodePrivacy reads the privacy section on its own, so that a fault in it
// closes the policy it states and leaves the rest of the file in force.
func decodePrivacy(metadata *toml.MetaData, section toml.Primitive, source *policySource) PrivacyPolicy {
	if !metadata.IsDefined("privacy") {
		return PrivacyPolicy{state: &privacyPolicyState{claim: Rejected(undeclaredPrivacyDiagnostic), undeclared: true}}
	}
	var declared struct {
		NeverEgressDirs []string `toml:"never_egress_dirs"`
	}
	if err := metadata.PrimitiveDecode(section, &declared); err != nil {
		key := "privacy"
		if metadata.IsDefined("privacy", "never_egress_dirs") {
			key = "privacy.never_egress_dirs"
		}
		return invalidPrivacyPolicy("key %q has incompatible TOML type", key)
	}
	if unknown := unknownKeys(metadata, true); len(unknown) > 0 {
		return invalidPrivacyPolicy("unknown keys %s", formatContractKeys(unknown))
	}
	if !metadata.IsDefined("privacy", "never_egress_dirs") {
		return invalidPrivacyPolicy("missing required key %q", "never_egress_dirs")
	}
	dirs := make([]string, 0, len(declared.NeverEgressDirs))
	for _, original := range declared.NeverEgressDirs {
		normalized, ok := normalizeDeclaredDir(original)
		if !ok {
			return invalidPrivacyPolicy("never_egress_dirs contains %q", original)
		}
		dirs = append(dirs, normalized)
	}
	return PrivacyPolicy{state: &privacyPolicyState{neverEgressDirs: dirs, source: source, claim: heldClaim()}}
}

// unknownKeys are the keys nothing has read, sorted: those of the privacy
// section, which close that policy alone, or all the others, which refuse the
// file.
func unknownKeys(metadata *toml.MetaData, privacy bool) []string {
	var unknown []string
	for _, key := range metadata.Undecoded() {
		if (key[0] == "privacy") == privacy {
			unknown = append(unknown, key.String())
		}
	}
	slices.Sort(unknown)
	return unknown
}

// spelling is one key as a rules file writes it, with the keys below it, each
// under its folded name.
type spelling struct {
	name  string
	below map[string]*spelling
}

// validateDistinctKeys refuses a contract that spells one key two ways. The
// decoder binds a key to a field by its exact name and else by one differing
// only in case, in map order, so of two spellings one is dropped without a word
// and not always the same one.
func validateDistinctKeys(keys []toml.Key) error {
	root := &spelling{below: map[string]*spelling{}}
	for _, key := range keys {
		at := root
		for i, name := range key {
			// The decoder folds the long s to s and the Kelvin sign to k, which
			// lowering alone does not.
			folded := strings.ToLower(strings.ToUpper(name))
			next, seen := at.below[folded]
			if !seen {
				next = &spelling{name: name, below: map[string]*spelling{}}
				at.below[folded] = next
			}
			if next.name != name {
				return fmt.Errorf("%w: %s", errFoldedKeys, formatContractKeys([]string{
					append(slices.Clone(key[:i]), next.name).String(), key[:i+1].String(),
				}))
			}
			at = next
		}
	}
	return nil
}

func formatContractKeys(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = strconv.Quote(key)
	}
	return strings.Join(quoted, ", ")
}

func validateContractSemantics(contract *Contract) error {
	if err := validateEnums(contract); err != nil {
		return err
	}
	if err := validateFieldLists(contract); err != nil {
		return err
	}
	if err := validateRules(contract); err != nil {
		return err
	}
	return validateFolders(&contract.declared.Folders)
}

func validateEnums(contract *Contract) error {
	for _, enum := range contract.declared.Enums {
		name := "enums." + enum.Field
		if enum.Field != FieldDomain && !slices.Contains(Fields(), enum.Field) {
			return fmt.Errorf("%s: %q is not a field yomihon defines or derives", name, enum.Field)
		}
		if err := validateUniqueStrings(name, enum.Values); err != nil {
			return err
		}
	}
	return nil
}

func validateUniqueStrings(name string, values []string) error {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value == "" {
			return fmt.Errorf("%s: empty value", name)
		}
		if _, duplicate := seen[value]; duplicate {
			return fmt.Errorf("%s: duplicate value %q", name, value)
		}
		seen[value] = struct{}{}
	}
	return nil
}

func validateRules(contract *Contract) error {
	rules := &contract.declared.Rules
	if err := validateUniqueStrings("rules.planned_gap_marks", rules.PlannedGapMarks); err != nil {
		return err
	}
	if err := validateUniqueStrings("rules.planned_inline_marks", rules.PlannedInlineMarks); err != nil {
		return err
	}
	if err := validateUniqueStrings("rules.concept_requires_provenance", rules.ConceptRequiresProvenance); err != nil {
		return err
	}
	for _, field := range rules.ConceptRequiresProvenance {
		if shutProvenanceNames(field) {
			return fmt.Errorf("rules.concept_requires_provenance: %q is a field yomihon builds in or derives", field)
		}
	}
	if _, hasConcept := contract.typeByName[conceptType]; hasConcept && len(rules.ConceptRequiresProvenance) == 0 {
		return errors.New(`rules.concept_requires_provenance must not be empty when the types include "concept"`)
	}
	return nil
}

func validateFolders(folders *Folders) error {
	if err := validateDomainRoots(folders.DomainFrom); err != nil {
		return err
	}
	if err := validateUniqueStrings("folders.checked", folders.Checked); err != nil {
		return err
	}
	for _, dir := range folders.Checked {
		if !validName(dir) {
			return fmt.Errorf("folders.checked: unsafe top-level component %q", dir)
		}
	}

	if err := validateUniqueStrings("folders.skipped_files", folders.SkippedFiles); err != nil {
		return err
	}
	for _, basename := range folders.SkippedFiles {
		if !validName(basename) {
			return fmt.Errorf("folders.skipped_files: invalid basename %q", basename)
		}
	}

	if err := validateUniqueStrings("folders.ignored", folders.Ignored); err != nil {
		return err
	}
	for _, pattern := range folders.Ignored {
		if fault := vault.ValidExcludePattern(pattern); fault != "" {
			return fmt.Errorf("folders.ignored: pattern %q %s", pattern, fault)
		}
	}
	return nil
}

func validateDomainRoots(roots []string) error {
	if err := validateUniqueStrings("folders.domain_from", roots); err != nil {
		return err
	}
	for i, dir := range roots {
		if !validDomainRoot(dir) {
			return fmt.Errorf("folders.domain_from: unsafe relative directory path %q", dir)
		}
		for _, previous := range roots[:i] {
			if pathHasFoldedPrefix(dir, previous) || pathHasFoldedPrefix(previous, dir) {
				return fmt.Errorf("folders.domain_from: overlapping roots %q and %q", previous, dir)
			}
		}
	}
	return nil
}

func validDomainRoot(value string) bool {
	if filepath.IsAbs(value) {
		return false
	}
	for component := range strings.SplitSeq(value, "/") {
		if !validName(component) {
			return false
		}
	}
	return true
}

// DomainFolder returns the first directory after a matching declared root.
// Roots must be validated vault-relative directory paths with no overlap under
// [SameDirName], as a loaded contract's are. relPath is a vault-relative file
// path, composed and compared one whole component at a time the way every
// other directory scope reads one, and the folder comes back composed. A file
// directly under a root, or outside every root, has no domain folder.
func DomainFolder(roots []string, relPath string) (string, bool) {
	parts := strings.Split(vault.NormalizeNFC(relPath), "/")
	for _, root := range roots {
		dirs := strings.Split(root, "/")
		if len(parts) >= len(dirs)+2 && sameDirs(parts[:len(dirs)], dirs) {
			return parts[len(dirs)], true
		}
	}
	return "", false
}

// validName reports whether value names one entry of a directory: a folder
// the contract declares by its top-level name, one component of a domain root,
// or a file name the scan skips. Without a separator it can be absolute on no
// platform.
func validName(value string) bool {
	return value != "" &&
		value != "." &&
		value != ".." &&
		!strings.ContainsRune(value, 0) &&
		!strings.ContainsAny(value, `/\`)
}

// Definition is the vocabulary the contract declares, empty for a vault no
// contract governs. Its slices are the contract's own and are only read.
func (c *Contract) Definition() Definition {
	if c == nil {
		return Definition{}
	}
	return c.declared
}

// PlannedMarks returns detached copies of the heading and inline marks this
// contract uses to decide which broken links are tracked forward-references.
// A vault no contract governs returns nil lists: it declared no marks. A
// loaded contract that omitted the keys is filled with today's dialect
// defaults by the loader, and those are what this returns.
func (c *Contract) PlannedMarks() (heading, inline []string) {
	if c == nil {
		return nil, nil
	}
	return slices.Clone(c.declared.Rules.PlannedGapMarks),
		slices.Clone(c.declared.Rules.PlannedInlineMarks)
}

// ConceptType returns the note type a vault files as its distilled ideas, and
// whether this contract declares it at all. The name comes back either way, so
// a caller can say which type it looked for.
func (c *Contract) ConceptType() (name string, declared bool) {
	if c == nil {
		return conceptType, false
	}
	_, declared = c.typeByName[conceptType]
	return conceptType, declared
}

// LessonType returns the note type a vault files its course members as, and
// whether this contract declares it at all: the type that holds the lesson
// role. Without one the name comes back as the one a note calls itself by, so
// a caller can say which type it looked for.
func (c *Contract) LessonType() (name string, declared bool) {
	if c == nil {
		return lessonType, false
	}
	for _, def := range c.declared.Types {
		if def.Role == RoleLesson {
			return def.Name, true
		}
	}
	return lessonType, false
}

// RequiresFrontmatter reports whether this vault treats a note carrying no
// frontmatter block as a fault. Only a contract that wrote
// folders.frontmatter_optional down and set it against legality asks for that;
// silence is not a prohibition.
func (c *Contract) RequiresFrontmatter() bool {
	if c == nil {
		return false
	}
	return c.requiresFrontmatter
}

// NavigationRoles returns the contract-derived navigation role capability. A
// nil contract answers with the built-in roles, so a folder with no rules file
// is read as courses, units and indexes by the names notes call themselves.
// Nil is also what a rules file that could not be read leaves behind; that case
// is closed before this is asked, by Capabilities.
func (c *Contract) NavigationRoles() NavigationRoles {
	if c == nil {
		return builtInNavigationRoles()
	}
	return c.navigationRoles
}

// KnowledgeScope returns the top-level directories this vault calls its
// knowledge layer.
func (c *Contract) KnowledgeScope() KnowledgeScope {
	if c == nil {
		return KnowledgeScope{}
	}
	return c.knowledgeScope
}

// SkipsBasename reports whether relPath's final segment is one of the
// filenames this vault's scan skips. The path is vault-relative and
// slash-form. An ungoverned vault skips none.
func (c *Contract) SkipsBasename(relPath string) bool {
	if c == nil || relPath == "" {
		return false
	}
	base := relPath
	if _, after, found := strings.CutLast(relPath, "/"); found {
		base = after
	}
	return slices.Contains(c.declared.Folders.SkippedFiles, base)
}

// ScanBoundary returns the directories this vault's scan keeps out, as the
// scan reads them. An ungoverned vault, or one that declares none, excludes
// nothing beyond the dot-prefixed names every scan skips.
func (c *Contract) ScanBoundary() vault.Boundary {
	if c == nil {
		return vault.Boundary{}
	}
	return vault.NewBoundary(c.declared.Folders.Ignored)
}

// ArtifactPolicy returns the contract-derived artifact policy capability. A nil
// contract declares no templates, so every readable note is an instance; as
// with NavigationRoles, a rules file that could not be read is closed before
// this is asked.
func (c *Contract) ArtifactPolicy() ArtifactPolicy {
	if c == nil {
		return noRulesArtifactPolicy()
	}
	return c.artifactPolicy
}

// JournalDir returns the contract-derived journal directory capability.
func (c *Contract) JournalDir() JournalDir {
	if c == nil {
		return JournalDir{}
	}
	return c.journalDir
}

// PrivacyPolicy returns the contract-derived fail-closed egress capability.
func (c *Contract) PrivacyPolicy() PrivacyPolicy {
	if c == nil {
		return PrivacyPolicy{}
	}
	return c.privacyPolicy
}

// NormalizeWord is the one spelling rule for a word a contract declares —
// a type, any enum value. Every comparison against a declared word goes
// through it: the contract's own values once as they are loaded, and a note's
// value as it is judged. A word arrives decomposed from the filesystem and
// composed from an editor and the search index, so the bytes are folded before
// anything compares them. Case is deliberately not folded — two words
// differing only in case are two declarations the contract meant.
func NormalizeWord(s string) string {
	return vault.NormalizeNFC(s)
}
