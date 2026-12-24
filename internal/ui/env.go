package ui

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"fyne.io/fyne/v2"

	"github.com/ncruces/zenity"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// Env is what the app touches outside itself, replaced in tests.
type Env struct {
	// PickFolder asks for a folder, starting in start; "" when cancelled.
	PickFolder func(title, start string) (string, error)
	// Settings remembers the app's choices (nil: nothing is remembered).
	Settings *settings.Store
	// Tools finds ffmpeg and ffprobe (configured: a chosen location, or "").
	Tools func(ctx context.Context, configured string) (ffmpeg.Tools, library.Prober, error)
	// Scan reads a music folder.
	Scan func(ctx context.Context, dir string, opt library.Options) (*library.Library, error)
	// MusicBrainz looks albums up.
	MusicBrainz func() idfile.Finder
	// FixWriter changes tags: checking each new copy with the prober, and its
	// decoded sound with ffmpeg.
	FixWriter func(p library.Prober, ffmpegPath string) fix.Writer
	// Lookup is the service Fix my music looks albums up on: "musicbrainz",
	// or "discogs" with the user's token.
	Lookup func(source, token string) fix.Service
}

// DefaultEnv is the real one.
func DefaultEnv() Env {
	e := Env{
		PickFolder:  pickFolder,
		Tools:       findTools,
		Scan:        library.Scan,
		MusicBrainz: func() idfile.Finder { return musicbrainz.New() },
		FixWriter: func(p library.Prober, ff string) fix.Writer {
			return tagwrite.Writer{Probe: p, Decode: func(ctx context.Context, path string) ([]byte, error) {
				return encode.AudioHash(ctx, nil, ff, path)
			}, DecodeAnyway: func(ctx context.Context, path string) ([]byte, error) {
				return encode.AudioHashAnyway(ctx, nil, ff, path)
			}}
		},
		Lookup: func(source, token string) fix.Service {
			if source == lookupDiscogs {
				return fix.Discogs{Client: discogs.New(token)}
			}
			return fix.MusicBrainz{Client: musicbrainz.New()}
		},
	}
	if st, err := settings.Default(); err == nil {
		e.Settings = &st
	}
	return e
}

// pickFolder shows the system's own folder dialog (D28).
func pickFolder(title, start string) (string, error) {
	path, err := zenity.SelectFile(folderOptions(title, start)...)
	if errors.Is(err, zenity.ErrCanceled) {
		return "", nil
	}
	return path, err
}

// folderOptions are the folder dialog's options: its title, where it starts,
// and what this system needs (pickerOptions).
func folderOptions(title, start string) []zenity.Option {
	opts := append([]zenity.Option{zenity.Title(title), zenity.Directory()}, pickerOptions()...)
	if start != "" {
		opts = append(opts, zenity.Filename(start))
	}
	return opts
}

// findTools finds ffmpeg and ffprobe and checks ffprobe runs.
func findTools(ctx context.Context, configured string) (ffmpeg.Tools, library.Prober, error) {
	tools, err := ffmpeg.Finder{Configured: configured}.Find()
	if err != nil {
		var ce *ffmpeg.ConfiguredError
		if errors.As(err, &ce) {
			return tools, nil, fmt.Errorf("%w. Change it under Advanced > ffmpeg, or leave that empty to use the one "+
				"that comes with Brennan Toolkit", err)
		}
		return tools, nil, errNoFFmpeg
	}
	if _, err := ffmpeg.Version(ctx, ffmpeg.Exec{}, tools.FFprobe); err != nil {
		if ctx.Err() != nil {
			return tools, nil, ctx.Err()
		}
		return tools, nil, fmt.Errorf("ffprobe (%s) won't run: %w. Choose another under Advanced > ffmpeg", tools.FFprobe, err)
	}
	return tools, probe.Prober{FFprobe: tools.FFprobe}, nil
}

var errNoFFmpeg = errors.New("can't find ffmpeg and ffprobe, which Brennan Toolkit uses to read music files. " +
	"They come with Brennan Toolkit: keep them in the same folder as the app (on Windows, extract the whole zip first). " +
	"Or install ffmpeg, and choose where it is under Advanced")

// onMain runs f on the app's goroutine, which alone may change what's on
// screen (fyne.Do). Tests replace it with their own loop (setMain).
func onMain(f func()) { (*appLoop.Load())(f) }

var appLoop atomic.Pointer[func(func())]

func init() { setMain(fyne.Do) }

// setMain replaces onMain's loop, returning the old one.
func setMain(f func(func())) func(func()) {
	if old := appLoop.Swap(&f); old != nil {
		return *old
	}
	return nil
}
