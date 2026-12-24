package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeB2Drive is an empty drive for a B2-family player: its b2Export/music
// folder isn't there yet.
func fakeB2Drive(t *testing.T) string {
	t.Helper()
	root := fakeDrive(t, 1<<30)
	if err := os.RemoveAll(filepath.Join(root, "hardfi")); err != nil {
		t.Fatal(err)
	}
	pipeline.Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if path != root {
			return nil, fmt.Errorf("opened %s, not the drive", path)
		}
		_, err := os.Stat(p.MusicPath(root))
		return &drive.Drive{Root: root, Music: p.MusicPath(root), Format: "msdos", Free: 1 << 30, Profile: p,
			MakeMusic: err != nil}, nil
	}
	return root
}

func TestAddToB2(t *testing.T) {
	lib := t.TempDir()
	makeFiles(t, lib,
		"Dido/No Angel/01 Here With Me.flac", "Dido/No Angel/02 Hunter.flac",
		"Now/Now 1/01 White Flag.mp3", "Now/Now 1/02 Hunter.m4a",
		"Bjork/Debut/01 Human Behaviour.aiff", "Bjork/Debut/02 Crying.ogg", "Bjork/Debut/03 Venus.wav",
	)
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{
		"01 Here With Me.flac": {Codec: "flac", Duration: time.Minute, Tags: probe.Tags{Title: "Here With Me", Artist: "Dido", Album: "No Angel", Track: 1}},
		"02 Hunter.flac":       {Codec: "flac", Duration: time.Minute, Tags: probe.Tags{Title: "Hunter", Artist: "Dido", Album: "No Angel", Track: 2}},
		"01 White Flag.mp3": {Codec: "mp3", Duration: time.Minute, Tags: probe.Tags{Title: "White Flag", Artist: "Dido",
			Album: "Now 1", AlbumArtist: "Various Artists", Compilation: true, Track: 1}},
		"02 Hunter.m4a": {Codec: "alac", Duration: time.Minute, Tags: probe.Tags{Title: "Hunter", Artist: "Björk",
			Album: "Now 1", AlbumArtist: "Various Artists", Compilation: true, Track: 2}},
		"01 Human Behaviour.aiff": {Codec: "pcm_s16be", SampleRate: 44100, Channels: 2, Duration: time.Minute,
			Tags: probe.Tags{Title: "Human Behaviour", Artist: "Björk", Album: "Debut", Track: 1}},
		"03 Venus.wav": {Codec: "pcm_f32le", SampleRate: 96000, Channels: 2, BitsPerSample: 32, Duration: time.Minute,
			Tags: probe.Tags{Title: "Venus as a Boy", Artist: "Björk", Album: "Debut", Track: 3}},
		"02 Crying.ogg": {Codec: "vorbis", Duration: time.Minute, Tags: probe.Tags{Title: "Crying", Artist: "Björk", Album: "Debut", Track: 2}},
	}})
	drv := fakeB2Drive(t)
	conv := &fakeConverter{}
	pipeline.Env.Converter = func(string, library.Prober) pipeline.Converter { return conv }

	out, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true, device: "b2"}, "")
	if err != nil || !strings.Contains(out, "Dido/No Angel  (2 tracks)\n") ||
		!strings.Contains(out, "Various Artists/Now 1  (2 tracks)\n") ||
		!strings.Contains(out, "Björk/Debut  (3 tracks)  (1 track converted to FLAC, 1 to MP3 320k, 1 to CD-quality WAV)\n") {
		t.Errorf("dry run: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(drv, "b2Export")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a dry run made the folders")
	}

	start := time.Now()
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, device: "b2"}, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if time.Since(start) > 400*time.Millisecond {
		t.Errorf("paused between tracks: %s", time.Since(start))
	}
	music := filepath.Join(drv, "b2Export", "music")
	for dir, want := range map[string][]string{
		"Dido/No Angel":         {"01 Here With Me.flac", "02 Hunter.flac"},
		"Various Artists/Now 1": {"01 Dido - White Flag.mp3", "02 Björk - Hunter.m4a"},
		"Björk/Debut":           {"01 Human Behaviour.flac", "02 Crying.mp3", "03 Venus as a Boy.wav"},
	} {
		if got := listAlbum(t, filepath.Join(music, filepath.FromSlash(dir))); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	targets := map[string]encode.Format{}
	for _, j := range conv.jobs {
		targets[filepath.Base(j.Source)] = j.Target.Format
	}
	if targets["01 Human Behaviour.aiff"] != encode.FLAC || targets["02 Crying.ogg"] != encode.MP3 ||
		targets["03 Venus.wav"] != encode.CDWAV || len(targets) != 3 {
		t.Errorf("converted %v", targets)
	}
	if !strings.Contains(out, "on the Brennan B2, B3, B3+ or BB1: USB Functions > Import USB C (on a B3 or BB1, with the drive in USB A: USB Functions > Browse USB A") || strings.Contains(out, "id file") {
		t.Errorf("\n%s", out)
	}
	// Added again: nothing to do.
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, device: "b2"}, "")
	if err != nil || !strings.Contains(out, "Nothing to add.") || strings.Contains(out, "has an") || strings.Contains(out, "older version") {
		t.Errorf("again: %v\n%s", err, out)
	}
	// --as mp3 still works.
	conv.jobs = nil
	if _, err := addRun(t, []string{filepath.Join(lib, "Dido")}, addFlags{to: drv, yes: true, device: "b2", as: "mp3", asSet: true,
		existing: "replace"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := listAlbum(t, filepath.Join(music, "Dido", "No Angel")); !slices.Equal(got, []string{"01 Here With Me.mp3", "02 Hunter.mp3"}) {
		t.Errorf("as mp3: %q", got)
	}
}

// A two-disc album with long names keeps each disc in its folder's name.
func TestAddToB2LongNames(t *testing.T) {
	lib := t.TempDir()
	long := strings.Repeat("Long ", 40)
	makeFiles(t, lib, "A/B/1-01 One.flac", "A/B/2-01 Two.flac")
	infos := map[string]probe.Info{}
	for i, name := range []string{"1-01 One.flac", "2-01 Two.flac"} {
		infos[name] = probe.Info{Codec: "flac", Duration: time.Minute, Tags: probe.Tags{Title: "T", Artist: long, Album: long,
			Track: 1, Disc: i + 1, DiscTotal: 2}}
	}
	fakeEnv(t, fakeProber{infos: infos})
	drv := fakeB2Drive(t)
	if out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, device: "b2"}, ""); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	artists := listAlbum(t, filepath.Join(drv, "b2Export", "music"))
	if len(artists) != 1 {
		t.Fatalf("%q", artists)
	}
	albums := listAlbum(t, filepath.Join(drv, "b2Export", "music", artists[0]))
	if len(albums) != 2 || !strings.HasSuffix(albums[0], " (Disc 1)") || !strings.HasSuffix(albums[1], " (Disc 2)") ||
		len(albums[0]) > 175 {
		t.Errorf("%q", albums)
	}
}

