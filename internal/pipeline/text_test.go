package pipeline

import "testing"

// Plural adds "es" where English does.
func TestPluralEndings(t *testing.T) {
	for n, want := range map[string]string{"fix": "2 fixes", "match": "2 matches", "album": "2 albums", "class": "2 classes"} {
		if got := Plural(2, n); got != want {
			t.Errorf("%s: %q", n, got)
		}
	}
}
