package version

import "testing"

func TestString(t *testing.T) {
	origV, origC := Version, Commit
	t.Cleanup(func() { Version, Commit = origV, origC })

	tests := []struct {
		name, version, commit, want string
	}{
		{"no commit", "1.2.3", "", "1.2.3"},
		{"long commit shortened", "1.2.3", "0123456789abcdef", "1.2.3 (0123456)"},
		{"short commit kept", "1.2.3", "abc", "1.2.3 (abc)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Version, Commit = tt.version, tt.commit
			if got := String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}
