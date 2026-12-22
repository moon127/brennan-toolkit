package cli

import (
	"bytes"
	"errors"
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
}

// Double-clicking brennan.exe must open the GUI, not cobra's "command line tool" notice.
func TestMousetrapDisabled(t *testing.T) {
	cobra.MousetrapHelpText = "set by someone"
	newRoot(func() error { return nil })
	if cobra.MousetrapHelpText != "" {
		t.Errorf("MousetrapHelpText = %q, want empty", cobra.MousetrapHelpText)
	}
}
