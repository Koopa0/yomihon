package snapshot

import (
	"slices"

	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// NotesOfType returns captured readable notes of one declared type, including
// notes outside the knowledge layer but never a declared non-instance, such as
// a template: where which notes are templates cannot be told, it returns none.
// It grants no role meaning; the caller supplies the type obtained from its
// rules authority.
func (g *Generation) NotesOfType(noteType string) []Reading {
	policy := g.ArtifactPolicy()
	if noteType == "" || policy.Misdeclared() {
		return nil
	}
	var notes []Reading
	for rel := range g.notes {
		reading := g.notes[rel]
		if schema.NormalizeWord(reading.Type) == noteType && !policy.IsNonInstance(reading.RelPath) {
			notes = append(notes, reading)
		}
	}
	slices.SortFunc(notes, func(a, b Reading) int { return vault.ComparePaths(a.RelPath, b.RelPath) })
	return notes
}

// NotText reports whether rel's frontmatter writes key with a value that is
// not text, so that nothing can be read from it as that field. An absent or
// empty key wrote nothing to misread and answers false.
func (g *Generation) NotText(rel, key string) bool { return misread[string](g.parsed[rel], key) }

// NotBoolean is NotText for a key that is read as a boolean.
func (g *Generation) NotBoolean(rel, key string) bool { return misread[bool](g.parsed[rel], key) }

func misread[T any](n *vault.Note, key string) bool {
	if n == nil || n.Frontmatter[key] == nil {
		return false
	}
	_, is := n.Frontmatter[key].(T)
	return !is
}
