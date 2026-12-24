package fix

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// fakeFiles stands in for files: their details by path, which the writer
// changes as tagwrite would. A file's state is its tags and cover; Undo
// carries the states before and after, as tagwrite's hashes do.
type fakeFiles struct {
	info      map[string]probe.Info
	prev      map[string]probe.Info
	fail      map[string]error // Write fails for these
	pictures  map[string][]byte
	writes    []tagwrite.Edit
	onProbe   func(path string)
	onCommit  func(path string) // just before commit
	onWrite   func(path string) // after it, just before the file is replaced
	failAfter error             // returned after the change was made
	reverts   int
}

func newFakeFiles(info map[string]probe.Info) *fakeFiles {
	return &fakeFiles{info: info, prev: map[string]probe.Info{}, pictures: map[string][]byte{}}
}

func state(i probe.Info) []byte { return fmt.Appendf(nil, "%+v %v", i.Tags, i.HasCover) }

func (f *fakeFiles) Probe(_ context.Context, path string) (probe.Info, error) {
	if f.onProbe != nil {
		f.onProbe(path)
	}
	i, ok := f.info[path]
	if !ok {
		return probe.Info{}, errors.New("no such file")
	}
	return i, nil
}

func (f *fakeFiles) Write(_ context.Context, path string, in probe.Info, e tagwrite.Edit, commit func(tagwrite.Undo) error) (tagwrite.Undo, probe.Info, error) {
	if err := f.fail[path]; err != nil {
		return tagwrite.Undo{}, probe.Info{}, err
	}
	out := in
	for _, c := range e.Changes {
		setTag(&out.Tags, c.Field, c.Value)
	}
	u := tagwrite.Undo{Before: state(in), After: state(out)}
	if e.Cover != "" || e.RemoveCover {
		out.HasCover = e.Cover != ""
		u.After = state(out)
		if in.HasCover {
			u.Removed = append(u.Removed, tagwrite.Item{Kind: "picture", Data: f.pictures[path]})
		}
	}
	if f.onCommit != nil {
		f.onCommit(path)
	}
	if err := commit(u); err != nil {
		return tagwrite.Undo{}, probe.Info{}, err
	}
	if f.onWrite != nil {
		f.onWrite(path)
	}
	if f.failAfter != nil {
		f.prev[path], f.info[path] = in, out // it happened, though it said not
		return tagwrite.Undo{}, probe.Info{}, f.failAfter
	}
	f.writes = append(f.writes, e)
	f.prev[path], f.info[path] = in, out
	return u, out, nil
}

func (f *fakeFiles) Revert(_ context.Context, path string, u tagwrite.Undo, dir string) error {
	f.reverts++
	i, ok := f.info[path]
	switch {
	case !ok:
		return errors.New("it can't be read")
	case string(state(i)) == string(u.Before):
		return nil
	case string(state(i)) != string(u.After):
		return tagwrite.ErrChangedSince
	}
	for _, it := range u.Removed {
		if b, err := os.ReadFile(filepath.Join(dir, it.File)); err != nil || it.Data != nil || string(b) != string(f.pictures[path]) {
			return fmt.Errorf("the kept picture %q: %w", it.File, err)
		}
	}
	f.info[path] = f.prev[path]
	return nil
}

// setTag is tagwrite's own setting, for the fake.
func setTag(t *probe.Tags, f tagwrite.Field, v string) {
	switch f {
	case tagwrite.Artist:
		t.Artist = v
	case tagwrite.AlbumArtist:
		t.AlbumArtist = v
	case tagwrite.Compilation:
		t.Compilation = v != ""
	case tagwrite.Year:
		t.Year = map[string]int{"1965": 1965}[v]
	}
}

func flac(tags probe.Tags) probe.Info {
	return probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1, Tags: tags}
}

