package schema

import (
	"slices"
	"testing"

	"github.com/koopa0/yomihon/internal/vault"
)

func TestFieldStanding(t *testing.T) {
	t.Parallel()
	contract := decode(t, validContract)
	for _, tt := range []struct {
		noteType, key string
		want          FieldStanding
	}{
		{"lec\u0327on", "slug", FieldAllowed},
		{"note", "lang", FieldAllowed},
		{"", "lang", FieldAllowed},
		{"concept", "source_locator", FieldAllowed},
		{"note", "source_locator", FieldUnknown},
		{"note", "slug", FieldUnknown},
		{"note", "title", FieldUnknown},
		{"", "slug", FieldUnknown},
		{"undeclared", "slug", FieldTypeDependent},
		{"undeclared", "source_locator", FieldTypeDependent},
		{"undeclared", "title", FieldUnknown},
		{"note", "type", FieldAllowed},
		{"note", "draft", FieldAllowed},
		{"note", "tags", FieldAllowed},
		{"note", "cssclasses", FieldAllowed},
	} {
		if got := contract.FieldStanding(tt.noteType, tt.key); got != tt.want {
			t.Errorf("FieldStanding(%q, %q) = %v, want %v", tt.noteType, tt.key, got, tt.want)
		}
	}
}

func TestRequiredFieldsAndSlugPattern(t *testing.T) {
	t.Parallel()
	contract := decode(t, validContract)
	for noteType, want := range map[string][]string{
		"le\u00e7on": {"type", "created", "slug"},
		"note":       {"type", "created"},
		"undeclared": {"type", "created"},
	} {
		if got := contract.RequiredFields(noteType); !slices.Equal(got, want) {
			t.Errorf("RequiredFields(%q) = %q, want %q", noteType, got, want)
		}
		pattern, ok := contract.SlugPattern(noteType)
		if ok != (noteType == "le\u00e7on") || ok && (!pattern.MatchString("go") || pattern.MatchString("Go")) {
			t.Errorf("SlugPattern(%q) = %v, %t", noteType, pattern, ok)
		}
	}
}

func TestDraftIsTheBooleanTrue(t *testing.T) {
	t.Parallel()
	for written, want := range map[string]bool{"true": true, "false": false, `"true"`: false, "yes": false, "1": false, "": false} {
		n := vault.Parse("note.md", []byte("---\ndraft: "+written+"\n---\nbody\n"))
		if got := Draft(n.Frontmatter); got != want {
			t.Errorf("Draft() of %q = %t, want %t", written, got, want)
		}
	}
}
