package lexical

import "testing"

func TestALandingIsWrittenAsATextDirective(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		landing Landing
		want    string
	}{
		"nothing to point at": {Landing{}, ""},
		"bare words":          {Landing{Start: "a-b, c&d é"}, "#:~:text=a%2Db%2C%20c%26d%20%C3%A9"},
		"between other words": {Landing{Prefix: "before", Start: "x", Suffix: "after"}, "#:~:text=before-,x,-after"},
		"across blocks":       {Landing{Prefix: "b", Start: "a", End: "z", Suffix: "s"}, "#:~:text=b-,a,z,-s"},
		"across blocks, end":  {Landing{Prefix: "b", End: "z", Suffix: "s"}, "#:~:text=z,-s"},
	} {
		if got := tt.landing.Fragment(); got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}
