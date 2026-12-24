package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/pipeline"
)

func newEjectCmd() *cobra.Command {
	var player string
	cmd := &cobra.Command{
		Use:   "eject DRIVE",
		Short: "Tidy up a player's drive and eject it, ready to unplug",
		Long: "Eject removes the hidden files computers leave on a player's drive (such as .DS_Store and\n" +
			"._ files), then ejects it, so it can be unplugged safely. It never removes music, or anything\n" +
			"outside the hidden files and folders a computer makes. For a B2, B3, B3+ or BB1 drive, add\n" +
			"--device b2.",
		Example: "  brennan eject /Volumes/JB7STICK\n      (Windows: brennan eject E:\\)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEject(cmd.Context(), args[0], player, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&player, "device", "jb7", deviceHelp)
	return cmd
}

func runEject(ctx context.Context, path, player string, stdout, stderr io.Writer) error {
	p, err := deviceFlag(player)
	if err != nil {
		return err
	}
	warn := func(format string, a ...any) { _, _ = fmt.Fprintf(stderr, format, a...) }
	session, err := pipeline.Open(path, p, true, warn)
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Eject(ctx, func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) })
}