func touch(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("audio "+filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplyAndUndo(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	logs := filepath.Join(t.TempDir(), "Fix log")
	backup := filepath.Join(t.TempDir(), "Backup")
	a1, a2 := filepath.Join(root, "Help", "01.flac"), filepath.Join(root, "Help", "02.flac")
	b1 := filepath.Join(root, "Other", "01.flac")
	wav := filepath.Join(root, "Other", "02.wav")
	touch(t, a1, a2, b1, wav)
	withCover := flac(probe.Tags{})
	withCover.HasCover = true
	files := newFakeFiles(map[string]probe.Info{
		a1:  flac(probe.Tags{Artist: "Beatles", Compilation: true}),
		a2:  flac(probe.Tags{Artist: "The Beatles", Compilation: true}),
		b1:  withCover,
		wav: {Codec: "pcm_s16le", Format: "wav", AudioStreams: 1},
	})
	files.pictures[b1] = []byte("old cover")
	// Each file's entry is on disk, pending, before the file is replaced.
	var onDisk []Status
	files.onWrite = func(path string) {
		l, _, _ := Logs(logs)
		if len(l) == 1 && len(l[0].Files) > 0 {
			onDisk = append(onDisk, l[0].Files[len(l[0].Files)-1].Status)
		}
	}
	ap := Applier{Writer: files, Probe: files, LogDir: logs, Root: root, Backup: backup,
		Now: func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC) }}
	fix := []tagwrite.Change{{Field: tagwrite.Artist, Value: "The Beatles"}, {Field: tagwrite.Compilation}}
	var seen []string
	l, err := ap.Apply(ctx, []FileChange{
		{Path: a1, Album: "Help", Edit: tagwrite.Edit{Changes: fix}},
		{Path: a2, Album: "Help", Edit: tagwrite.Edit{Changes: fix}},
		{Path: b1, Album: "Other", Edit: tagwrite.Edit{Cover: "/new.jpg", Changes: []tagwrite.Change{{Field: tagwrite.Year, Value: "1965"}}}},
		{Path: wav, Album: "Other", Edit: tagwrite.Edit{Changes: fix}},
		{Path: filepath.Join(root, "gone.flac"), Album: "Other", Edit: tagwrite.Edit{Changes: fix}},
	}, func(_ int, f LogFile) { seen = append(seen, string(f.Status)) })
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(seen, " "); got != "changed changed changed skipped failed" {
		t.Errorf("statuses %s", got)
	}
	if got := fmt.Sprint(onDisk); got != "[pending pending pending]" {
		t.Errorf("entries on disk at commit: %s", got)
	}
	// Only what differs is changed and logged.
	if got := l.Files[1].Changes; len(got) != 1 || got[0].Field != tagwrite.Compilation || got[0].Old != "1" || got[0].New != "" {
		t.Errorf("second file's changes %+v", got)
	}
	// The old cover is kept beside the log, not in it.
	if c, u := l.Files[2].Cover, l.Files[2].Undo; c == nil || c.New != "/new.jpg" || u == nil || len(u.Removed) != 1 ||
		u.Removed[0].File != fmt.Sprintf("%x.picture", sha256.Sum256([]byte("old cover"))) || u.Removed[0].Data != nil {
		t.Errorf("cover log %+v, undo %+v", c, u)
	}
	if b, err := os.ReadFile(filepath.Join(l.Dir(), l.Files[2].Undo.Removed[0].File)); err != nil || string(b) != "old cover" {
		t.Errorf("kept picture %q %v", b, err)
	}
	if !strings.Contains(l.Files[3].Error, "WAV") || !strings.Contains(l.Files[4].Error, "no longer there") {
		t.Errorf("errors %q, %q", l.Files[3].Error, l.Files[4].Error)
	}
	if l.Count(Changed) != 3 || strings.Join(l.Albums(), ",") != "Help,Other" {
		t.Errorf("count %d, albums %v", l.Count(Changed), l.Albums())
	}
	// Backed up under their place in the library, before changing.
	// Backed up into the run's own folder, under their place in the library.
	run := filepath.Join(backup, "2026-12-24 10.00.00")
	if b, err := os.ReadFile(filepath.Join(run, "Help", "01.flac")); err != nil || string(b) != "audio 01.flac" || l.Backup != run {
		t.Errorf("backup %q, %v, %s", b, err, l.Backup)
	}
	if l.Files[0].Backup != filepath.Join(run, "Help", "01.flac") {
		t.Errorf("backup logged as %q", l.Files[0].Backup)
	}
	if _, err := os.Stat(filepath.Join(run, "Other", "02.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a skipped file was backed up")
	}

	// The log was saved, and reads back.
	read, bad, err := Logs(logs)
	if err != nil || len(bad) != 0 || len(read) != 1 || len(read[0].Files) != 5 || read[0].Root != root ||
		read[0].Backup != run || read[0].Version != logVersion {
		t.Fatalf("logs %+v, %v, %v", read, bad, err)
	}
	if filepath.Base(read[0].Dir()) != "2026-12-24 10.00.00" {
		t.Errorf("run folder %s", read[0].Dir())
	}

	// A later change to one file: undoing leaves it alone.
	later := files.info[a2]
	later.Tags.Artist = "Fab Four"
	files.info[a2] = later
	var undone []string
	if err := ap.Undo(ctx, read[0], []string{"Help"}, func(f LogFile) { undone = append(undone, string(f.Status)) }); err != nil {
		t.Fatal(err)
	}
	if strings.Join(undone, " ") != "undone not-undone" {
		t.Errorf("undo statuses %v", undone)
	}
	if got := files.info[a1].Tags; got.Artist != "Beatles" || !got.Compilation {
		t.Errorf("a1 after undo %+v", got)
	}
	if files.info[b1].Tags.Year != 1965 {
		t.Error("an album not asked for was undone")
	}
	// The rest, then, and the one that failed is tried again.
	later.Tags.Artist = "The Beatles"
	files.info[a2] = later
	if err := ap.Undo(ctx, read[0], nil, nil); err != nil {
		t.Fatal(err)
	}
	if files.info[b1].HasCover != true || files.info[b1].Tags.Year != 0 || files.info[a2].Tags.Artist != "The Beatles" || !files.info[a2].Tags.Compilation {
		t.Errorf("after undo: %+v, %+v", files.info[b1], files.info[a2])
	}
	again, _ := ReadLog(read[0].Dir())
	if again.Count(Undone) != 3 || len(again.Albums()) != 0 {
		t.Errorf("log after undo %+v", again.Files)
	}
	// Nothing left to undo.
	n := files.reverts
	if err := ap.Undo(ctx, again, nil, nil); err != nil || files.reverts != n {
		t.Errorf("undid again: %v", err)
	}
}

