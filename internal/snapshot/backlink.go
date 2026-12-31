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

// citingNotes inverts one generation's citations: the notes citing each path in
// their bodies, by the name each shows. A citation counts only when it leads to
// exactly one other note, so an ambiguous name records nothing.
func citingNotes(notes []*vault.Note, links map[string]cited, idx *graph.Index, titles titleFunc) map[string][]nav.NoteRef {
	byTarget := make(map[string][]nav.NoteRef)
	for _, n := range notes {
		seen := map[string]bool{n.RelPath: true}
		cite := func(relPath string) {
			if !seen[relPath] {
				seen[relPath] = true
				byTarget[relPath] = append(byTarget[relPath], nav.NoteRef{Name: titles(n.RelPath), RelPath: n.RelPath})
			}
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
	sortByName(byTarget)
	return byTarget
}

func sortByName(byTarget map[string][]nav.NoteRef) {
	for _, refs := range byTarget {
		slices.SortFunc(refs, func(a, b nav.NoteRef) int {
			return cmp.Or(vault.ComparePaths(a.Name, b.Name), vault.ComparePaths(a.RelPath, b.RelPath))
		})
	}
}
