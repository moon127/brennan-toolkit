package shrink

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// With CopyRest, everything not converted is copied as it is, and the album
// folder's other files too: a complete library in Out (D49).
func TestCopyRestPlans(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "2.m4a": aac, "3.mp3": mp3, "4.flac": flac, "5.wav": float,
		"6.m4p": aac})
	a.Tracks[5].Protected = true
	for name, body := range map[string]string{"cover.jpg": "jpeg", "booklet.pdf": "pdf", ".DS_Store": "x", "Thumbs.db": "x"} {
		if err := os.WriteFile(filepath.Join(a.Dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(a.Dir, "Scans"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lib")
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Out: out, CopyRest: true}
	p := Make([]*library.Album{a, a}, o) // an album twice: its folder's files planned once
	var conv, copied, others []string
	for _, j := range p.Jobs {
		switch {
		case j.Other:
			others = append(others, filepath.Base(j.Out))
		case j.Copy:
			copied = append(copied, filepath.Base(j.Out))
			if j.Estimate != j.Track.Size {
				t.Errorf("%s: estimate %d, size %d", j.Out, j.Estimate, j.Track.Size)
			}
		default:
			conv = append(conv, filepath.Base(j.Out))
		}
	}
	if got := strings.Join(conv, " "); got != "1.flac" {
		t.Errorf("converted: %s", got)
	}
	// AAC, MP3, a FLAC already, and floating-point WAV FLAC can't keep exactly.
	if got := strings.Join(copied, " "); got != "2.m4a 3.mp3 4.flac 5.wav" {
		t.Errorf("copied: %s", got)
	}
	if got := strings.Join(others, " "); got != "booklet.pdf cover.jpg" {
		t.Errorf("others: %s", got)
	}
	// Protected tracks are still left out; the second listing of the album
	// clashes with the first, as any same-named copy would.
	if len(p.Left) == 0 || !strings.Contains(p.Left[0].Reason, "copy-protected") {
		t.Errorf("left: %+v", p.Left)
	}

	// Without CopyRest, none of it.
	o.CopyRest = false
	if p := Make([]*library.Album{a}, o); len(p.Jobs) != 1 {
		t.Errorf("without CopyRest: %s", names(p.Jobs))
	}
}

// Copies already there are left, and counted; a same name is left out.
func TestCopyRestDoneAndClash(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "1.flac": flac, "2.mp3": mp3})
	if err := os.WriteFile(filepath.Join(a.Dir, "cover.jpg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lib")
	dst := filepath.Join(out, "Artist", "Album")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	// Copies there already: the same size as the originals (the tracks say
	// 1000 bytes; cover.jpg is 4), but booklet.pdf differs.
	if err := os.WriteFile(filepath.Join(a.Dir, "booklet.pdf"), []byte("pdf!"), 0o644); err != nil {
		t.Fatal(err)
	}
	for n, size := range map[string]int{"2.mp3": 1000, "cover.jpg": 4, "booklet.pdf": 9} {
		if err := os.WriteFile(filepath.Join(dst, n), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Out: out, CopyRest: true}
	p := Make([]*library.Album{a}, o)
	if len(p.Done) != 1 || p.DoneOther != 1 {
		t.Errorf("done: %d tracks, %d others", len(p.Done), p.DoneOther)
	}
	// 1.flac is copied first (sorted), so 1.wav's FLAC would take its name.
	if names(p.Jobs) != "1.flac>1.flac" || len(p.Left) != 2 || !strings.Contains(p.Left[0].Reason, "same name as 1.flac's") ||
		filepath.Base(p.Left[1].Path) != "booklet.pdf" || !strings.Contains(p.Left[1].Reason, "a different file with its name") {
		t.Errorf("jobs %s, left %+v", names(p.Jobs), p.Left)
	}
}

// A copy is made, checked, dated as its original, and the original is left.
func TestCopyRestRuns(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "2.m4a": aac})
	old := time.Date(2005, 11, 21, 12, 0, 0, 0, time.UTC)
	src := filepath.Join(a.Dir, "2.m4a")
	if err := os.Chtimes(src, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.Dir, "cover.jpg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lib")
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Out: out, CopyRest: true}
	p := Make([]*library.Album{a}, o)
	conv := &fakeConv{}
	rs := Run(context.Background(), conv, p.Jobs, o, 2, nil)
	for i, r := range rs {
		if r.Err != nil || r.Deleted {
			t.Errorf("%s: %+v", p.Jobs[i].Out, r)
		}
	}
	dst := filepath.Join(out, "Artist", "Album")
	if read(t, filepath.Join(dst, "2.m4a")) != "2.m4a" || read(t, filepath.Join(dst, "cover.jpg")) != "jpeg" ||
		read(t, filepath.Join(dst, "1.flac")) != "converted" {
		t.Error("copies")
	}
	if st, err := os.Stat(filepath.Join(dst, "2.m4a")); err != nil || !st.ModTime().Equal(old) {
		t.Errorf("date: %v %v", st.ModTime(), err)
	}
	if read(t, src) != "2.m4a" || len(conv.encoded) != 1 {
		t.Errorf("original or encodes: %v", conv.encoded)
	}
	if len(partials(t, dst)) != 0 {
		t.Error(partials(t, dst))
	}
}

