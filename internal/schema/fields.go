package schema

import (
	"fmt"
	"regexp"
	"slices"
)

// The frontmatter fields yomihon defines for a note. The list is closed: an
// author who follows yomihon's rules writes these and nothing else, and a key
// outside it is reported. title and domain are not among them because they are
// derived, the title from the note's first heading or its file name and the domain from the
// folder it sits in.
const (
	FieldType          = "type"
	FieldAliases       = "aliases"
	FieldBasedOn       = "based_on"
	FieldLang          = "lang"
	FieldCreated       = "created"
	FieldSlug          = "slug"
	FieldLevel         = "level"
	FieldPrerequisites = "prerequisites"
	FieldVerifiedOn    = "verified_on"
	FieldVerifiedWith  = "verified_with"
)

// FieldDomain names the derived domain: a contract may state an enum for it
// and a search may filter on it. It is not a frontmatter field: a note that
// writes it is reported like any other unknown key.
const FieldDomain = "domain"

// fieldTitle names the other derived value. A contract may state no enum for
// it and list it nowhere; it is read from the note's first heading.
const fieldTitle = "title"

// definedFields is the vocabulary a contract chooses from: DraftField, which
// is built in, and the fields above.
var definedFields = []string{
	FieldType, FieldAliases, DraftField, FieldBasedOn, FieldLang, FieldCreated,
	FieldSlug, FieldLevel, FieldPrerequisites, FieldVerifiedOn, FieldVerifiedWith,
}

// obsidianReserved are the property names Obsidian itself owns. A note may
// carry them anywhere; yomihon neither lists them in a contract nor judges them.
var obsidianReserved = []string{"tags", "aliases", "cssclasses"}

// builtInFields are the keys every note may carry whether or not a contract
// lists them: the note's type, the draft flag the product itself defines, and
// the names Obsidian reserves.
var builtInFields = append([]string{FieldType, DraftField}, obsidianReserved...)

// shutProvenanceNames reports whether the concept provenance list may not name
// field: it is built in or derived, so a concept would be let write a derived
// name with no finding.
func shutProvenanceNames(field string) bool {
	return slices.Contains(builtInFields, field) || field == FieldDomain || field == fieldTitle
}

// Fields returns the frontmatter fields yomihon defines, in the order the
// documentation names them. The slice is the caller's own.
func Fields() []string {
	return slices.Clone(definedFields)
}

// FieldStanding says how one frontmatter key stands against the type of the
// note that wrote it.
type FieldStanding int

const (
	// FieldUnknown is a key no part of the contract lets this note carry.
	FieldUnknown FieldStanding = iota
	// FieldAllowed is a key the note's type, or every type, lets it carry.
	FieldAllowed
	// FieldTypeDependent is a key some type lists and this note's type is not
	// one of the declared ones, so it cannot be judged until the type is.
	FieldTypeDependent
)

// FieldStanding reports whether a note of noteType may carry key. noteType is
// the note's own type word as written, empty for a note with none.
func (c *Contract) FieldStanding(noteType, key string) FieldStanding {
	if c == nil {
		return FieldUnknown
	}
	if slices.Contains(builtInFields, key) || slices.Contains(c.declared.Fields.Common, key) {
		return FieldAllowed
	}
	index, declared := c.typeByName[NormalizeWord(noteType)]
	if declared {
		def := &c.declared.Types[index]
		if slices.Contains(def.Fields, key) || c.provenanceAdmits(def.Name, key) {
			return FieldAllowed
		}
		return FieldUnknown
	}
	if noteType == "" {
		return FieldUnknown
	}
	for i := range c.declared.Types {
		if slices.Contains(c.declared.Types[i].Fields, key) || c.provenanceAdmits(c.declared.Types[i].Name, key) {
			return FieldTypeDependent
		}
	}
	return FieldUnknown
}

// provenanceAdmits reports whether key is a field the concept rule names, which
// the concept type may carry beside the fields it lists.
func (c *Contract) provenanceAdmits(typeName, key string) bool {
	return typeName == conceptType && slices.Contains(c.provenanceFields, key)
}

