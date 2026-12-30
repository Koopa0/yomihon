// Package lexical is the vault's in-memory search index and query engine. It
// holds one entry per note and answers a deterministic, folded substring
// query plus structured filters. There is no database: the truth is the
// vault files and the index only accelerates. It stays reachable without the
// reading interface, so the search page depends on it and never the reverse.
package lexical

import (
	"cmp"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// Document is the disk-free input to NewIndex: everything the index needs about
// one note, its words already read by render.ReadCorpus.
type Document struct {
	RelPath  string
	Title    string
	NoteType string
	// Draft is whether the note declares draft: true.
	Draft bool
	// Tags are frontmatter retrieval words, not a schema vocabulary.
	Tags []string
	// Aliases are the other names the note declared: the names a wikilink
	// resolves by, so a note is found by every name it is followed by.
	Aliases []string
	// Body is the note's words as its page shows them.
	Body render.Corpus

	// OutsideKnowledge marks an entry the contract placed outside the
	// knowledge layer. It stays in the index; when a group is flattened,
	// these follow every hit that is inside the layer. An undeclared layer
	// marks nothing.
	OutsideKnowledge bool

	// Language is the note's own declared BCP 47 tag when the contract gave
	// the field authority and the frontmatter carried a valid value. Empty
	// otherwise, so a listing inherits the page language rather than guessing.
	Language string
}

// entry is one indexed note. Its title and words keep their display form and the
// *Fold copies are folded for matching, a few extra MB for an allocation-free
// match. The structured values stay NFC and case-preserving for display; their
// *Fold copies are what a filter compares, so a reader who types a value the
// way they type a word still reaches it.
type entry struct {
	relPath string
	// pathFold is the note's own location, folded the way the text is: a reader
	// wrote their folder names and expects to find notes by them.
	pathFold  string
	title     string
	titleFold string
	// aliases are the note's other declared names, held as written and folded for
	// matching. A link resolves by these and not by the title, so a hit on one
	// ranks with a title hit rather than below a mention in prose.
	aliases          []string
	aliasFolds       []string
	noteType         string
	noteTypeFold     string
	draft            bool
	tags             []string
	tagFolds         []string
	plainText        string
	plainFold        string
	blocks           []block
	deleted          [][2]int
	cuts             []render.Cut
	namesFold        string
	outsideKnowledge bool
	metadataCapable  bool

	// language is the note's declared article language, carried into results
	// so a listing can stamp title and snippet without re-reading frontmatter.
	language string
}

// block is one block of plainText and where it stands in plainFold.
type block struct {
	render.Block

	foldStart, foldEnd int
	// readings are the block's own, and readFold its words folded as they are
	// read, empty where nothing says how.
	readings []render.Reading
	readFold string
}

// Index is the whole in-memory search index, entries kept in the vault's reading
// order so each result bucket inherits it without a sort call, read-only once
// built. It records whether metadata projections are available at all.
type Index struct {
	entries []*entry
	policy  schema.ArtifactPolicy
}

// MetadataUnavailableError refuses a query that asks instance metadata while the
// artifact policy is unavailable. It carries the declaration's outcome rather
// than a finished sentence, so a page can say why in its reader's language.
type MetadataUnavailableError struct {
	Claim schema.Claim
}

func (e MetadataUnavailableError) Error() string {
	return e.Claim.Diagnostic()
}

// NewIndex builds an Index from already-extracted note data and a startup-derived
// artifact policy, with no disk access. Every document stays in the text and
// folder corpus; policy marks which entries may answer metadata projections.
// Entries are sorted into the vault's reading order here, the sole source of
// result ordering, and the sort is stable for a caller repeating a RelPath.
func NewIndex(docs []Document, policy schema.ArtifactPolicy) *Index {
	entries := make([]*entry, 0, len(docs))
	for i := range docs {
		e := entryFromDocument(&docs[i], policy)
		entries = append(entries, &e)
	}
	slices.SortStableFunc(entries, func(a, b *entry) int {
		return vault.ComparePaths(a.relPath, b.relPath)
	})
	return &Index{entries: entries, policy: policy}
}

// WithArtifactPolicy returns a read-only copy bound to policy, which has to be a
// point-in-time capture of the same artifact authority idx was built from, so one
// request's metadata queries answer to the capture its projections used. A nil
// index, as an empty generation carries, stays nil; the query methods ask for
// an index.
func (idx *Index) WithArtifactPolicy(policy schema.ArtifactPolicy) *Index {
	if idx == nil {
		return nil
	}
	bound := *idx
	bound.policy = policy
	return &bound
}

// entryFromDocument derives one entry from a Document: what is shown is stored in
// NFC, with a folded copy beside each for matching.
func entryFromDocument(d *Document, policy schema.ArtifactPolicy) entry {
	title := vault.NormalizeNFC(d.Title)
	plainFold, blocks := foldBlocks(&d.Body, title)
	noteType := vault.NormalizeNFC(d.NoteType)
	tags := make([]string, len(d.Tags))
	tagFolds := make([]string, len(d.Tags))
	for i, tag := range d.Tags {
		tags[i] = vault.NormalizeNFC(tag)
		tagFolds[i] = Fold(tags[i])
	}
	aliases := make([]string, len(d.Aliases))
	aliasFolds := make([]string, len(d.Aliases))
	for i, a := range d.Aliases {
		aliases[i] = vault.NormalizeNFC(a)
		aliasFolds[i] = Fold(aliases[i])
	}
	e := entry{
		relPath:          d.RelPath,
		pathFold:         Fold(vault.NormalizeNFC(d.RelPath)),
		title:            title,
		titleFold:        Fold(title),
		aliases:          aliases,
		aliasFolds:       aliasFolds,
		noteType:         noteType,
		noteTypeFold:     Fold(noteType),
		draft:            d.Draft,
		tags:             tags,
		tagFolds:         tagFolds,
		plainText:        d.Body.Text,
		plainFold:        plainFold,
		blocks:           blocks,
		deleted:          d.Body.Deleted,
		cuts:             d.Body.Cuts,
		namesFold:        Fold(vault.NormalizeNFC(strings.Join(d.Body.Names, "\n"))),
		outsideKnowledge: d.OutsideKnowledge,
		// An unclaimed policy excludes nothing, so every readable note answers over
		// its own raw frontmatter.
		metadataCapable: policy.Trustworthy() && !policy.IsNonInstance(d.RelPath),
		language:        d.Language,
	}
	for i := range e.blocks {
		if b := &e.blocks[i]; len(b.readings) > 0 {
			b.readFold = Fold(e.spelt(b, false).text)
		}
	}
	return e
}

// foldBlocks folds a note's words and says where each block stands in the folded
// copy. The heading the page shows as its title is a line like any other here:
// neither the body nor the contents list repeats it.
func foldBlocks(body *render.Corpus, title string) (string, []block) {
	var out strings.Builder
	out.Grow(len(body.Text))
	blocks := make([]block, len(body.Blocks))
	titled := false
	for i, b := range body.Blocks {
		if b.Level == 1 && !titled {
			titled = true
			if collapseFields(body.Text[b.Start:b.End]) == collapseFields(title) {
				b.Level = 0
			}
		}
		blocks[i] = block{Block: b}
	}
	for at := range body.Readings {
		r := &body.Readings[at]
		in, found := slices.BinarySearchFunc(body.Blocks, r.Start, func(b render.Block, off int) int { return cmp.Compare(b.Start, off) })
		if !found {
			in--
		}
		blocks[in].readings = append(blocks[in].readings, *r)
	}
	opened, closed := 0, 0
	mark := func(at int) {
		for ; opened < len(blocks) && blocks[opened].Start <= at; opened++ {
			blocks[opened].foldStart = out.Len()
		}
		for ; closed < len(blocks) && blocks[closed].End <= at; closed++ {
			blocks[closed].foldEnd = out.Len()
		}
	}
	for at, r := range foldRunes(body.Text) {
		mark(at)
		out.WriteRune(r)
	}
	mark(len(body.Text))
	return out.String(), blocks
}

// DocumentFromNote extracts a Document from a parsed note: the structured fields
// from frontmatter and the words from its body. A note with malformed frontmatter
// contributes empty structured fields; its words are still indexed.
func DocumentFromNote(n *vault.Note) Document {
	return Document{
		RelPath:  n.RelPath,
		Title:    graph.TitleOf(n),
		NoteType: n.Type(),
		Draft:    schema.Draft(n.Frontmatter),
		Tags:     n.Strings("tags"),
		Aliases:  n.Aliases(),
		Body:     render.ReadCorpus(n.Body),
	}
}

// Len reports how many entries are indexed.
func (idx *Index) Len() int {
	return len(idx.entries)
}
