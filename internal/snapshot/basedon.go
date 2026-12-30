package snapshot

import (
	"cmp"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// DeclaredSource groups one file's authored locations in declaration order.
// WholeFile records a bare declaration, which keeps the file row visible even
// when there is only one location. An unresolved name has no path or locations.
type DeclaredSource struct {
	Name      string
	RelPath   string
	WholeFile bool
	Locations []render.SourceLocation
}

// DeclaredSources is the reading projection of based_on. File identity is the
// same as BasedOn; location identity additionally includes the authored address.
// All resolution and destination rendering use this immutable generation.
func (g *Generation) DeclaredSources(relPath string, lang wording.Lang) ([]DeclaredSource, []render.Diagnostic) {
	var groups []DeclaredSource
	var diagnostics []render.Diagnostic
	positions := make(map[string]int)
	seen := make(map[string]bool)
	rendered := make(map[string]render.Result)
	for _, value := range basedOnValues(g.parsed[relPath]) {
		ref, ok := declaredSource(g.graph, titlesIn(g.notes), value)
		if !ok {
			continue
		}
		key := declaredSourceKey(ref)
		at, exists := positions[key]
		if !exists {
			at = len(groups)
			positions[key] = at
			groups = append(groups, DeclaredSource{Name: ref.Name, RelPath: ref.RelPath})
		}
		if ref.RelPath == "" {
			continue
		}
		inner := basedOnInner(strings.TrimSpace(value))
		link, _ := graph.ParseWikilink(inner)
		// A source that is not a note has no headings or blocks to check.
		if (link.Heading == "" && link.Block == "") || !vault.IsMarkdown(ref.RelPath) {
			groups[at].WholeFile = true
			continue
		}
		locationKey := key + "\x00" + placeNamed(link)
		if seen[locationKey] {
			continue
		}
		seen[locationKey] = true
		_, display, _ := strings.Cut(inner, "|")
		display = strings.TrimSpace(display)
		note, captured := g.notes[ref.RelPath]
		if !captured {
			groups[at].Locations = append(groups[at].Locations, render.UncheckedLocation(link, display))
			continue
		}
		result, cached := rendered[key]
		if !cached {
			result = g.Render(ref.RelPath, note.Body, lang)
			rendered[key] = result
		}
		location := g.markdown.DeclaredLocation(ref.RelPath, &result, note.Title, link, display, lang)
		groups[at].Locations = append(groups[at].Locations, location)
		if location.Diagnostic != nil {
			diagnostics = append(diagnostics, *location.Diagnostic)
		}
	}
	return groups, diagnostics
}

// placeNamed is the place in its note a link's fragment names, however it is
// spelled.
func placeNamed(link graph.Wikilink) string {
	if link.Block != "" {
		return graph.FoldFragment("^" + link.Block)
	}
	return graph.SectionID(link.Heading)
}

// basedOnBy answers the other direction of a based_on declaration for one
// generation: which notes named this one as the source they came from. The
// forward answer is read per request from the note's own frontmatter, and a
// reverse answer cannot be, so it is inverted once when the generation is
// built.
type basedOnBy struct {
	bySource map[string][]nav.NoteRef
}

// newBasedOnBy inverts every based_on declaration this generation captured,
// reading them through the same projection the forward answer uses, so the two
// directions can never disagree about which note a value named. Only a value
// that placed exactly one note is inverted: one left as the author's own text
// names nothing to hang a reverse answer on, and a note naming itself is not a
// pair.
func newBasedOnBy(notes []*vault.Note, idx *graph.Index, titles titleFunc) *basedOnBy {
	b := &basedOnBy{bySource: make(map[string][]nav.NoteRef)}
	for _, n := range notes {
		for _, ref := range projectBasedOn(n, idx, titles) {
			if ref.RelPath == "" || ref.RelPath == n.RelPath {
				continue
			}
			b.bySource[ref.RelPath] = append(b.bySource[ref.RelPath], nav.NoteRef{
				Name:    titles(n.RelPath),
				RelPath: n.RelPath,
			})
		}
	}
	for source := range b.bySource {
		slices.SortFunc(b.bySource[source], func(a, c nav.NoteRef) int {
			return cmp.Or(vault.ComparePaths(a.Name, c.Name), vault.ComparePaths(a.RelPath, c.RelPath))
		})
	}
	return b
}

// of returns the notes declaring relPath as their source, sorted by the name
// each shows, and nil when none does. The caller receives its own copy.
func (b *basedOnBy) of(relPath string) []nav.NoteRef {
	return slices.Clone(b.bySource[relPath])
}

// projectBasedOn lists one note's based_on values as a reader can walk them.
// A unique resolution is a name and a path; anything else keeps the author's
// own text and no path. Empty members are dropped, and a value that repeats
// a path or a piece of text already listed is kept only the first time.
func projectBasedOn(n *vault.Note, idx *graph.Index, titles titleFunc) []nav.NoteRef {
	values := basedOnValues(n)
	if len(values) == 0 {
		return nil
	}
	out := make([]nav.NoteRef, 0, len(values))
	seen := make(map[string]bool)
	for _, value := range values {
		ref, ok := declaredSource(idx, titles, value)
		key := declaredSourceKey(ref)
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ref)
	}
	return out
}

