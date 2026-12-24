package fix

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/shrink"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// FileChange is what to change in one file.
type FileChange struct {
	Path  string // absolute
	Album string // the album's folder, so a run can be undone album by album
	Edit  tagwrite.Edit
	// Was is each changed field's value when the change was proposed (nil:
	// not known). A field that's neither that nor the new value by the time
	// it's written was changed since, so the file is left as it is.
	Was map[tagwrite.Field]string
}

// changedSince is why a file whose tags changed after the check is left.
const changedSince = "the tags have changed since they were checked, so check again"

// Status is what happened to a file in a run.
type Status string

// The statuses.
const (
	Changed Status = "changed" // its tags were changed
	// Pending: the change was about to be made when the run stopped, so it may
	// or may not have been. Undo handles either.
	Pending   Status = "pending"
	Failed    Status = "failed"     // it couldn't be changed, and is as it was
	Skipped   Status = "skipped"    // it wasn't tried: its tags can't be written, or it already has them
	Undone    Status = "undone"     // changed, then put back
	NotUndone Status = "not-undone" // changed, and couldn't be put back (Error says why); undo can try again
)

// logVersion is the log's format. A log from a newer version isn't read, so
// an older app never undoes what it doesn't understand.
const logVersion = 1

// Log is the record of one run (FX-6): every file's change, and what puts it
// back exactly. Each file's entry is saved before the file is replaced, so a
// run that stops part way can still be undone.
//
// On disk it's the run's folder: log.json, written once, says what the run
// was; files.jsonl gets a line each time a file's entry is set (the last line
// for a file wins), so saving costs the same however long the run; and the
// pictures changes took out, one file per picture.
type Log struct {
	Version int       `json:"version"`
	Started time.Time `json:"started"`
	Root    string    `json:"root"`             // the folder that was checked
	Backup  string    `json:"backup,omitempty"` // where the originals were copied first (this run's own folder), if anywhere
	Files   []LogFile `json:"-"`
	dir     string    // the run's own folder
}

// entry is a line of files.jsonl.
type entry struct {
	I    int     `json:"i"`
	File LogFile `json:"file"`
}

// LogFile is one file's record.
type LogFile struct {
	Path    string         `json:"path"`
	Album   string         `json:"album"`
	Changes []LogChange    `json:"changes,omitempty"`
	Cover   *LogCover      `json:"cover,omitempty"`
	Backup  string         `json:"backup,omitempty"` // the copy made first, if any
	Undo    *tagwrite.Undo `json:"undo,omitempty"`
	Status  Status         `json:"status"`
	Error   string         `json:"error,omitempty"`
}

// LogChange is one tag's old and new value ("" for none), for showing.
type LogChange struct {
	Field tagwrite.Field `json:"field"`
	Old   string         `json:"old"`
	New   string         `json:"new"`
}

// LogCover records a cover art change: New is where the new picture came
// from ("" if the art was removed).
type LogCover struct {
	New string `json:"new,omitempty"`
}

// Dir is the run's folder.
func (l *Log) Dir() string { return l.dir }

// Count counts the files with a status.
func (l *Log) Count(s Status) int {
	n := 0
	for _, f := range l.Files {
		if f.Status == s {
			n++
		}
	}
	return n
}

// Undoable: the file's change can be undone (or tried again). A file that
// failed after its undo was saved is tried too: putting back a file that's
// as it was does nothing, and a rename can report failure yet have happened.
func (f LogFile) Undoable() bool {
	return f.Undo != nil && (f.Status == Changed || f.Status == Pending || f.Status == NotUndone || f.Status == Failed)
}

// Albums lists the albums with files that can be undone, in order.
func (l *Log) Albums() []string {
	var albums []string
	for _, f := range l.Files {
		if f.Undoable() && !slices.Contains(albums, f.Album) {
			albums = append(albums, f.Album)
		}
	}
	return albums
}

const (
	logFile   = "log.json"
	filesFile = "files.jsonl"
)

// saveHeader writes log.json, replacing it only once the new one is whole.
func (l *Log) saveHeader() error {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(l.dir, logFile), b)
}

