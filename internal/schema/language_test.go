package schema

import "testing"

func TestArticleLanguageResolve(t *testing.T) {
	t.Parallel()
	language := decode(t, validContract).ArticleLanguage()
	if tag, err := language.Resolve(nil); tag != "" || err != nil {
		t.Errorf("Resolve() of a note with no language = %q, %v", tag, err)
	}
	for _, tt := range []struct {
		name  string
		value any
		want  string // empty when the value is refused
	}{
		{"canonicalized", "zh-hant", "zh-Hant"},
		{"undetermined, as its author wrote it", "und", "und"},
		{"distinct singletons", "en-a-bbb-u-ca", "en-a-bbb-u-ca"},
		{"a singleton repeated in private use", "en-X-U-u", "en-x-u-u"},
		{"empty", "", ""},
		{"not text", []string{"ja"}, ""},
		{"an underscore", "zh_Hant", ""},
		{"a leading separator", "-ja", ""},
		{"a trailing separator", "ja-", ""},
		{"a doubled separator", "ja--JP", ""},
		{"no language", "notalanguagetag", ""},
		{"a repeated singleton", "en-A-bbb-a-ccc", ""},
		// x/text accepts this tag and refuses its own canonical form of it.
		{"a canonical form that does not parse again", "en-u-ca-ca-t-ja-h0-hybrid", ""},
	} {
		got, err := language.Resolve(map[string]any{"lang": tt.value})
		if got != tt.want || (err != nil) != (tt.want == "") {
			t.Errorf("%s: Resolve(%v) = %q, %v, want %q", tt.name, tt.value, got, err, tt.want)
		}
	}
}