// RequiredFields returns the fields every note of noteType must carry: those
// every note must, then those the type adds. The slice is the caller's own.
func (c *Contract) RequiredFields(noteType string) []string {
	if c == nil {
		return nil
	}
	out := slices.Clone(c.declared.Fields.Required)
	if index, ok := c.typeByName[NormalizeWord(noteType)]; ok {
		for _, field := range c.declared.Types[index].Required {
			if !slices.Contains(out, field) {
				out = append(out, field)
			}
		}
	}
	return out
}

// SlugPattern returns the pattern a note of noteType must write its slug to,
// and false where the type states none. The expression is shared and safe for
// concurrent use.
func (c *Contract) SlugPattern(noteType string) (*regexp.Regexp, bool) {
	if c == nil {
		return nil, false
	}
	pattern, ok := c.slugPatterns[NormalizeWord(noteType)]
	return pattern, ok
}

func validateFieldLists(contract *Contract) error {
	if err := checkFieldNames("fields.common", contract.declared.Fields.Common, nil); err != nil {
		return err
	}
	if err := validateUniqueStrings("fields.required", contract.declared.Fields.Required); err != nil {
		return err
	}
	allowedEverywhere := slices.Concat(builtInFields, contract.declared.Fields.Common)
	for _, field := range contract.declared.Fields.Required {
		if !slices.Contains(allowedEverywhere, field) {
			return fmt.Errorf("fields.required: %q is not listed in fields.common", field)
		}
	}
	_, hasConcept := contract.typeByName[conceptType]
	for i := range contract.declared.Types {
		var extra []string
		if hasConcept && contract.declared.Types[i].Name == conceptType {
			extra = contract.declared.Rules.ConceptRequiresProvenance
		}
		if err := validateTypeFields(contract, &contract.declared.Types[i], allowedEverywhere, extra); err != nil {
			return err
		}
	}
	return nil
}

// checkFieldNames refuses a list that names a field yomihon does not define,
// and one that names a field twice. extra holds the names the contract's own
// rules declare for this list's type.
func checkFieldNames(name string, values, extra []string) error {
	if err := validateUniqueStrings(name, values); err != nil {
		return err
	}
	for _, value := range values {
		defined := slices.Contains(definedFields, value) || slices.Contains(obsidianReserved, value)
		if !defined && !slices.Contains(extra, value) {
			return fmt.Errorf("%s: %q is not a field yomihon defines (the fields are %s; title and domain are derived)",
				name, value, formatContractKeys(definedFields))
		}
	}
	return nil
}

// validateTypeFields holds one type's own lists to the closed field list and
// to what its role needs, and compiles its slug pattern. provenance is the
// fields the concept rule names, which that type carries beside its own.
func validateTypeFields(contract *Contract, def *TypeDefinition, allowedEverywhere, provenance []string) error {
	name := "types." + def.Name
	if err := checkFieldNames(name+".fields", def.Fields, provenance); err != nil {
		return err
	}
	if err := validateUniqueStrings(name+".required", def.Required); err != nil {
		return err
	}
	allowed := slices.Concat(allowedEverywhere, def.Fields, provenance)
	for _, field := range def.Required {
		if !slices.Contains(allowed, field) {
			return fmt.Errorf("%s.required: %q is not listed in %s.fields", name, field, name)
		}
	}
	if def.Role == RoleLesson && !slices.Contains(allowed, FieldSlug) {
		return fmt.Errorf("%s: the lesson role needs slug in %s.fields", name, name)
	}
	if def.Role == RoleThought && !slices.Contains(allowed, FieldBasedOn) {
		return fmt.Errorf("%s: the thought role needs based_on in %s.fields", name, name)
	}
	return contract.compileSlugPattern(def, allowed)
}

func (c *Contract) compileSlugPattern(def *TypeDefinition, allowed []string) error {
	if def.SlugPattern == "" {
		return nil
	}
	if !slices.Contains(allowed, FieldSlug) {
		return fmt.Errorf("types.%s.slug_pattern: the type does not list slug in fields", def.Name)
	}
	pattern, err := regexp.Compile(def.SlugPattern)
	if err != nil {
		return fmt.Errorf("types.%s.slug_pattern: invalid regular expression: %w", def.Name, err)
	}
	c.slugPatterns[def.Name] = pattern
	return nil
}