// What goes wrong in a copy leaves nothing half-made, and the original as it was.
func TestCopyFailures(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"2.m4a": aac})
	out := filepath.Join(t.TempDir(), "lib")
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Out: out, CopyRest: true}
	p := Make([]*library.Album{a}, o)
	j := p.Jobs[0]
	dst := filepath.Join(out, "Artist", "Album")

	// Cancelled.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := copyOne(ctx, j); !errors.Is(r.Err, context.Canceled) {
		t.Errorf("cancelled: %v", r.Err)
	}
	// A copy that doesn't read back the same (the original changed meanwhile).
	if _, err := copyChecked(context.Background(), j.Track.Path, filepath.Join(t.TempDir(), "x")); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("2.m4b"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { readBack = os.Open })
	readBack = func(string) (*os.File, error) { return os.Open(other) }
	_, err := copyChecked(context.Background(), j.Track.Path, filepath.Join(t.TempDir(), "y"))
	readBack = func(string) (*os.File, error) { return nil, os.ErrPermission }
	_, err2 := copyChecked(context.Background(), j.Track.Path, filepath.Join(t.TempDir(), "z"))
	readBack = os.Open
	if !errors.Is(err, ErrNotSame) || !errors.Is(err2, os.ErrPermission) {
		t.Errorf("not the same: %v; can't read back: %v", err, err2)
	}
	// The original is gone.
	gone := j
	gone.Track = &library.Track{Path: filepath.Join(a.Dir, "nope.m4a")}
	if r := copyOne(context.Background(), gone); r.Err == nil {
		t.Error("copied a missing file")
	}
	// Its name was taken meanwhile.
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(j.Out, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := copyOne(context.Background(), j); !errors.Is(r.Err, ErrAppeared) || read(t, j.Out) != "other" {
		t.Errorf("taken: %v", r.Err)
	}
	// A folder that can't be made.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	j.Out = filepath.Join(blocked, "a", "2.m4a")
	if r := copyOne(context.Background(), j); r.Err == nil {
		t.Error("made a folder inside a file")
	}
	if len(partials(t, dst)) != 0 || read(t, filepath.Join(a.Dir, "2.m4a")) != "2.m4a" {
		t.Error("left something behind, or changed the original")
	}
}

// Disc folders' files, folders with no music (Scans), and links are copied;
// hidden files aren't; nor are folders beside the albums in the folder shrunk,
// only its own files; and every copy-protected track is listed.
func TestCopyRestFolders(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Artist", "Album")
	write := func(rel, body string) string {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cd1 := write("Artist/Album/CD1/01.mp3", "a")
	cd2 := write("Artist/Album/CD2/01.mp3", "b")
	other := write("Artist/Album/Bonus/01.mp3", "c") // another album, inside this one's folder
	drm := write("Artist/Album/CD2/02.m4v", "d")
	for _, rel := range []string{"Artist/Album/cover.jpg", "Artist/Album/CD1/disc.jpg", "Artist/Album/Scans/front.jpg",
		"Artist/Album/Scans/inner/back.jpg", "Artist/Album/.hidden", "Artist/Album/Scans/.DS_Store",
		"Artist/Album/.git/x", "Artist/Album/CD2/Thumbs.db", "readme.txt", "Podcasts/x.txt"} {
		write(rel, "x")
	}
	linked := os.Symlink(filepath.Join(root, "readme.txt"), filepath.Join(album, "linked.txt")) == nil // Windows may refuse
	mk := func(p string) *library.Track {
		return &library.Track{Path: p, Name: filepath.Base(p), Size: 1, Info: mp3}
	}
	a := &library.Album{Dir: album, Tracks: []*library.Track{mk(cd1), mk(cd2), {Path: drm, Name: "02.m4v", Protected: true}}}
	bonus := &library.Album{Dir: filepath.Dir(other), Tracks: []*library.Track{mk(other)}}
	loose := &library.Album{Dir: root, Tracks: []*library.Track{mk(write("loose.mp3", "e"))}}
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root,
		Out: filepath.Join(t.TempDir(), "lib"), CopyRest: true}
	p := Make([]*library.Album{a, bonus, loose}, o)
	var got []string
	for _, j := range p.Jobs {
		if j.Other {
			r, _ := filepath.Rel(root, j.Track.Path)
			got = append(got, filepath.ToSlash(r))
		}
	}
	slices.Sort(got)
	want := "Artist/Album/CD1/disc.jpg Artist/Album/Scans/front.jpg Artist/Album/Scans/inner/back.jpg Artist/Album/cover.jpg "
	if linked {
		want += "Artist/Album/linked.txt "
	}
	want += "readme.txt"
	if strings.Join(got, " ") != want {
		t.Errorf("others:\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	if len(p.Left) != 1 || p.Left[0].Path != drm {
		t.Errorf("left: %+v", p.Left)
	}
	// A folder that can't be read is listed.
	if runtime.GOOS != "windows" {
		locked := filepath.Join(album, "Scans", "inner")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		p := Make([]*library.Album{a}, o)
		if !slices.ContainsFunc(p.Left, func(l LeftOut) bool { return l.Path == locked }) {
			t.Errorf("unreadable folder not listed: %+v", p.Left)
		}
	}
}
