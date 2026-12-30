package schema

import (
	"testing"
	"time"
)

func TestAuthoredDateResolve(t *testing.T) {
	t.Parallel()
	dated := decode(t, validContract).AuthoredDate()
	for _, tt := range []struct {
		name  string
		value any
		want  string
		fault bool
	}{
		{name: "written empty", value: nil},
		{name: "an unquoted day", value: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC), want: "2026-08-31"},
		{name: "a quoted day", value: "2026-08-31", want: "2026-08-31"},
		{name: "a moment keeps its own day", value: "2026-08-31T23:30:00+09:00", want: "2026-08-31"},
		{name: "unpadded", value: "2026-8-3", fault: true},
		{name: "a number", value: 2026, fault: true},
	} {
		got, err := dated.Resolve(map[string]any{"created": tt.value})
		if got != tt.want || (err != nil) != tt.fault {
			t.Errorf("%s: Resolve(%v) = %q, %v, want %q", tt.name, tt.value, got, err, tt.want)
		}
	}
	if got, err := dated.Resolve(nil); got != "" || err != nil {
		t.Errorf("Resolve() of a note with no date = %q, %v", got, err)
	}
}

// A single type's list cannot describe every note.
func TestDatesAndLanguageNeedFieldsCommon(t *testing.T) {
	t.Parallel()
	contract := decode(t, "[types.note]\nfields = [\"lang\", \"created\"]\n")
	note := map[string]any{"lang": "ja", "created": "2026-08-31"}
	if day, err := contract.AuthoredDate().Resolve(note); day != "" || err != nil {
		t.Errorf("AuthoredDate().Resolve() = %q, %v, want no day", day, err)
	}
	if tag, err := contract.ArticleLanguage().Resolve(note); tag != "" || err != nil {
		t.Errorf("ArticleLanguage().Resolve() = %q, %v, want no tag", tag, err)
	}
}
