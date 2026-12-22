// Package cli is the brennan command line. With no arguments it starts the GUI.
package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/version"
)

// Run parses args and runs the chosen command, returning the process exit code.
// With no arguments it calls launchGUI.
func Run(args []string, stdout, stderr io.Writer, launchGUI func() error) int {
	root := newRoot(launchGUI)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		return 1
	}
	return 0
}

func newRoot(launchGUI func() error) *cobra.Command {
	// On Windows, cobra otherwise refuses to run when started from Explorer
	// ("This is a command line tool") and exits before the GUI can open.
	cobra.MousetrapHelpText = ""

	root := &cobra.Command{
		Use:   "brennan",
		Short: "Get your music onto Brennan music players",
		Long: "Brennan Toolkit prepares music for Brennan players: the JB7 now, the B2, B3 and BB1 later.\n" +
			"Run it with no arguments to open the app, or use a command below.\n\n" +
			version.Disclaimer,
		Version:       version.String(),
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: false,
		RunE: func(_ *cobra.Command, _ []string) error {
			return launchGUI()
		},
	}
	root.SetVersionTemplate("brennan {{.Version}}\n")
	root.CompletionOptions.HiddenDefaultCmd = true
	root.AddCommand(newVersionCmd())
	return root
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
