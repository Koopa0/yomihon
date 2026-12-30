package note

import (
	"net/url"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/wording"
)

// related is the notes a note's end lists, each once under the strongest claim
// that ties the two: what the author declared, then what was declared of this
// note, then a link in a text. The course and its units beside this one stand at
// the end already, so none of them is listed for a link alone.
func related(snap *snapshot.Generation, n *snapshot.Reading, result *render.Result, sources []snapshot.DeclaredSource, foot *pages.Foot, beside nav.NoteRef, idPrefix string, lang wording.Lang) []pages.RelatedGroup {
	seen := map[string]bool{n.RelPath: true}
	var groups []pages.RelatedGroup
	add := func(relation wording.Phrase, notes []pages.RelatedNote) {
		kept := make([]pages.RelatedNote, 0, len(notes))
		for _, one := range notes {
			if one.RelPath != "" {
				if seen[one.RelPath] {
					continue
				}
				seen[one.RelPath] = true
				one.Beside = one.RelPath == beside.RelPath
				if named, ok := snap.Note(one.RelPath); ok {
					one.Language = named.Language
				}
			}
			kept = append(kept, one)
		}
		if len(kept) > 0 {
			groups = append(groups, pages.RelatedGroup{Relation: relation.In(lang), Sources: relation == wording.BasedOn, Notes: kept})
		}
	}

	add(wording.BasedOn, declaredSources(sources))
	add(wording.Prerequisites, plain(snap.Prerequisites(n.RelPath)))
	add(wording.DeclaredBy, declaredBy(snap, n.RelPath, result, idPrefix))
	if !seen[beside.RelPath] && beside.RelPath != "" {
		add(wording.OtherLanguage, plain([]nav.NoteRef{beside}))
	}
	if foot.Course {
		for _, step := range append([]nav.NoteRef{foot.Prev, foot.Next, foot.Path, foot.Back, foot.Onward}, foot.Asides...) {
			seen[step.RelPath] = true
		}
	}
	add(wording.CitedBy, plain(snap.CitedBy(n.RelPath)))
	return groups
}

func plain(refs []nav.NoteRef) []pages.RelatedNote {
	notes := make([]pages.RelatedNote, 0, len(refs))
	for _, ref := range refs {
		notes = append(notes, pages.RelatedNote{NoteRef: ref})
	}
	return notes
}

func declaredSources(sources []snapshot.DeclaredSource) []pages.RelatedNote {
	notes := make([]pages.RelatedNote, 0, len(sources))
	for _, source := range sources {
		one := pages.RelatedNote{Name: source.Name, RelPath: source.RelPath}
		for _, at := range source.Locations {
			one.Places = append(one.Places, pages.RelatedPlace{Label: at.Label, Href: pages.PlaceHref(source.RelPath, at.Fragment), Missing: at.Reason})
		}
		notes = append(notes, one)
	}
	return notes
}

// declaredBy is the notes that rest on this one, each with the places here it
// names. A place this page does not have stays named without an address rather
// than being guessed from the source text.
func declaredBy(snap *snapshot.Generation, rel string, result *render.Result, idPrefix string) []pages.RelatedNote {
	anchors := declaredSourceAnchors(result)
	var notes []pages.RelatedNote
	for _, declaration := range snap.DeclaredBy(rel) {
		one := pages.RelatedNote{NoteRef: declaration.Note}
		for _, at := range declaration.Locations {
			var place pages.RelatedPlace
			var id string
			switch {
			case at.Block != "":
				place.Label, id = "#^"+at.Block, idPrefix+graph.FoldFragment("^"+at.Block)
			case at.Heading != "":
				place.Label, id = "#"+at.Heading, idPrefix+graph.SectionID(at.Heading)
			default:
				continue
			}
			if anchors[id] {
				place.Href = "#" + url.PathEscape(id)
			}
			one.Places = append(one.Places, place)
		}
		notes = append(notes, one)
	}
	return notes
}

// declaredSourceAnchors takes headings from the rendered outline and blocks
// from the renderer's emitted-anchor list, so markup presentation does not
// decide whether a named source location exists.
func declaredSourceAnchors(result *render.Result) map[string]bool {
	anchors := map[string]bool{}
	if result.TitleAnchor != "" {
		anchors[result.TitleAnchor] = true
	}
	for _, heading := range result.TOC {
		anchors[heading.ID] = true
	}
	for _, id := range result.Blocks {
		anchors[id] = true
	}
	return anchors
}