func TestApplyEdges(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	p := filepath.Join(root, "a.flac")
	touch(t, p)
	newFiles := func() *fakeFiles {
		i := flac(probe.Tags{Artist: "A"})
		i.HasCover = true
		return newFakeFiles(map[string]probe.Info{p: i})
	}
	change := []FileChange{{Path: p, Edit: tagwrite.Edit{Changes: []tagwrite.Change{{Field: tagwrite.Artist, Value: "B"}}}}}
	apply := func(t *testing.T, ap Applier, c []FileChange) *Log {
		t.Helper()
		if ap.LogDir == "" {
			ap.LogDir = t.TempDir()
		}
		ap.Root = root
		l, err := ap.Apply(ctx, c, nil)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	t.Run("already right", func(t *testing.T) {
		f := newFiles()
		l := apply(t, Applier{Writer: f, Probe: f}, []FileChange{{Path: p, Edit: tagwrite.Edit{Changes: []tagwrite.Change{{Field: tagwrite.Artist, Value: "A"}}}}})
		if l.Files[0].Status != Skipped || len(f.writes) != 0 {
			t.Errorf("%+v", l.Files)
		}
	})
	t.Run("changed since the check", func(t *testing.T) {
		// Proposed when the artist was "Z": it's "A" now, so it's left.
		f := newFiles()
		c := []FileChange{{Path: p, Was: map[tagwrite.Field]string{tagwrite.Artist: "Z"},
			Edit: tagwrite.Edit{Changes: []tagwrite.Change{{Field: tagwrite.Artist, Value: "B"}}}}}
		l := apply(t, Applier{Writer: f, Probe: f}, c)
		if l.Files[0].Status != Skipped || l.Files[0].Error != changedSince || len(f.writes) != 0 || len(l.Files[0].Changes) != 0 {
			t.Errorf("%+v", l.Files)
		}
		// As proposed, or already the new value: written (or skipped as done).
		c[0].Was[tagwrite.Artist] = "A"
		if l := apply(t, Applier{Writer: f, Probe: f}, c); l.Files[0].Status != Changed {
			t.Errorf("%+v", l.Files)
		}
		if l := apply(t, Applier{Writer: f, Probe: f}, c); l.Files[0].Status != Skipped || l.Files[0].Error != "it already has these tags" {
			t.Errorf("%+v", l.Files)
		}
	})
	t.Run("write fails", func(t *testing.T) {
		f := newFiles()
		f.fail = map[string]error{p: errors.New("check failed")}
		l := apply(t, Applier{Writer: f, Probe: f}, change)
		if l.Files[0].Status != Failed || l.Files[0].Error != "check failed" || len(l.Albums()) != 0 {
			t.Errorf("%+v", l.Files)
		}
	})
	t.Run("not writable", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("read-only works differently")
		}
		f := newFiles()
		ro := filepath.Join(t.TempDir(), "ro.flac")
		touch(t, ro)
		_ = os.Chmod(ro, 0o444)
		f.info[ro] = f.info[p]
		c := []FileChange{{Path: ro, Edit: change[0].Edit}}
		ap := Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: filepath.Dir(ro)}
		l, err := ap.Apply(ctx, c, nil)
		if err != nil || l.Files[0].Status != Skipped || !strings.Contains(l.Files[0].Error, "read-only") || len(f.writes) != 0 {
			t.Errorf("%+v %v", l.Files, err)
		}
	})
	t.Run("changed while backing up", func(t *testing.T) {
		f := newFiles()
		f.onProbe = func(string) {
			later := time.Now().Add(time.Hour)
			_ = os.Chtimes(p, later, later)
		}
		l := apply(t, Applier{Writer: f, Probe: f}, change)
		if l.Files[0].Status != Failed || !strings.Contains(l.Files[0].Error, "changed while") || len(f.writes) != 0 {
			t.Errorf("%+v", l.Files)
		}
	})
	t.Run("the log can't be saved before the change", func(t *testing.T) {
		f := newFiles()
		dir := t.TempDir()
		f.onCommit = func(string) { _ = os.RemoveAll(dir) }
		ap := Applier{Writer: f, Probe: f, LogDir: dir, Root: root}
		if _, err := ap.Apply(ctx, change, nil); err == nil || !strings.Contains(err.Error(), "log can't be saved") || len(f.writes) != 0 {
			t.Errorf("err %v, writes %d", err, len(f.writes))
		}
	})
	t.Run("the old cover can't be kept", func(t *testing.T) {
		f := newFiles()
		f.pictures[p] = []byte("pic")
		dir := t.TempDir()
		ap := Applier{Writer: f, Probe: f, LogDir: dir, Root: root}
		f.onCommit = func(string) {
			runs, _ := os.ReadDir(dir)
			_ = os.Mkdir(filepath.Join(dir, runs[0].Name(), fmt.Sprintf("%x.picture.new", sha256.Sum256([]byte("pic")))), 0o700) // in the way
		}
		if _, err := ap.Apply(ctx, []FileChange{{Path: p, Edit: tagwrite.Edit{RemoveCover: true}}}, nil); err == nil ||
			!strings.Contains(err.Error(), "cover art couldn't be kept") || len(f.writes) != 0 {
			t.Errorf("err %v", err)
		}
	})
	t.Run("a pending change is undone either way", func(t *testing.T) {
		f := newFiles()
		ap := Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: root}
		l := apply(t, ap, change)
		l.Files[0].Status = Pending // as if the run stopped before the file was replaced
		f.info[p] = f.prev[p]
		if err := ap.Undo(ctx, l, nil, nil); err != nil || l.Files[0].Status != Undone {
			t.Errorf("%+v %v", l.Files, err)
		}
	})
	t.Run("backup can't be made", func(t *testing.T) {
		f := newFiles()
		block := filepath.Join(t.TempDir(), "file")
		touch(t, block)
		l := apply(t, Applier{Writer: f, Probe: f, Backup: filepath.Join(block, "sub")}, change)
		if l.Files[0].Status != Failed || !strings.Contains(l.Files[0].Error, "backed up") || len(f.writes) != 0 {
			t.Errorf("%+v", l.Files)
		}
	})
	t.Run("backup of a file outside the folder", func(t *testing.T) {
		f := newFiles()
		out := filepath.Join(t.TempDir(), "a.flac")
		touch(t, out)
		f.info[out] = f.info[p]
		l := apply(t, Applier{Writer: f, Probe: f, Backup: t.TempDir()}, []FileChange{{Path: out, Edit: change[0].Edit}})
		if l.Files[0].Status != Failed || !strings.Contains(l.Files[0].Error, "isn't in") {
			t.Errorf("%+v", l.Files)
		}
	})
	t.Run("each run backs up into its own folder", func(t *testing.T) {
		f := newFiles()
		backup, logs := t.TempDir(), t.TempDir()
		l1 := apply(t, Applier{Writer: f, Probe: f, Backup: backup, LogDir: logs}, change)
		touch(t, p) // the same name, other music, and its tags as before
		f.info[p] = newFiles().info[p]
		l2 := apply(t, Applier{Writer: f, Probe: f, Backup: backup, LogDir: logs}, change)
		if l1.Files[0].Backup == l2.Files[0].Backup || l2.Files[0].Status != Changed {
			t.Errorf("%+v\n%+v", l1.Files[0], l2.Files[0])
		}
		// A backup can't be made over something already there.
		_ = os.MkdirAll(filepath.Dir(l2.Files[0].Backup), 0o755)
		f.info[p] = newFiles().info[p]
		ap := Applier{Writer: f, Probe: f, Backup: backup, LogDir: logs, Root: root,
			Now: func() time.Time { return l2.Started }}
		l3, _ := ap.Apply(ctx, change, nil)
		if l3.Files[0].Status != Changed { // its own run folder: " 2"
			t.Errorf("%+v", l3.Files[0])
		}
	})
	t.Run("a backup path in another case", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("Linux names are case-sensitive; Windows paths compare without case")
		}
		f := newFiles()
		backup := t.TempDir()
		ap := Applier{Writer: f, Probe: f, Backup: backup, LogDir: t.TempDir(), Root: strings.ToUpper(root)}
		l, err := ap.Apply(ctx, change, nil)
		if err != nil || l.Files[0].Status != Failed || !strings.Contains(l.Files[0].Error, "different case") {
			t.Errorf("%+v %v", l.Files, err)
		}
		if entries, _ := os.ReadDir(backup); len(entries) != 0 {
			t.Errorf("made %v", entries)
		}
	})
	t.Run("a backup reached through a link into the library", func(t *testing.T) {
		f := newFiles()
		link := filepath.Join(t.TempDir(), "b")
		if err := os.Symlink(root, link); err != nil {
			t.Skip("no symlinks")
		}
		if _, err := (Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: root, Backup: filepath.Join(link, "x")}).Apply(ctx, change, nil); err == nil {
			t.Error("allowed")
		}
	})
	t.Run("a change that failed after its undo was saved is still undone", func(t *testing.T) {
		f := newFiles()
		f.failAfter = errors.New("rename said no")
		ap := Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: root}
		l := apply(t, ap, change)
		if l.Files[0].Status != Failed || l.Files[0].Undo == nil || len(l.Albums()) != 1 {
			t.Fatalf("%+v", l.Files[0])
		}
		if err := ap.Undo(ctx, l, nil, nil); err != nil || l.Files[0].Status != Undone {
			t.Errorf("%+v %v", l.Files[0], err)
		}
	})
	t.Run("backup inside the library", func(t *testing.T) {
		f := newFiles()
		if _, err := (Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: root, Backup: filepath.Join(root, "b")}).Apply(ctx, change, nil); err == nil {
			t.Error("a backup inside the library was allowed")
		}
	})
	t.Run("log can't be started", func(t *testing.T) {
		f := newFiles()
		block := filepath.Join(t.TempDir(), "file")
		touch(t, block)
		if _, err := (Applier{Writer: f, Probe: f, LogDir: block, Root: root}).Apply(ctx, change, nil); err == nil || len(f.writes) != 0 {
			t.Errorf("err %v, writes %d", err, len(f.writes))
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		f := newFiles()
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		ap := Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: root}
		if _, err := ap.Apply(cctx, change, nil); !errors.Is(err, context.Canceled) || len(f.writes) != 0 {
			t.Errorf("err %v", err)
		}
		l := apply(t, ap, change)
		if err := ap.Undo(cctx, l, nil, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("undo err %v", err)
		}
	})
	t.Run("two runs in the same second", func(t *testing.T) {
		f := newFiles()
		dir := t.TempDir()
		now := func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
		ap := Applier{Writer: f, Probe: f, LogDir: dir, Root: root, Now: now}
		l1, _ := ap.Apply(ctx, change, nil)
		f2 := newFiles()
		ap.Writer, ap.Probe = f2, f2
		l2, _ := ap.Apply(ctx, change, nil)
		if l1.Dir() == l2.Dir() || filepath.Base(l2.Dir()) != "2026-01-01 00.00.00 2" {
			t.Errorf("dirs %s, %s", l1.Dir(), l2.Dir())
		}
		// A run that changes nothing leaves no log.
		l3, err := ap.Apply(ctx, change, nil) // f2's file has these tags now
		if err != nil || l3.Dir() != "" || l3.Files[0].Status != Skipped {
			t.Errorf("%v %q %+v", err, l3.Dir(), l3.Files)
		}
		if logs, _, _ := Logs(dir); len(logs) != 2 {
			t.Errorf("%d logs", len(logs))
		}
	})
	t.Run("undo of an unreadable file, and a log that can't be saved", func(t *testing.T) {
		f := newFiles()
		ap := Applier{Writer: f, Probe: f, LogDir: t.TempDir(), Root: root}
		l := apply(t, ap, change)
		delete(f.info, p)
		if err := ap.Undo(ctx, l, nil, nil); err != nil || l.Files[0].Status != NotUndone || !strings.Contains(l.Files[0].Error, "can't be read") {
			t.Errorf("%+v %v", l.Files, err)
		}
		_ = os.RemoveAll(l.Dir())
		if err := ap.Undo(ctx, l, nil, nil); err == nil || !strings.Contains(err.Error(), "log can't be saved") {
			t.Errorf("err %v", err)
		}
	})
}

