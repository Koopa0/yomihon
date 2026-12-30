package snapshot

import (
	"cmp"
	"slices"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/vault"
)

// cited is what one note's body cites, as it was read when the note was: the
// names its wikilinks write, and where its Markdown links lead.
type cited struct {
	names []judge.Citation
	// reached are the files its Markdown links lead to, and dead the paths,
	// as written, that lead inside the folder and to no file.
	reached []string
	dead    []string
}

// placePaths settles where the Markdown links written in source lead, as the
// page decides it: from the note's own folder, by the exact path. A path that
// leaves the folder or enters ground the scan does not look at is neither
// reached nor dead, because nobody looked.
func (c *cited) placePaths(source string, paths []string, scan *vault.Scan) {
	looked := func(p string) bool { return !scan.OutsideScan(p) }
	for _, path := range paths {
		result := graph.ResolveMarkdown(source, path, looked, scan.Contains)
		switch {
		case result.Kind == graph.KindUnique:
			c.reached = append(c.reached, result.RelPath)
		case result.Checkable && !result.Withheld && !result.Outside:
			c.dead = append(c.dead, path)
		}
	}
}

// Backlinks answers "which notes cite this one" for one generation, inverting
// what the resolver knows from the extractor the adjudicator reads bodies with.
type Backlinks struct {
	byTarget map[string][]nav.NoteRef
}

// newBacklinks inverts one generation's citations, by the path of the note
// writing them. A citation counts only when it leads to exactly one other note,
// so an ambiguous name records nothing.
func newBacklinks(notes []*vault.Note, links map[string]cited, idx *graph.Index, titles titleFunc) *Backlinks {
	b := &Backlinks{byTarget: make(map[string][]nav.NoteRef)}
	for _, n := range notes {
		seen := map[string]bool{n.RelPath: true}
		cite := func(relPath string) {
			if seen[relPath] {
				return
			}
			seen[relPath] = true
			b.byTarget[relPath] = append(b.byTarget[relPath], nav.NoteRef{
				Name:    titles(n.RelPath),
				RelPath: n.RelPath,
			})
		}
		for _, c := range links[n.RelPath].names {
			if res := idx.Resolve(c.Target); res.Kind == graph.KindUnique {
				cite(res.RelPath)
			}
		}
		for _, relPath := range links[n.RelPath].reached {
			cite(relPath)
		}
	}
	for path := range b.byTarget {
		slices.SortFunc(b.byTarget[path], func(a, c nav.NoteRef) int {
			return cmp.Or(vault.ComparePaths(a.Name, c.Name), vault.ComparePaths(a.RelPath, c.RelPath))
		})
	}
	return b
}

// To returns the notes citing relPath, sorted by the name each shows, and nil
// when nothing cites it, which is an answer rather than a gap.
func (b *Backlinks) To(relPath string) []nav.NoteRef {
	return slices.Clone(b.byTarget[relPath])
}

// Citing reports how many notes cite relPath.
func (b *Backlinks) Citing(relPath string) int {
	return len(b.byTarget[relPath])
}
