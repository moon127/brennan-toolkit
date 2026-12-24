// Package version holds the build's version, set at link time by the release build.
package version

// Version is overridden with -ldflags "-X github.com/moon127/brennan-toolkit/internal/version.Version=1.2.3".
var Version = "0.3.0-dev"

// Disclaimer is shown in the app and the CLI help: this is a community tool, not Brennan's.
const Disclaimer = "Unofficial: not made by, endorsed by or affiliated with Brennan."

// Commit is the git commit the binary was built from, set at link time.
var Commit = ""

// String returns the version, with the short commit when known.
func String() string {
	if Commit == "" {
		return Version
	}
	short := Commit
	if len(short) > 7 {
		short = short[:7]
	}
	return Version + " (" + short + ")"
}
