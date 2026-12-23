package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
)

func newEjectCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "eject DRIVE",
		Short: "Tidy up a JB7 drive and eject it, ready to unplug",
		Long: "Eject removes the hidden files computers leave on a JB7 drive (such as .DS_Store and ._ files),\n" +
			"then ejects it, so it can be unplugged safely. It never removes music, or anything outside the\n" +
			"hidden files and folders a computer makes.",
		Example: "  brennan eject /Volumes/JB7STICK\n      (Windows: brennan eject E:\\)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEject(cmd.Context(), args[0], cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
}

func runEject(ctx context.Context, path string, stdout, stderr io.Writer) error {
	warn := func(format string, a ...any) { _, _ = fmt.Fprintf(stderr, format, a...) }
	session, err := pipeline.Open(path, device.JB7(), true, warn)
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Eject(ctx, func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) })
}