func TestAddDeviceFlags(t *testing.T) {
	drv := fakeB2Drive(t)
	for _, c := range []struct {
		f    addFlags
		want string
	}{
		{addFlags{to: drv, device: "b9"}, `--device "b9": use jb7, or b2`},
		{addFlags{to: drv, device: "b2", pause: time.Second, pauseSet: true}, "--pause is for the JB7"},
		{addFlags{to: drv, device: "b2", idFiles: "none", idFilesSet: true}, "--id-files is for the JB7"},
	} {
		if _, err := addRun(t, []string{t.TempDir()}, c.f, ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c.f, err)
		}
	}
	for _, name := range []string{"B2", "b3", "B3+", " bb1 ", ""} {
		if p, err := deviceFlag(name); err != nil || (p.ID != "b2" && name != "") || (name == "" && p.ID != "jb7") {
			t.Errorf("%q: %v %v", name, p.ID, err)
		}
	}
	// eject takes --device too: a fresh B2 stick, before any album.
	got := ejects(t, nil)
	var out strings.Builder
	if err := runEject(t.Context(), drv, "b2", &out, io.Discard); err != nil || len(*got) != 1 {
		t.Errorf("eject: %v %q\n%s", err, *got, out.String())
	}
	if err := runEject(t.Context(), drv, "b9", &out, io.Discard); err == nil {
		t.Error("ejected with a bad --device")
	}
	if newEjectCmd().Flags().Lookup("device") == nil {
		t.Error("eject has no --device")
	}
	// The flags are known to cobra.
	cmd := newAddCmd()
	for _, name := range []string{"device", "pause", "id-files", "as"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("no --%s", name)
		}
	}
}