// Prerequisites are the notes the author named in prerequisites as ones to know
// before this one, in declaration order. A value that placed exactly one note is
// that note's name and path; anything else stays words with no path, never a
// guessed address, and the words are the display text the author wrote or else
// the name they pointed at, without the brackets of the link syntax. A value that
// places the note itself is not a prerequisite of it and is left out. A repeat of
// a note or of a text already listed is kept only the first time.
func (g *Generation) Prerequisites(relPath string) []nav.NoteRef {
	n := g.parsed[relPath]
	if n == nil {
		return nil
	}
	values := n.Strings("prerequisites")
	if values == nil {
		if s, ok := n.Text("prerequisites"); ok {
			values = []string{s}
		}
	}
	var out []nav.NoteRef
	seen := make(map[string]bool)
	for _, value := range values {
		ref, ok := declaredSource(g.graph, titlesIn(g.notes), value)
		if !ok || (ref.RelPath != "" && ref.RelPath == relPath) {
			continue
		}
		if ref.RelPath == "" {
			ref.Name = unplacedName(value)
		}
		key := declaredSourceKey(ref)
		if ref.Name == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ref)
	}
	return out
}

// unplacedName is what a reader is shown for a value that placed no note: text
// the author wrote as plain words stays as written, and a link that placed
// nothing is its display text, or its target when it had none, so the syntax
// that made it a link is never printed.
func unplacedName(value string) string {
	written := strings.TrimSpace(value)
	opened, isLink := strings.CutPrefix(written, "[[")
	if !isLink {
		return written
	}
	inner := strings.TrimSuffix(opened, "]]")
	link, ok := graph.ParseWikilink(inner)
	switch {
	case link.Aliased:
		return link.Display
	case ok:
		return link.Target
	default:
		return strings.TrimSpace(inner)
	}
}

// basedOnValues reads based_on as a list or as one string, since authors write
// both shapes.
func basedOnValues(n *vault.Note) []string {
	if n == nil {
		return nil
	}
	return n.ListOrText("based_on")
}

func declaredSource(idx *graph.Index, titles titleFunc, value string) (nav.NoteRef, bool) {
	written := strings.TrimSpace(value)
	if written == "" {
		return nav.NoteRef{}, false
	}
	target, ok := basedOnTarget(written)
	if !ok {
		return nav.NoteRef{Name: written}, true
	}
	res := idx.Resolve(target)
	if res.Kind != graph.KindUnique {
		return nav.NoteRef{Name: written}, true
	}
	// Unique rows use the target's title, not any |display text the author wrote.
	return nav.NoteRef{Name: titles(res.RelPath), RelPath: res.RelPath}, true
}

// basedOnTarget strips a based_on value the way coverage strips one: optional
// [[…]] wrapping, then |display, #heading, and ^block. A value that strips to
// nothing is not a name.
func basedOnTarget(value string) (string, bool) {
	link, ok := graph.ParseWikilink(basedOnInner(value))
	return link.Target, ok
}

func basedOnInner(value string) string {
	if rest, ok := strings.CutPrefix(value, "[["); ok {
		if inner, closed := strings.CutSuffix(rest, "]]"); closed {
			return inner
		}
	}
	return value
}

func declaredSourceKey(ref nav.NoteRef) string {
	if ref.RelPath != "" {
		return ref.RelPath
	}
	return "\x00" + ref.Name
}

// NameWithin reports whether every note or file the wikilink target name
// could reach in this generation is a path allowed accepts: the one it
// resolves to, every candidate when it is ambiguous, and the name itself,
// read as a path with and without a note extension, when it resolves to
// nothing. A name a reader cannot tell apart from forbidden ground is not
// within, so a caller can withhold words that would describe that ground.
func (g *Generation) NameWithin(target string, allowed func(string) bool) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return true
	}
	resolved := g.graph.Resolve(target)
	switch resolved.Kind {
	case graph.KindUnique:
		return allowed(resolved.RelPath)
	case graph.KindAmbiguous:
		return !slices.ContainsFunc(resolved.Candidates, func(candidate string) bool { return !allowed(candidate) })
	default:
		name := vault.NormalizeNFC(target)
		return allowed(name) && allowed(name+".md") && allowed(name+".markdown")
	}
}

// BasedOnWithin reports whether every source rel declares in based_on names
// only ground allowed accepts, as NameWithin reads a name. A declaration that
// carries no name at all names no ground.
func (g *Generation) BasedOnWithin(rel string, allowed func(string) bool) bool {
	for _, value := range basedOnValues(g.parsed[rel]) {
		if target, ok := basedOnTarget(strings.TrimSpace(value)); ok && !g.NameWithin(target, allowed) {
			return false
		}
	}
	return true
}
