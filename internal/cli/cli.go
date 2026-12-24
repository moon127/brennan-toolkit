// Package cli is the brennan command line. With no arguments it starts the GUI.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/version"
)

// AppOnly is set to "true" at link time for the Windows app build, "Brennan
// Toolkit.exe" (D20). That build is a GUI program with no console, so it always
// opens the app: arguments (from drag and drop or "Open with") are not treated as
// commands, whose output would go nowhere. The command line is brennan.exe.
var AppOnly string

// Run parses args and runs the chosen command, returning the process exit code.
// With no arguments, or in the app-only build, it calls launchGUI.
func Run(args []string, stdout, stderr io.Writer, launchGUI func() error) int {
	args = dropProcessSerial(args)
	if AppOnly == "true" || args == nil {
		// Not nil: cobra reads os.Args when given nil args, which would turn a
		// folder dropped on the app into an unknown command.
		args = []string{}
	}
	root := newRoot(launchGUI)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	ctx := context.Background()
	if len(args) > 0 {
		// A command: Ctrl-C stops it cleanly. Not for the GUI, which must quit
		// on Ctrl-C as usual. Once stopping, a second Ctrl-C works as normal,
		// in case something hangs.
		var stop context.CancelFunc
		ctx, stop = notifyContext()
		defer stop()
		go func() { <-ctx.Done(); stop() }()
	}
	return exitCode(root.ExecuteContext(ctx), stderr)
}

// notifyContext is cancelled by Ctrl-C; tests replace it.
var notifyContext = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// Exit codes, as docs/CLI.md lists them.
const (
	exitOK        = 0
	exitError     = 1
	exitCancelled = 130 // stopped with Ctrl-C, as shells report for SIGINT
)

// exitCode says what went wrong, if anything, and gives the exit code.
func exitCode(err error, stderr io.Writer) int {
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, context.Canceled):
		_, _ = fmt.Fprintln(stderr, "Stopped.")
		return exitCancelled
	}
	_, _ = fmt.Fprintln(stderr, "Error:", err)
	return exitError
}

func newRoot(launchGUI func() error) *cobra.Command {
	// cobra's "mousetrap" acts when a Windows program is started from Explorer.
	// The app build must open normally then. A double-clicked brennan.exe (the
	// command line) instead says which program to open and waits for Return, so
	// no stray console window is left behind the app (D20).
	cobra.MousetrapHelpText = mousetrapText()
	cobra.MousetrapDisplayDuration = 0

	root := &cobra.Command{
		Use:   "brennan",
		Short: "Get your music onto Brennan music players",
		Long: "Brennan Toolkit prepares music for Brennan players: the JB7, and (not yet tested\n" +
			"on one) the B2, B3, B3+ and BB1.\n" +
			"Run it with no arguments to open the app, or use a command below.\n\n" +
			version.Disclaimer,
		Version:       version.String(),
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true, // exitCode prints them
		RunE: func(_ *cobra.Command, _ []string) error {
			return launchGUI()
		},
	}
	root.SetVersionTemplate("brennan {{.Version}}\n")
	root.CompletionOptions.HiddenDefaultCmd = true
	root.AddCommand(newVersionCmd(), newScanCmd(), newAddCmd(), newShrinkCmd(), newIDFileCmd(), newFixCmd(), newEjectCmd())
	return root
}

// dropProcessSerial removes the "-psn_0_12345" argument some macOS versions pass
// to an app opened from Finder; left in, it would be an unknown command and the
// app would quit instead of opening.
func dropProcessSerial(args []string) []string {
	if args == nil {
		return nil
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		if !strings.HasPrefix(a, "-psn_") {
			out = append(out, a)
		}
	}
	return out
}

// AppProgram is the Windows app's file name, as built by the Makefile.
const AppProgram = "Brennan Toolkit.exe"

func mousetrapText() string {
	if AppOnly == "true" {
		return ""
	}
	return "This is Brennan Toolkit's command line, for use in a terminal.\n" +
		"To open the app, double-click \"" + AppProgram + "\" instead.\n\n"
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "brennan %s\n", version.String())
			return err
		},
	}
}