func TestLogs(t *testing.T) {
	dir := t.TempDir()
	if l, bad, err := Logs(filepath.Join(dir, "none")); err != nil || l != nil || bad != nil {
		t.Errorf("missing dir: %v %v %v", l, bad, err)
	}
	// Newest first; damaged logs, and those from a newer version, are named.
	for i, d := range []string{"old", "new", "bad", "newer"} {
		l, err := newLog(dir, "/m", "", time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		switch d {
		case "bad":
			if err := os.WriteFile(filepath.Join(l.Dir(), logFile), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		case "newer":
			l.Version = logVersion + 1
			if err := l.saveHeader(); err != nil {
				t.Fatal(err)
			}
		}
	}
	touch(t, filepath.Join(dir, "stray file"))
	logs, bad, err := Logs(dir)
	if err != nil || len(logs) != 2 || !logs[0].Started.After(logs[1].Started) || strings.Join(bad, ",") != "2026-01-03 00.00.00,2026-01-04 00.00.00" {
		t.Errorf("logs %+v %v %v", logs, bad, err)
	}
	if _, err := ReadLog(filepath.Join(dir, "2026-01-04 00.00.00")); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("err %v", err)
	}
	if _, err := ReadLog(filepath.Join(dir, "none")); err == nil {
		t.Error("read a missing log")
	}
	if LogDir("/s") != filepath.Join("/s", "Fix log") {
		t.Error(LogDir("/s"))
	}
	if _, _, err := Logs(filepath.Join(dir, "stray file")); err == nil {
		t.Error("a file read as a log folder")
	}
}

func TestWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator)+"Music", "Library")
	for _, c := range []struct {
		p    string
		want bool
	}{
		{root, true},
		{filepath.Join(root, "a", "b.flac"), true},
		{filepath.Join(root+"2", "b.flac"), false},
		{filepath.Dir(root), false},
		{filepath.Join(string(filepath.Separator)+"music", "library", "a.flac"), runtime.GOOS == "darwin" || runtime.GOOS == "windows"},
	} {
		if got := within(c.p, root); got != c.want {
			t.Errorf("within(%s) = %v", c.p, got)
		}
	}
}

