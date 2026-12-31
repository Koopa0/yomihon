package machinemarks

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/koopa0/yomihon/internal/vault"
)

// The kinds a mark is in. They are one mark in three states: the reader turns a
// highlight into a thought or a question, and back, and the mark keeps its id.
const (
	Highlight Kind = "highlight"
	Thought   Kind = "thought"
	Question  Kind = "question"
)

// Kind is the state a mark is in.
type Kind string

// Mark is the whole value of one mark at one moment. A change of any kind, a
// deletion among them, is a new whole value under the same ID.
type Mark struct {
	// ID names the mark for as long as it exists: 32 lowercase hexadecimal
	// digits.
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// Path is the note, as a vault-relative slash path, and Anchor the id of the
	// nearest anchor above the mark, empty for the note as a whole.
	Path   string `json:"path"`
	Anchor string `json:"anchor,omitempty"`
	// Quote is the words the reader chose, and Before and After a little of what
	// stood on either side. A mark of a whole section has none of the three.
	Quote  string `json:"quote,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Identity is the content identity of the note's bytes when it was marked.
	Identity string `json:"identity,omitempty"`
	// Body is the reader's own words: what a thought says, why a question is one.
	Body string `json:"body,omitempty"`
	// Resolved is when the reader said a question was answered. It is kept when
	// the mark becomes another state.
	Resolved time.Time `json:"resolved,omitzero"`
	// Deleted keeps the mark in the file with its words, so that an older copy of
	// the file does not bring it back to life and undo can.
	Deleted bool `json:"deleted,omitempty"`
	// At is when the reader made the mark, which no change of it alters.
	At time.Time `json:"made"`
}

// ErrInvalid means a mark or an edit is not a shape a machine file holds.
var ErrInvalid = errors.New("the mark is not a shape a machine file can hold")

// The bounds of a mark. A reading page produces nothing beyond them, and a line
// of another machine, which is untrusted, is held to them too.
const (
	maxPathBytes    = 1024
	maxAnchorBytes  = 256
	maxQuoteBytes   = 8 << 10
	maxContextBytes = 512
	maxBodyBytes    = 32 << 10
	maxEditBytes    = 64
	identityLength  = 2 * sha256.Size
)

// Validate says what is wrong with m, wrapping ErrInvalid, or nil. A page's
// request and a line of any machine are held to this one rule.
func (m *Mark) Validate() error {
	if err := m.shape(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (m *Mark) shape() error {
	switch {
	case !ValidID(m.ID):
		return errors.New("the id is not 32 lowercase hex digits")
	case m.At.IsZero():
		return errors.New("the mark was made at no time")
	case m.Quote == "" && (m.Before != "" || m.After != ""):
		return errors.New("words around nothing")
	case m.Identity != "" && !ValidIdentity(m.Identity):
		return errors.New("the identity is not a content identity")
	}
	if err := m.kindHolds(); err != nil {
		return err
	}
	if err := vault.CheckStoredPath(m.Path, maxPathBytes); err != nil {
		return fmt.Errorf("the note path: %w", err)
	}
	if err := CheckAnchor(m.Anchor); err != nil {
		return err
	}
	return errors.Join(
		checkText("the quote", m.Quote, maxQuoteBytes),
		checkText("the words before it", m.Before, maxContextBytes),
		checkText("the words after it", m.After, maxContextBytes),
		checkText("the body", m.Body, maxBodyBytes),
	)
}

// kindHolds says the mark carries what its kind carries. A deleted mark need
// not have words.
func (m *Mark) kindHolds() error {
	switch {
	case m.Kind != Highlight && m.Kind != Thought && m.Kind != Question:
		return fmt.Errorf("%q is not a kind of mark", string(m.Kind))
	case m.Kind == Highlight && m.Body != "":
		return errors.New("a highlight carries no words of its own")
	case m.Kind == Highlight && m.Quote == "" && !m.Deleted:
		return errors.New("a highlight is a passage and has its words")
	case m.Kind == Thought && m.Body == "" && !m.Deleted:
		return errors.New("a thought says something")
	}
	return nil
}

func checkText(name, value string, limit int) error {
	switch {
	case !utf8.ValidString(value) || strings.ContainsRune(value, 0):
		return fmt.Errorf("%s is not text", name)
	case len(value) > limit:
		return fmt.Errorf("%s is too long", name)
	}
	return nil
}

// CheckAnchor says a is an anchor a mark or a bookmark may hold: empty, for the
// note as a whole, or an id a renderer wrote, with no space, control character
// or character that ends the fragment of an address.
func CheckAnchor(a string) error {
	switch {
	case !utf8.ValidString(a):
		return errors.New("the anchor is not valid UTF-8")
	case len(a) > maxAnchorBytes:
		return errors.New("the anchor is too long")
	case strings.ContainsFunc(a, func(r rune) bool {
		return strings.ContainsRune(`#?/\"'<>`, r) || r <= ' ' || r == 0x7f
	}):
		return errors.New("the anchor carries a character an id cannot hold")
	}
	return nil
}

// ValidID says s is a mark's id: 32 lowercase hexadecimal digits.
func ValidID(s string) bool { return isHex(s, 32) }

// ValidIdentity says s is a content identity as a page stamps it: the SHA-256
// of a note's bytes in lowercase hexadecimal.
func ValidIdentity(s string) bool { return isHex(s, identityLength) }

func isHex(s string, n int) bool {
	return len(s) == n && strings.Trim(s, "0123456789abcdef") == ""
}

// SameAct says a, a mark that is there, is the same act of the reader's as b:
// one kind in one place, with the same words chosen and written, and not a
// question that was resolved, which asking again opens anew. A thought is never
// the same act as another: two of them say two things.
func SameAct(a, b *Mark) bool {
	return a.Kind != Thought && a.Resolved.IsZero() && a.Kind == b.Kind && a.Path == b.Path && a.Anchor == b.Anchor &&
		a.Quote == b.Quote && a.Before == b.Before && a.After == b.After && a.Body == b.Body
}

// SameWords says a and b differ in nothing, unless in one of them being deleted:
// losing one of the two loses nothing the reader wrote.
func SameWords(a, b *Mark) bool {
	was := *a
	was.Deleted, was.At, was.Resolved = b.Deleted, b.At, b.Resolved
	return was == *b && a.At.Equal(b.At) && a.Resolved.Equal(b.Resolved)
}
