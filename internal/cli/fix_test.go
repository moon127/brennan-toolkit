package cli

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fixLibrary: a well-tagged album, a one-artist "compilation" with no year,
// and an album spelling its artist differently.
func fixLibrary(t *testing.T) (string, fakeProber) {
	root := t.TempDir()
	makeFiles(t, root,
		"Dido/No Angel/01 Here With Me.flac", "Dido/No Angel/02 Hunter.flac",
		"Dido/Life for Rent/01 White Flag.flac", "Dido/Life for Rent/02 Stoned.flac",
		"Moby/Play/01 Honey.flac",
	)
	tags := func(n int, artist, album string, year int, comp bool) probe.Info {
		return probe.Info{Codec: "flac", Duration: time.Minute, HasCover: true, Tags: probe.Tags{
			Track: n, Title: "t", Artist: artist, Album: album, Year: year, Compilation: comp}}
	}
	return root, fakeProber{infos: map[string]probe.Info{
		"01 Here With Me.flac": tags(1, "Dido", "No Angel", 1999, false),
		"02 Hunter.flac":       tags(2, "Dido", "No Angel", 1999, false),
		"01 White Flag.flac":   tags(1, "Dido", "Life for Rent", 0, true),
		"02 Stoned.flac":       tags(2, "Dido", "Life for Rent", 0, true),
		"01 Honey.flac":        tags(1, "moby", "Play", 1999, false),
	}}
}

func TestFixReport(t *testing.T) {
	root, p := fixLibrary(t)
	fakeEnv(t, p)
	makeFiles(t, root, "Moby/Play/02 Find My Baby.flac") // a plain MP3 to the fake prober: no tags
	code, out, errOut := run(t, []string{"fix", root}, nil)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"Various Artists – Life for Rent\n  " + filepath.Join("Dido", "Life for Rent") + "\n",
		"  - Marked as a compilation, but one artist's: it's marked \"part of a compilation\", but every track is by Dido",
		"  - No year: none of its tracks has a year",
		"Checked 3 albums: 2 albums to look at.",
		"  No year                                        1 album\n",
		"Moby – Play\n",
		"  - Track numbers missing, repeated or with gaps: 1 track of 2 has no track number\n",
		"  - Track titles only in the file names: 1 track of 2 has no title tag, so its title comes from its file name\n",
		"  Track titles only in the file names            1 album\n",
		"Nothing was changed.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "No Angel") {
		t.Errorf("No Angel has nothing wrong:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasSuffix(l, " ") {
			t.Errorf("trailing space: %q", l)
		}
	}
}

func TestFixOnlyAndJSON(t *testing.T) {
	root, p := fixLibrary(t)
	fakeEnv(t, p)
	code, out, errOut := run(t, []string{"fix", "--json", "--only", "no-year", root}, nil)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	var got jsonFix
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != 1 || got.Root != root || got.Albums != 3 || len(got.Problems) != 1 ||
		got.Problems[0].Kind != "no-year" || got.Problems[0].Title != "Life for Rent" ||
		got.Problems[0].Dir != filepath.Join(root, "Dido", "Life for Rent") {
		t.Errorf("%+v", got)
	}
	// Nothing of a kind: an empty list, not null.
	fakeEnv(t, p)
	if _, out, _ := run(t, []string{"fix", "--json", "--only", "no-tags", root}, nil); !strings.Contains(out, `"problems": []`) {
		t.Error(out)
	}
}

func TestFixNothingWrong(t *testing.T) {
	root, p := fixLibrary(t)
	fakeEnv(t, p)
	if _, out, _ := run(t, []string{"fix", "--only", "no-tags", root}, nil); out != "Checked 3 albums: none has those kinds of problem.\n" {
		t.Errorf("%q", out)
	}
	fakeEnv(t, p)
	if _, out, _ := run(t, []string{"fix", "--only", "no-tags", "--only", "no-cover-art", root}, nil); out != "Checked 3 albums: none has those kinds of problem.\n" {
		t.Errorf("%q", out)
	}
	fakeEnv(t, fakeProber{})
	empty := t.TempDir()
	if _, out, _ := run(t, []string{"fix", empty}, nil); out != "No albums found in "+empty+".\n" {
		t.Errorf("%q", out)
	}
}

func TestFixErrors(t *testing.T) {
	root, p := fixLibrary(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"fix"}, "say which folder to check"},
		{[]string{"fix", "--kind", "spotify", root}, `--kind "spotify": use one of`},
		{[]string{"fix", "--kind", "no-year", root}, `for kinds of problem, use --only`},
		{[]string{"fix", "--only", "no-year,typos", root}, `--only "typos": use one or more of no-tags, one-artist-compilation`},
		{[]string{"fix", filepath.Join(root, "nowhere")}, "can't open"},
	} {
		fakeEnv(t, p)
		code, out, errOut := run(t, c.args, nil)
		if code != 1 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: code %d, stdout %q, stderr %q; want %q", c.args, code, out, errOut, c.want)
		}
	}
	fakeEnv(t, p)
	env.find = func(string) (ffmpeg.Tools, error) { return ffmpeg.Tools{}, ffmpeg.ErrNotFound }
	if code, _, errOut := run(t, []string{"fix", root}, nil); code != 1 || !strings.Contains(errOut, "brew install ffmpeg") {
		t.Errorf("no ffprobe: code %d, %q", code, errOut)
	}
	fakeEnv(t, fakeProber{errs: map[string]error{"01 Honey.flac": probe.ErrCantRun}})
	if code, _, errOut := run(t, []string{"fix", root}, nil); code != 1 || !strings.Contains(errOut, "won't run") {
		t.Errorf("ffprobe fails: code %d, %q", code, errOut)
	}
}

// Tracks that can't be read are counted, so an all-clear isn't trusted blindly.
func TestFixUnreadable(t *testing.T) {
	root, p := fixLibrary(t)
	p.errs = map[string]error{"01 Here With Me.flac": errors.New("bad")}
	fakeEnv(t, p)
	_, out, _ := run(t, []string{"fix", "--only", "no-tags", root}, nil)
	if out != "Checked 3 albums: none has those kinds of problem.\n1 track couldn't be read, so it wasn't checked: run brennan scan to see which.\n" {
		t.Errorf("%q", out)
	}
	p.errs["02 Hunter.flac"] = errors.New("bad")
	fakeEnv(t, p)
	if _, out, _ = run(t, []string{"fix", root}, nil); !strings.HasSuffix(out, "the program you keep your music in.\n2 tracks couldn't be read, so they weren't checked: run brennan scan to see which.\n") {
		t.Errorf("%q", out)
	}
	fakeEnv(t, p)
	_, out, _ = run(t, []string{"fix", "--json", root}, nil)
	var got jsonFix
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Unread != 2 {
		t.Errorf("%v %+v", err, got)
	}
}

func TestRelDir(t *testing.T) {
	root := filepath.Join(t.TempDir(), "music")
	if got := relDir(root, root); got != "." {
		t.Error(got)
	}
	if other := filepath.Join(filepath.Dir(root), "other"); relDir(root, other) != other {
		t.Error("a folder outside the root isn't shown whole")
	}
}
