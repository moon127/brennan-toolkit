package cli

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/version"
)

func run(t *testing.T, args []string, gui func() error) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	if gui == nil {
		gui = func() error { t.Fatal("GUI launched unexpectedly"); return nil }
	}
	code = Run(args, &o, &e, gui)
	return code, o.String(), e.String()
}

func TestNoArgsLaunchesGUI(t *testing.T) {
	launched := false
	code, _, _ := run(t, nil, func() error { launched = true; return nil })
	if code != 0 || !launched {
		t.Fatalf("code=%d launched=%v, want 0 and true", code, launched)
	}
}

func TestGUIErrorGivesExitCode1(t *testing.T) {
	code, _, errOut := run(t, nil, func() error { return errors.New("no display") })
	if code != 1 {
		t.Fatalf("code=%d, want 1", code)
	}
	if !strings.Contains(errOut, "no display") {
		t.Errorf("stderr %q should mention the error", errOut)
	}
}

func TestVersion(t *testing.T) {
	want := "brennan " + version.String() + "\n"
	for _, args := range [][]string{{"version"}, {"--version"}} {
		code, out, _ := run(t, args, nil)
		if code != 0 || out != want {
			t.Errorf("%v: code=%d out=%q, want 0 and %q", args, code, out, want)
		}
	}
}

func TestUnknownCommandFails(t *testing.T) {
	code, _, errOut := run(t, []string{"nonsense"}, nil)
	if code != 1 || !strings.Contains(errOut, "unknown command") {
		t.Errorf("code=%d stderr=%q, want 1 and an unknown-command error", code, errOut)
	}
}

func TestHelpListsCommands(t *testing.T) {
	code, out, _ := run(t, []string{"--help"}, nil)
	if code != 0 || !strings.Contains(out, "version") {
		t.Errorf("code=%d out=%q, want 0 and the version command listed", code, out)
	}
	if !strings.Contains(out, version.Disclaimer) {
		t.Errorf("help should carry the unofficial disclaimer:\n%s", out)
	}
	if strings.Contains(out, "completion") {
		t.Errorf("help should not list cobra's completion command:\n%s", out)
	}
	// The B2 family is supported now, not "later", by add and eject alike.
	if strings.Contains(out, "later") || strings.Count(out, "BB1") != 3 || !strings.Contains(out, "player's drive") {
		t.Errorf("help should name the B2 family as supported:\n%s", out)
	}
	if _, out, _ := run(t, []string{"add", "--help"}, nil); !strings.Contains(out, "--device b2-share") {
		t.Errorf("add --help doesn't mention --device b2-share:\n%s", out)
	}
	for _, c := range []string{"eject", "add"} {
		if _, out, _ := run(t, []string{c, "--help"}, nil); !strings.Contains(out, "--device b2") {
			t.Errorf("%s --help doesn't mention --device b2:\n%s", c, out)
		}
	}
}

// Started from Explorer, the app build must open normally (no mousetrap), while a
// double-clicked brennan.exe points to the app and waits for Return.
func TestMousetrap(t *testing.T) {
	orig := AppOnly
	t.Cleanup(func() { AppOnly = orig })

	AppOnly = "true"
	cobra.MousetrapHelpText = "set by someone"
	newRoot(func() error { return nil })
	if cobra.MousetrapHelpText != "" {
		t.Errorf("app build: MousetrapHelpText = %q, want empty", cobra.MousetrapHelpText)
	}

	AppOnly = ""
	newRoot(func() error { return nil })
	if !strings.Contains(cobra.MousetrapHelpText, `double-click "Brennan Toolkit.exe"`) {
		t.Errorf("command line build: MousetrapHelpText = %q, want a pointer to the app", cobra.MousetrapHelpText)
	}
	if cobra.MousetrapDisplayDuration != 0 {
		t.Errorf("MousetrapDisplayDuration = %v, want 0 (wait for Return)", cobra.MousetrapDisplayDuration)
	}
}

// The AppOnly variable and the app's file name are set from outside Go (the
// Makefile's -X flag; CI checks the program it builds). The linker silently ignores -X on a symbol that doesn't exist, so
// check the build files name the real one.
func TestBuildFilesNameAppOnly(t *testing.T) {
	pkg := reflect.TypeOf(marker{}).PkgPath() // github.com/…/internal/cli
	module := strings.TrimSuffix(pkg, "/internal/cli")
	want := map[string][]string{
		"../../Makefile":                 {"PKG      := " + module + "\n", "$(PKG)/internal/cli.AppOnly=true", AppProgram},
		"../../.github/workflows/ci.yml": {AppProgram},
	}
	for file, needles := range want {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(b), "\r\n", "\n") // Windows checkouts use CRLF
		for _, n := range needles {
			if !strings.Contains(text, n) {
				t.Errorf("%s doesn't contain %q", file, n)
			}
		}
	}
}

type marker struct{}

// The Windows app build has no console: whatever it is started with, it opens the
// app instead of running a command whose output nobody would see.
func TestAppOnlyBuildAlwaysLaunchesGUI(t *testing.T) {
	orig, origArgs := AppOnly, os.Args
	t.Cleanup(func() { AppOnly, os.Args = orig, origArgs })
	AppOnly = "true"
	for _, args := range [][]string{nil, {"version"}, {`C:\Music\Some Album`}, {"--help"}} {
		// cobra reads os.Args when given nil args, so make the real command line
		// match what the app was started with (not the test binary's flags).
		os.Args = append([]string{"Brennan Toolkit.exe"}, args...)
		launched := false
		code, out, errOut := run(t, args, func() error { launched = true; return nil })
		if code != 0 || !launched || out != "" || errOut != "" {
			t.Errorf("args %q: code=%d launched=%v out=%q err=%q, want 0, true, no output",
				args, code, launched, out, errOut)
		}
	}
}

// Opened from Finder, some macOS versions add -psn_…: the app must still open.
func TestFinderProcessSerialIgnored(t *testing.T) {
	launched := false
	code, _, errOut := run(t, []string{"-psn_0_1234567"}, func() error { launched = true; return nil })
	if code != 0 || !launched {
		t.Fatalf("code=%d launched=%v err=%q, want 0 and the GUI", code, launched, errOut)
	}
	code, out, _ := run(t, []string{"-psn_0_1", "version"}, nil)
	if code != 0 || !strings.HasPrefix(out, "brennan ") {
		t.Errorf("with a command too: code=%d out=%q, want the version", code, out)
	}
}