func TestLogJournal(t *testing.T) {
	l, err := newLog(t.TempDir(), "/m", "", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		if err := l.put(i, LogFile{Path: fmt.Sprint("/m/", i), Status: Pending}); err != nil {
			t.Fatal(err)
		}
		if err := l.put(i, LogFile{Path: fmt.Sprint("/m/", i), Status: Changed}); err != nil {
			t.Fatal(err)
		}
	}
	journal := filepath.Join(l.Dir(), filesFile)
	st, _ := os.Stat(journal)
	if st.Size() > 100*100 { // a line per save, not the whole log each time
		t.Errorf("journal %d bytes", st.Size())
	}
	if err := l.put(500, LogFile{}); err == nil {
		t.Error("an entry past the end")
	}
	// A last line cut short by a crash is a change that wasn't saved.
	f, _ := os.OpenFile(journal, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(`{"i":0,"file":{"pa`)
	_ = f.Close()
	got, err := ReadLog(l.Dir())
	if err != nil || len(got.Files) != 50 || got.Files[49].Status != Changed {
		t.Fatalf("%v %d", err, len(got.Files))
	}
	// A damaged line before the end is a damaged log.
	b, _ := os.ReadFile(journal)
	write := func(b []byte) { _ = os.WriteFile(journal, b, 0o600) }
	write(append([]byte("nonsense\n"), b...))
	if _, err := ReadLog(l.Dir()); err == nil || !strings.Contains(err.Error(), "damaged at line 1") {
		t.Errorf("err %v", err)
	}
	write([]byte(`{"i":5,"file":{}}` + "\n" + `{"i":0,"file":{}}` + "\n"))
	if _, err := ReadLog(l.Dir()); err == nil {
		t.Error("an entry out of order was read")
	}
}