// writeSynced writes a file under a temporary name, flushes it to disk, then
// renames it into place.
func writeSynced(path string, b []byte) error {
	tmp := path + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil { // the rename, on disk too (not on Windows)
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// put sets the file's entry i (a new one at the end), and saves it: a line
// added to files.jsonl and flushed to the disk.
func (l *Log) put(i int, f LogFile) error {
	if i > len(l.Files) {
		return fmt.Errorf("entry %d of %d", i, len(l.Files))
	}
	b, err := json.Marshal(entry{I: i, File: f})
	if err != nil {
		return err
	}
	j, err := os.OpenFile(filepath.Join(l.dir, filesFile), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = j.Write(append(b, '\n'))
	if err == nil {
		err = j.Sync()
	}
	if cerr := j.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if i < len(l.Files) {
		l.Files[i] = f
	} else {
		l.Files = append(l.Files, f)
	}
	return nil
}

// LogDir is where run logs are kept: a "Fix log" folder in the app's settings
// folder (the settings folder is given, as settings.Default finds it).
func LogDir(settingsDir string) string { return filepath.Join(settingsDir, "Fix log") }

// Logs reads the runs in dir, newest first, and names the folders whose log
// can't be read. A missing dir is no runs.
func Logs(dir string) (logs []*Log, unreadable []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		// No folder yet is no runs yet. (Windows says a file isn't there
		// too, when it's asked to read it as a folder.)
		if _, serr := os.Stat(dir); errors.Is(serr, os.ErrNotExist) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if l, err := ReadLog(filepath.Join(dir, e.Name())); err == nil {
			logs = append(logs, l)
		} else {
			unreadable = append(unreadable, e.Name())
		}
	}
	slices.SortFunc(logs, func(a, b *Log) int { return b.Started.Compare(a.Started) })
	return logs, unreadable, nil
}

// ReadLog reads the run in its folder.
func ReadLog(dir string) (*Log, error) {
	b, err := os.ReadFile(filepath.Join(dir, logFile))
	if err != nil {
		return nil, err
	}
	l := &Log{dir: dir}
	if err := json.Unmarshal(b, l); err != nil {
		return nil, fmt.Errorf("the log in %s can't be read: %w", dir, err)
	}
	if l.Version > logVersion {
		return nil, fmt.Errorf("the log in %s was made by a newer Brennan Toolkit: use that to undo it", dir)
	}
	b, err = os.ReadFile(filepath.Join(dir, filesFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	lines := strings.Split(string(b), "\n")
	for n, line := range lines {
		if line == "" {
			continue
		}
		var e entry
		if err := json.Unmarshal([]byte(line), &e); err != nil || e.I < 0 || e.I > len(l.Files) {
			if n == len(lines)-1 {
				break // cut short by a crash as it was written: that change wasn't made
			}
			return nil, fmt.Errorf("the log in %s is damaged at line %d", dir, n+1)
		}
		if e.I < len(l.Files) {
			l.Files[e.I] = e.File
		} else {
			l.Files = append(l.Files, e.File)
		}
	}
	return l, nil
}

// newLog makes a run's folder in dir, named by its start time.
func newLog(dir, root, backup string, now time.Time) (*Log, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := now.Format("2006-01-02 15.04.05")
	for i := 2; ; i++ {
		err := os.Mkdir(filepath.Join(dir, name), 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || i > 100 {
			return nil, err
		}
		name = fmt.Sprintf("%s %d", now.Format("2006-01-02 15.04.05"), i)
	}
	l := &Log{Version: logVersion, Started: now, Root: root, Backup: backup, Files: []LogFile{}, dir: filepath.Join(dir, name)}
	if backup != "" {
		l.Backup = filepath.Join(backup, name) // this run's own: never mistaken for another's
	}
	return l, l.saveHeader()
}

// Writer changes files' tags and puts them back (tagwrite.Writer is the real
// one).
type Writer interface {
	Write(ctx context.Context, path string, in probe.Info, e tagwrite.Edit, commit func(tagwrite.Undo) error) (tagwrite.Undo, probe.Info, error)
	Revert(ctx context.Context, path string, u tagwrite.Undo, dir string) error
}

// Applier makes changes, logging each so they can be undone.
type Applier struct {
	Writer Writer
	Probe  tagwrite.Prober
	LogDir string // where runs are logged (LogDir)
	Root   string // the folder the files are in
	// Backup, if set, is a folder the originals are copied into first, under
	// their place in Root. A copy already there is kept: it's the older one.
	Backup string
	Now    func() time.Time // nil means time.Now
}

// Apply makes the changes, one file at a time, calling done after each. It
// stops early only when ctx is cancelled or the log can't be saved; a file
// that fails is logged and the rest go on.
func (a Applier) Apply(ctx context.Context, changes []FileChange, done func(i int, f LogFile)) (*Log, error) {
	if err := CheckBackup(a.Root, a.Backup); err != nil {
		return nil, err
	}
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	l, err := newLog(a.LogDir, a.Root, a.Backup, now())
	if err != nil {
		return nil, fmt.Errorf("the log can't be started, so nothing was changed: %w", err)
	}
	for i, c := range changes {
		if err := ctx.Err(); err != nil {
			return l, err
		}
		f, err := a.one(ctx, l, i, c)
		if err == nil {
			err = l.put(i, f)
		}
		if err != nil {
			return l, fmt.Errorf("the log can't be saved, so the run was stopped: %w", err)
		}
		if done != nil {
			done(i, f)
		}
	}
	l.dropIfEmpty()
	return l, ctx.Err()
}

// dropIfEmpty removes the run's folder if nothing was changed or backed up,
// so a run that changed nothing isn't listed, nor taken for the latest.
func (l *Log) dropIfEmpty() {
	if slices.ContainsFunc(l.Files, func(f LogFile) bool { return f.Undo != nil || f.Backup != "" }) {
		return
	}
	if os.RemoveAll(l.dir) == nil {
		l.dir = ""
	}
}

// CheckBackup says why backup can't be the backup folder for root, if it
// can't: it mustn't be inside it or hold it ("" is no backup).
func CheckBackup(root, backup string) error {
	if backup != "" && (within(backup, root) || within(root, backup)) {
		return fmt.Errorf("the backup folder %s can't be inside %s, or hold it: choose a folder outside it", backup, root)
	}
	return nil
}

// errLog marks a log that couldn't be saved, which stops the run.
type errLog struct{ error }

// one changes file i. Its error is only for a log that can't be saved: the
// file's own failures are in its entry.
func (a Applier) one(ctx context.Context, l *Log, i int, c FileChange) (LogFile, error) {
	f := LogFile{Path: c.Path, Album: c.Album}
	fail := func(s Status, err error) (LogFile, error) {
		f.Status, f.Error = s, err.Error()
		var le errLog
		if errors.As(err, &le) {
			return f, le.error
		}
		return f, nil
	}
	snap, err := os.Lstat(c.Path)
	if errors.Is(err, os.ErrNotExist) {
		return fail(Failed, errors.New("it's no longer there (moved or deleted?)"))
	}
	if err != nil {
		return fail(Failed, fmt.Errorf("it can't be read: %w", err))
	}
	in, err := a.Probe.Probe(ctx, c.Path)
	if err != nil {
		return fail(Failed, fmt.Errorf("it can't be read: %w", err))
	}
	edit := tagwrite.Edit{Cover: c.Edit.Cover, RemoveCover: c.Edit.RemoveCover && in.HasCover}
	for _, ch := range c.Edit.Changes {
		old := tagwrite.Of(in.Tags, ch.Field)
		if was, ok := c.Was[ch.Field]; ok && old != was && old != ch.Value {
			f.Changes = nil
			return fail(Skipped, errors.New(changedSince))
		}
		if old != ch.Value {
			f.Changes = append(f.Changes, LogChange{Field: ch.Field, Old: old, New: ch.Value})
			edit.Changes = append(edit.Changes, ch)
		}
	}
	if len(edit.Changes) == 0 && edit.Cover == "" && !edit.RemoveCover {
		f.Status, f.Error = Skipped, "it already has these tags"
		return f, nil
	}
	if edit.Cover != "" || edit.RemoveCover {
		f.Cover = &LogCover{New: edit.Cover}
	}
	if why := tagwrite.Supported(c.Path, in); why != "" {
		return fail(Skipped, errors.New(why))
	}
	if err := tagwrite.Writable(c.Path); err != nil {
		return fail(Skipped, err)
	}
	if a.Backup != "" {
		if err := a.backup(ctx, l, &f); err != nil {
			return fail(Failed, fmt.Errorf("it couldn't be backed up, so it wasn't changed: %w", err))
		}
	}
	if now, err := os.Lstat(c.Path); err != nil || now.Size() != snap.Size() || !now.ModTime().Equal(snap.ModTime()) || !os.SameFile(now, snap) {
		return fail(Failed, tagwrite.ErrChanged)
	}
	_, _, err = a.Writer.Write(ctx, c.Path, in, edit, func(u tagwrite.Undo) error {
		if err := keepPictures(l.dir, &u); err != nil {
			return errLog{fmt.Errorf("its old cover art couldn't be kept: %w", err)}
		}
		f.Undo, f.Status = &u, Pending
		if err := l.put(i, f); err != nil {
			return errLog{err}
		}
		return nil
	})
	if err != nil {
		return fail(Failed, err)
	}
	f.Status = Changed
	return f, nil
}

// keepPictures moves the pictures a change removed out of its Undo and into
// files in the run's folder, so the log stays small.
func keepPictures(dir string, u *tagwrite.Undo) error {
	for k := range u.Removed {
		it := &u.Removed[k]
		if it.Kind != "picture" || it.Data == nil {
			continue
		}
		name := fmt.Sprintf("%x.picture", sha256.Sum256(it.Data)) // once, however many tracks had it
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			if err := writeSynced(filepath.Join(dir, name), it.Data); err != nil {
				return err
			}
		}
		it.File, it.Data = name, nil
	}
	return nil
}

// backup copies the file into the run's backup folder, under its place in
// Root.
func (a Applier) backup(ctx context.Context, l *Log, f *LogFile) error {
	rel, err := filepath.Rel(a.Root, f.Path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("it isn't in %s (or its folder's name is written in a different case)", a.Root)
	}
	dst := filepath.Join(l.Backup, rel)
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s is there already", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".brennan-backup")
	_ = os.Remove(tmp)
	if _, err := shrink.CopyChecked(ctx, f.Path, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	f.Backup = dst
	return nil
}

// within: p is dir or inside it. Names are compared ignoring case on macOS
// and Windows, whose disks usually do.
func within(p, dir string) bool {
	p, dir = resolved(p), resolved(dir)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// resolved is p with its links followed, as far as it exists.
func resolved(p string) string {
	p = filepath.Clean(p)
	for q, rest := p, ""; ; {
		if r, err := filepath.EvalSymlinks(q); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(q)
		if parent == q {
			return p
		}
		rest = filepath.Join(filepath.Base(q), rest)
		q = parent
	}
}

// ErrChangedSince is a file whose tags were changed again after the run, so
// undoing would lose that later change.
var ErrChangedSince = tagwrite.ErrChangedSince

// Undo puts back the files the run changed, for the albums listed (all of
// them if none are), calling done after each: their tags exactly as they
// were. Files whose tags have changed since are left alone. Files that
// couldn't be put back last time are tried again. The log is saved after
// each file.
func (a Applier) Undo(ctx context.Context, l *Log, albums []string, done func(f LogFile)) error {
	for i := range l.Files {
		f := &l.Files[i]
		if !f.Undoable() || len(albums) > 0 && !slices.Contains(albums, f.Album) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := a.Writer.Revert(ctx, f.Path, *f.Undo, l.dir); err != nil {
			f.Status, f.Error = NotUndone, err.Error()
		} else {
			f.Status, f.Error = Undone, ""
		}
		if err := l.put(i, *f); err != nil {
			return fmt.Errorf("the log can't be saved, so undoing was stopped: %w", err)
		}
		if done != nil {
			done(*f)
		}
	}
	return nil
}
