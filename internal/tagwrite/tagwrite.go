// Package tagwrite changes the tags (and cover art) of a music file without
// touching anything else in it (FX-5, D58). It edits only the tag data, with
// its own code (ffmpeg's rewrites lose tags, D58): a FLAC file's Vorbis
// comments and pictures, an MP3's or AIFF's ID3v2 frames, or an M4A's iTunes
// items (D63). Every other block, frame, chunk, atom and byte of sound is
// copied as it was. The new file is made beside the
// original under a hidden name, then checked: the sound byte for byte the
// same, the wanted tags read back by ffprobe, and every other tag kept. Only
// then does it replace the original. Any failure leaves the original as it
// was. The tag items a change removes are returned, so Revert can put them
// back exactly.
//
// FLAC, MP3 (ID3v2.2, 2.3, 2.4), M4A (AAC, Apple Lossless) and AIFF can be
// written. Others are refused with a reason (Supported).
package tagwrite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // to read a cover's size
	_ "image/png"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/moon127/brennan-toolkit/internal/probe"
)

// Field is a tag that can be changed.
type Field string

// The fields. The values are stable: they're kept in undo logs.
const (
	Title       Field = "title"
	Artist      Field = "artist"
	AlbumArtist Field = "album_artist"
	Album       Field = "album"
	Genre       Field = "genre"
	Year        Field = "year"
	Track       Field = "track"
	Disc        Field = "disc"
	Compilation Field = "compilation" // "1" marks it, "" clears it
)

// Fields lists them, in the order they're shown.
func Fields() []Field {
	return []Field{Title, Artist, AlbumArtist, Album, Year, Genre, Track, Disc, Compilation}
}

// Label is the field's name for people.
func (f Field) Label() string {
	switch f {
	case AlbumArtist:
		return "album artist"
	case Track:
		return "track number"
	case Disc:
		return "disc number"
	}
	return string(f)
}

// rawKeys are the keys ffprobe reports the field under (probe.Info.Raw), in
// any of the file kinds written.
func (f Field) rawKeys() []string {
	switch f {
	case AlbumArtist:
		return []string{"album_artist", "album artist", "albumartist"}
	case Year:
		return []string{"date", "year"}
	case Track:
		return []string{"track", "tracknumber"}
	case Disc:
		return []string{"disc", "discnumber", "tpa"}
	case Compilation:
		return []string{"compilation", "itunescompilation", "tcmp"}
	}
	return []string{string(f)}
}

// Of reads the field's value from tags, as Change would write it: "" when
// unset.
func Of(t probe.Tags, f Field) string {
	num := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	switch f {
	case Title:
		return t.Title
	case Artist:
		return t.Artist
	case AlbumArtist:
		return t.AlbumArtist
	case Album:
		return t.Album
	case Genre:
		return t.Genre
	case Year:
		return num(t.Year)
	case Track:
		return num(t.Track)
	case Disc:
		return num(t.Disc)
	case Compilation:
		if t.Compilation {
			return "1"
		}
	}
	return ""
}

// set puts value into tags as a reader would see it after writing.
func set(t *probe.Tags, f Field, value string) {
	n, _ := strconv.Atoi(value)
	switch f {
	case Title:
		t.Title = value
	case Artist:
		t.Artist = value
	case AlbumArtist:
		t.AlbumArtist = value
	case Album:
		t.Album = value
	case Genre:
		t.Genre = value
	case Year:
		t.Year = n
	case Track:
		t.Track = n
	case Disc:
		t.Disc = n
	case Compilation:
		t.Compilation = value != ""
	}
}

// Valid checks a value for a field: numbers for the year, track and disc, "1"
// or "" for a compilation, no line breaks or control characters anywhere.
func Valid(f Field, value string) error {
	if !slices.Contains(Fields(), f) {
		return fmt.Errorf("%q isn't a tag that can be changed", f)
	}
	if strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return fmt.Errorf("the %s can't hold a line break or control character", f.Label())
	}
	if value != strings.TrimSpace(value) {
		return fmt.Errorf("the %s can't start or end with a space", f.Label())
	}
	switch f {
	case Year:
		if n, err := strconv.Atoi(value); value != "" && (err != nil || n < 1000 || n > 9999) {
			return fmt.Errorf("the year must be four digits, not %q", value)
		}
	case Track, Disc:
		if n, err := strconv.Atoi(value); value != "" && (err != nil || n < 1 || n > 999) {
			return fmt.Errorf("the %s must be a number from 1 to 999, not %q", f.Label(), value)
		}
	case Compilation:
		if value != "" && value != "1" {
			return fmt.Errorf("compilation is \"1\" or empty, not %q", value)
		}
	}
	return nil
}

// Change sets one field; an empty Value removes the tag.
type Change struct {
	Field Field
	Value string
}

// Edit is what to change in one file.
type Edit struct {
	Changes []Change
	// Cover, if set, is a JPEG or PNG file to make the front cover, replacing
	// any front cover (or unlabelled picture). Other pictures are kept (an
	// M4A's pictures have no types: all are covers, so all are replaced).
	Cover string
	// RemoveCover takes the front cover (and unlabelled pictures) out.
	RemoveCover bool
}

// Item is a tag item a change removed, exactly as it was in the file: a FLAC
// comment ("KEY=value") or picture, or an ID3 frame.
type Item struct {
	Kind string `json:"kind"`
	Data []byte `json:"data,omitempty"`
	// File, when Data is empty, is a file holding the data (a picture kept
	// beside a log).
	File string `json:"file,omitempty"`
	// Index is where it was in its list (of comments, blocks or frames) when
	// it was taken out, so it goes back in the same place.
	Index int `json:"index"`
}

type item = Item

// The kinds of item.
const (
	itemComment = "comment"
	itemFrame   = "frame"
	itemPicture = "picture"
)

// Undo is what Revert needs to put a file back as it was.
type Undo struct {
	Fields  []Field `json:"fields,omitempty"`  // the fields changed: cleared again
	Removed []Item  `json:"removed,omitempty"` // what the change removed: put back
	// AddedCover is the SHA-256 of the picture added, removed again; the
	// file's cover must still be it.
	AddedCover []byte `json:"addedCover,omitempty"`
	Covers     bool   `json:"covers,omitempty"` // the covers were changed
	// Comment: an MP3's ID3v1 comment was copied into its ID3v2 tag, which
	// had none: every comment frame is taken out again.
	Comment bool `json:"comment,omitempty"`
	// Size is the tag data's size as it was, padding included.
	Size int `json:"size"`
	// NoBlock: a FLAC file had no comment block at all.
	NoBlock bool `json:"noBlock,omitempty"`
	// Raw is every tag as it was, to check the file against once put back.
	Raw map[string]string `json:"raw"`
	// Before and After are the SHA-256 of the file's tag data (everything
	// before the sound) before and after the change. Undo goes ahead only if
	// it's still After, and must make it Before.
	Before []byte `json:"before"`
	After  []byte `json:"after"`
}

// tagSet is a file's tags, as one kind of file keeps them.
type tagSet interface {
	values(f Field) []string
	remove(f Field) []item
	add(f Field, value string)
	removeCovers() []item
	covers() [][]byte
	picData(cover []byte) (kind string, data []byte) // a cover's picture: "jpeg" or "png", by what it says
	addPicture(p picture) []byte
	restore(it item) error
	removePicture(data []byte) bool
	bytes() ([]byte, error)
	headSize() *int
	noBlock() *bool
}

type picture struct {
	mime          string
	data          []byte
	width, height int
}

// Errors.
var (
	// ErrUnsupported is a file whose tags can't be written safely.
	ErrUnsupported = errors.New("can't change its tags")
	// ErrCheck is a new file that failed its check, so the original was kept.
	ErrCheck = errors.New("the changed file failed its check, so the original was kept")
	// ErrChanged is an original that changed while it was being rewritten.
	ErrChanged = errors.New("the file changed while it was being rewritten, so it was left as it is")
	// ErrChangedSince is a file whose tags have changed since the change being
	// undone.
	ErrChangedSince = errors.New("its tags have changed since, so it was left as it is")
)

// Supported says why a file's tags can't be written, or "" if they can.
func Supported(path string, in probe.Info) string {
	ext := strings.ToLower(filepath.Ext(path))
	what := kindOf(in)
	switch {
	case in.Protected:
		return "it's copy-protected"
	case ext == ".flac" && in.Codec == "flac" && in.Format == "flac", ext == ".mp3" && in.Codec == "mp3" && in.Format == "mp3",
		(ext == ".m4a" || ext == ".mp4" || ext == ".m4b") && strings.Contains(in.Format, "mp4") && (in.Codec == "aac" || in.Codec == "alac"),
		(ext == ".aif" || ext == ".aiff" || ext == ".aifc") && in.Format == "aiff":
	case (ext == ".m4a" || ext == ".mp4" || ext == ".m4b") && strings.Contains(in.Format, "mp4"):
		return fmt.Sprintf("it holds %s sound, and only AAC and Apple Lossless M4A files can be changed", strings.ToUpper(in.Codec))
	case slices.Contains([]string{".flac", ".mp3", ".m4a", ".mp4", ".m4b", ".aif", ".aiff", ".aifc"}, ext):
		return fmt.Sprintf("it's named %s, but it's really %s", ext, what)
	case ext == ".wav" || ext == ".wave":
		return "WAV files have no standard tags: convert them to FLAC first"
	default:
		return fmt.Sprintf("only FLAC, MP3, M4A and AIFF tags can be changed, and it's %s", what)
	}
	if in.AudioStreams != 1 {
		return "it has more than one audio stream"
	}
	return ""
}

// kindOf names a file's kind for people, from what ffprobe found.
func kindOf(in probe.Info) string {
	switch {
	case strings.Contains(in.Format, "mp4"):
		if in.Codec == "alac" {
			return "an Apple Lossless (M4A) file"
		}
		return "an M4A file"
	case in.Format == "wav":
		return "a WAV file"
	case strings.Contains(in.Format, "aiff"):
		return "an AIFF file"
	case in.Format == "flac":
		return "a FLAC file"
	case in.Format == "mp3":
		return "an MP3 file"
	case in.Format == "ogg":
		return "an Ogg file"
	case in.Format == "":
		return "a kind of file that couldn't be told"
	}
	name := strings.ToUpper(strings.SplitN(in.Format, ",", 2)[0])
	if strings.ContainsRune("AEFHILMNORSX", rune(name[0])) { // said as letters: "an AAC", "an MKV"
		return "an " + name + " file"
	}
	return "a " + name + " file"
}

// Prober reads a file's details (probe.Prober is the real one).
type Prober interface {
	Probe(ctx context.Context, path string) (probe.Info, error)
}

// Writer changes files' tags; Probe reads them back to check.
type Writer struct {
	Probe Prober
	// Decode, if set, hashes a file's decoded sound (encode.AudioHash): the
	// new copy's must match the original's, as well as its bytes. When the
	// original doesn't decode cleanly (a damaged frame in an old MP3),
	// DecodeAnyway, if set, hashes what decodes, passing over the damage: the
	// two must still match.
	Decode       func(ctx context.Context, path string) ([]byte, error)
	DecodeAnyway func(ctx context.Context, path string) ([]byte, error)
}

// hasID3v1: the file ends with an ID3v1 tag ("TAG" 128 bytes from its end).
func hasID3v1(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read-only
	st, err := f.Stat()
	if err != nil || st.Size() < 128 {
		return false
	}
	b := make([]byte, 3)
	_, err = f.ReadAt(b, st.Size()-128)
	return err == nil && string(b) == "TAG"
}

// Partial is the hidden name a file's new copy is made under, beside it.
func Partial(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".bt")
}

// maxHead is the most tag data read: more is refused.
const maxHead = 64 << 20

// plainError is an error whose message is meant for people; the system's
// own error is kept underneath, for errors.Is.
type plainError struct {
	msg string
	err error
}

func (e plainError) Error() string { return e.msg }
func (e plainError) Unwrap() error { return e.err }

// plainOS says what an error from the file system means, without the
// system's own wording (or the hidden copy's name).
func plainOS(err error) error {
	var pe plainError
	switch {
	case err == nil || errors.As(err, &pe) || errors.Is(err, ErrUnsupported) || errors.Is(err, ErrCheck) || errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, os.ErrNotExist):
		return plainError{"it's no longer there (moved or deleted?)", err}
	case errors.Is(err, os.ErrPermission):
		return plainError{"it, or its folder, can't be written to (check its permissions, or whether it's locked)", err}
	}
	return plainError{"the disk gave an error: " + err.Error(), err}
}

// Write changes path's tags as e says; in is what Probe read from it. It
// returns what Revert needs to undo it, and the file read back. On any error
// the original is unchanged.
//
// commit, if set, is called with the Undo once the new copy has passed its
// check, just before it replaces the original: a caller keeps the Undo safe
// there, so no change is ever made without it. An error from commit stops
// the change.
func (w Writer) Write(ctx context.Context, path string, in probe.Info, e Edit, commit func(Undo) error) (Undo, probe.Info, error) {
	fail := func(err error) (Undo, probe.Info, error) { return Undo{}, probe.Info{}, err }
	if why := Supported(path, in); why != "" {
		return fail(fmt.Errorf("%w: %s", ErrUnsupported, why))
	}
	for i, c := range e.Changes {
		if err := Valid(c.Field, c.Value); err != nil {
			return fail(err)
		}
		if slices.ContainsFunc(e.Changes[:i], func(x Change) bool { return x.Field == c.Field }) {
			return fail(fmt.Errorf("the %s is changed twice in one edit", c.Field.Label()))
		}
	}
	before, err := writable(path)
	if err != nil {
		return fail(err)
	}
	ts, l, hash, err := open(path)
	if err != nil {
		return fail(err)
	}
	u := Undo{Raw: maps.Clone(in.Raw), Size: *ts.headSize(), NoBlock: *ts.noBlock(), Before: hash}
	// Everything changed is taken out first, then the new values put in, so
	// the places Undo keeps are all in the same list.
	values := make([]string, len(e.Changes))
	for i, c := range e.Changes {
		if ck, ok := ts.(interface{ check(Field) error }); ok {
			if err := ck.check(c.Field); err != nil {
				return fail(fmt.Errorf("%w: %w", ErrUnsupported, err))
			}
		}
		old := ts.values(c.Field)
		if n := distinct(c.Field, old); n > 1 {
			return fail(fmt.Errorf("%w: it has %d different %s tags (%s), and only one can be set",
				ErrUnsupported, n, c.Field.Label(), strings.Join(slices.Compact(slices.Sorted(slices.Values(old))), "; ")))
		}
		values[i] = c.Value
		if (c.Field == Track || c.Field == Disc) && c.Value != "" {
			for _, o := range old {
				if _, total, ok := strings.Cut(o, "/"); ok && strings.TrimSpace(total) != "" {
					values[i] += "/" + strings.TrimSpace(total) // keep "of 12"
					break
				}
			}
		}
		u.Fields = append(u.Fields, c.Field)
		u.Removed = append(u.Removed, ts.remove(c.Field)...)
	}
	// An MP3 tagged only at its end (ID3v1) gets its first ID3v2 tag here, and
	// readers then go by that alone: the end tag's values are carried into it,
	// so the file still reads as it did, apart from the change.
	if l.kind == kindMP3 && hasID3v1(path) {
		for _, f := range Fields() {
			if v := Of(in.Tags, f); v != "" && !slices.ContainsFunc(e.Changes, func(c Change) bool { return c.Field == f }) &&
				len(ts.values(f)) == 0 && Valid(f, v) == nil {
				ts.add(f, v)
				u.Fields = append(u.Fields, f) // so putting it back takes them out again
			}
		}
		if id, ok := ts.(*id3Tags); ok && in.Raw["comment"] != "" && !id.hasComment() {
			id.addComment(in.Raw["comment"])
			u.Comment = true
		}
	}
	if e.Cover != "" || e.RemoveCover {
		u.Covers = true
		u.Removed = append(u.Removed, ts.removeCovers()...)
	}
	for i, c := range e.Changes {
		if values[i] != "" {
			ts.add(c.Field, values[i])
		}
	}
	if e.Cover != "" {
		p, err := readPicture(e.Cover)
		if err != nil {
			return fail(err)
		}
		u.AddedCover = sum(ts.addPicture(p))
	}
	head, err := ts.bytes()
	if err != nil {
		return fail(fmt.Errorf("%w: %w", ErrUnsupported, err))
	}
	u.After = sum(head)
	// The undo must work before anything is changed: tried on the new tags,
	// it must give back the old ones exactly.
	again, err := l.reparse(head)
	if err != nil {
		return fail(fmt.Errorf("%w: its new tags didn't read back", ErrCheck))
	}
	if _, err := undoTags(again, u, nil); err != nil {
		return fail(fmt.Errorf("%w: they couldn't be put back exactly afterwards, so they weren't changed", ErrUnsupported))
	}
	got, err := w.rewrite(ctx, path, before, head, l, func(got probe.Info) error {
		if err := Check(in, got, e); err != nil {
			return err
		}
		if commit != nil {
			return commit(u)
		}
		return nil
	})
	if err != nil {
		return fail(err)
	}
	return u, got, nil
}

// Revert puts back a change Write made, from its Undo: the file's tag data
// exactly as it was, byte for byte. A file whose tags have changed in any way
// since is left alone (ErrChangedSince); one already back as it was needs
// nothing. An Item with a File is read from dir.
func (w Writer) Revert(ctx context.Context, path string, u Undo, dir string) error {
	before, err := writable(path)
	if err != nil {
		return err
	}
	ts, l, hash, err := open(path)
	switch {
	case err != nil:
		return err
	case bytes.Equal(hash, u.Before):
		return nil
	case !bytes.Equal(hash, u.After):
		return ErrChangedSince
	}
	head, err := undoTags(ts, u, func(name string) ([]byte, error) {
		b, err := os.ReadFile(filepath.Join(dir, filepath.Base(name)))
		if err != nil {
			return nil, fmt.Errorf("a kept picture can't be read: %w", plainOS(err))
		}
		return b, nil
	})
	if err != nil {
		return err
	}
	_, err = w.rewrite(ctx, path, before, head, l, func(got probe.Info) error {
		if !maps.Equal(got.Raw, u.Raw) {
			return fmt.Errorf("%w: its tags didn't come back as they were (%s)", ErrCheck, diff(u.Raw, got.Raw))
		}
		return nil
	})
	return err
}

// distinct counts a field's different values, as a reader sees them: the
// same year in "1969" and "1969-09-26", or the same number in "3" and "3/12",
// is one.
func distinct(f Field, values []string) int {
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		switch f {
		case Year:
			if len(v) >= 4 {
				v = v[:4]
			}
		case Track, Disc:
			v, _, _ = strings.Cut(v, "/")
			v = strings.TrimLeft(strings.TrimSpace(v), "0")
		}
		seen[v] = true
	}
	return len(seen)
}

// undoTags undoes a change in ts, as Undo says, and gives the tag data that
// makes: the old data, byte for byte, or an error. read reads an item kept as
// a file.
func undoTags(ts tagSet, u Undo, read func(name string) ([]byte, error)) ([]byte, error) {
	if u.AddedCover != nil {
		for _, c := range ts.covers() {
			if bytes.Equal(sum(c), u.AddedCover) {
				ts.removePicture(c)
				break
			}
		}
	}
	for _, f := range u.Fields {
		ts.remove(f)
	}
	if id, ok := ts.(*id3Tags); ok && u.Comment {
		id.removeComments()
	}
	// Back in their places, the last taken out first.
	for _, it := range slices.Backward(u.Removed) {
		if it.File != "" && it.Data == nil {
			b, err := read(it.File)
			if err != nil {
				return nil, err
			}
			it.Data = b
		}
		if err := ts.restore(it); err != nil {
			return nil, err
		}
	}
	*ts.headSize() = u.Size // the old padding
	*ts.noBlock() = u.NoBlock
	head, err := ts.bytes()
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(sum(head), u.Before) {
		return nil, fmt.Errorf("%w: its tags can't be put back exactly as they were", ErrCheck)
	}
	return head, nil
}

func sum(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

// diff names the keys whose values differ.
func diff(want, got map[string]string) string {
	var keys []string
	for k := range want {
		if got[k] != want[k] {
			keys = append(keys, k)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return strings.Join(keys, ", ")
}

// writable: path is a plain file that may be changed; its details now.
func writable(path string) (os.FileInfo, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, plainOS(err)
	}
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		return nil, fmt.Errorf("%w: it's a link to another file: change that one", ErrUnsupported)
	case !st.Mode().IsRegular():
		return nil, fmt.Errorf("%w: it isn't a plain file", ErrUnsupported)
	case st.Mode().Perm()&0o200 == 0:
		return nil, fmt.Errorf("%w: it's read-only", ErrUnsupported)
	case nameLen(filepath.Base(Partial(path))) > 255:
		return nil, fmt.Errorf("%w: its name is too long to make a new copy beside it", ErrUnsupported)
	case linked(st):
		return nil, fmt.Errorf("%w: it has more than one name (a hard link), and changing it would part them", ErrUnsupported)
	}
	return st, nil
}

// nameLen is a file name's length as the system counts it: bytes on Linux,
// UTF-16 units on macOS and Windows.
func nameLen(name string) int {
	if runtime.GOOS == "linux" {
		return len(name)
	}
	return len(utf16.Encode([]rune(name)))
}

// readPicture reads a JPEG or PNG and its size.
func readPicture(path string) (picture, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return picture{}, fmt.Errorf("the cover art can't be read: %w", err)
	}
	if len(b) > 16<<20-1024 {
		return picture{}, errors.New("the cover art is too big (over 16 MB)")
	}
	p := picture{mime: http.DetectContentType(b), data: b}
	if p.mime != "image/jpeg" && p.mime != "image/png" {
		return picture{}, fmt.Errorf("the cover art %s isn't a JPEG or PNG picture", filepath.Base(path))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return picture{}, fmt.Errorf("the cover art %s can't be read as a picture: %w", filepath.Base(path), err)
	}
	p.width, p.height = cfg.Width, cfg.Height
	return p, nil
}

// rewrite makes the new file from the new tag data head, put in place of the
// old as l says, and the rest of the original, copied. It checks what was
// copied came through byte for byte and that check accepts the file as read
// back, then puts it in place of the original if the original hasn't
// changed meanwhile.
func (w Writer) rewrite(ctx context.Context, path string, before os.FileInfo, head []byte, l layout, check func(probe.Info) error) (probe.Info, error) {
	// The new tag data must read back as whole.
	if _, err := l.reparse(head); err != nil {
		return probe.Info{}, fmt.Errorf("%w: its new tags didn't read back whole", ErrCheck)
	}
	parts, err := l.pieces(head)
	if err != nil {
		return probe.Info{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	tmp := Partial(path)
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return probe.Info{}, plainOS(err)
	}
	got, err := w.make(ctx, path, tmp, parts, before, check)
	if err != nil {
		_ = os.Remove(tmp)
		return probe.Info{}, plainOS(err)
	}
	return got, nil
}

func (w Writer) make(ctx context.Context, path, tmp string, parts []piece, before os.FileInfo, check func(probe.Info) error) (probe.Info, error) {
	src, err := os.Open(path)
	if err != nil {
		return probe.Info{}, err
	}
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = src.Close()
		return probe.Info{}, err
	}
	// want hashes what's copied from the original; at is where each copied
	// part lands in the new file.
	want := sha256.New()
	var at []int64
	var copied, off int64
	for _, p := range parts {
		if err != nil {
			break
		}
		if p.data != nil || p.to == p.from {
			_, err = out.Write(p.data)
			off += int64(len(p.data))
			continue
		}
		at = append(at, off)
		var n int64
		n, err = io.Copy(out, io.TeeReader(ctxReader{ctx, io.NewSectionReader(src, p.from, p.to-p.from)}, want))
		if err == nil && n != p.to-p.from {
			err = fmt.Errorf("%w: it's shorter than it was", ErrCheck)
		}
		copied += n
		off += n
	}
	// Closed now: Windows won't replace a file that's open.
	_ = src.Close()
	if err == nil {
		err = out.Chmod(before.Mode().Perm()) // the original's mode, whatever the umask
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return probe.Info{}, err
	}
	// What was copied, read back from the new file, is the original's byte
	// for byte, and nothing follows it.
	back, err := os.Open(tmp)
	if err != nil {
		return probe.Info{}, err
	}
	got := sha256.New()
	var n int64
	k := 0
	for _, p := range parts {
		if p.data != nil || p.to == p.from {
			continue
		}
		var m int64
		if m, err = io.Copy(got, ctxReader{ctx, io.NewSectionReader(back, at[k], p.to-p.from)}); err != nil {
			break
		}
		n += m
		k++
	}
	st, serr := back.Stat()
	_ = back.Close()
	if err != nil {
		return probe.Info{}, err
	}
	if serr != nil || n != copied || st.Size() != off || !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
		return probe.Info{}, fmt.Errorf("%w: its sound didn't copy exactly", ErrCheck)
	}
	if w.Decode != nil {
		decode := w.Decode
		a, err := decode(ctx, path)
		if err != nil && ctx.Err() == nil && w.DecodeAnyway != nil {
			decode = w.DecodeAnyway // the original is damaged: what decodes of it must decode the same
			a, err = decode(ctx, path)
		}
		if err != nil {
			return probe.Info{}, plainError{"its sound can't be decoded to check it: it may be too damaged, or not the kind of file its name says", err}
		}
		b, err := decode(ctx, tmp)
		if err != nil || !bytes.Equal(a, b) {
			return probe.Info{}, fmt.Errorf("%w: its sound doesn't decode the same", ErrCheck)
		}
	}
	info, err := w.Probe.Probe(ctx, tmp)
	if err != nil {
		if ctx.Err() != nil {
			return probe.Info{}, ctx.Err()
		}
		return probe.Info{}, fmt.Errorf("%w: it can't be read back: %w", ErrCheck, err)
	}
	if err := check(info); err != nil {
		return probe.Info{}, err
	}
	if err := unchanged(path, before); err != nil {
		return probe.Info{}, err
	}
	if err := replace(tmp, path); err != nil {
		return probe.Info{}, plainError{"the changed copy couldn't replace it: another program may have it open, or it may be locked", err}
	}
	return info, nil
}

// replace renames tmp over path. Windows refuses while another program (an
// indexer, a virus checker) has either open, so it tries a few times.
func replace(tmp, path string) error {
	var err error
	for i := range 5 {
		if err = os.Rename(tmp, path); err == nil || runtime.GOOS != "windows" || i == 4 {
			return err
		}
		time.Sleep(time.Duration(200*(i+1)) * time.Millisecond)
	}
	return err
}

// ctxReader stops reading once ctx is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}

// unchanged: path is still the file that was read (same size and time).
func unchanged(path string, before os.FileInfo) error {
	now, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if now.Size() != before.Size() || !now.ModTime().Equal(before.ModTime()) {
		return ErrChanged
	}
	return nil
}

// Check compares the changed file got with the original in: the same audio
// format and length, the tags e sets as wanted and every other tag as it was,
// and cover art as asked.
func Check(in, got probe.Info, e Edit) error {
	if got.Codec != in.Codec || got.SampleRate != in.SampleRate || got.Channels != in.Channels ||
		got.BitsPerSample != in.BitsPerSample || got.AudioStreams != in.AudioStreams {
		return fmt.Errorf("%w: it's %s, %d Hz, %d channels, where the original was %s, %d Hz, %d channels",
			ErrCheck, got.Codec, got.SampleRate, got.Channels, in.Codec, in.SampleRate, in.Channels)
	}
	if d := got.Duration - in.Duration; d > 50*time.Millisecond || d < -50*time.Millisecond {
		return fmt.Errorf("%w: it's %s long, where the original was %s", ErrCheck,
			got.Duration.Round(time.Millisecond), in.Duration.Round(time.Millisecond))
	}
	want := in.Tags
	changed := map[string]bool{}
	for _, c := range e.Changes {
		set(&want, c.Field, c.Value)
		// The total is kept with a new number, and may go with a removed one.
		switch {
		case c.Field == Track && c.Value == "":
			want.TrackTotal = got.Tags.TrackTotal
		case c.Field == Disc && c.Value == "":
			want.DiscTotal = got.Tags.DiscTotal
		}
		for _, k := range c.Field.rawKeys() {
			changed[k] = true
		}
	}
	if got.Tags != want {
		var wrong []string
		for _, f := range Fields() {
			if a, b := Of(got.Tags, f), Of(want, f); a != b {
				wrong = append(wrong, fmt.Sprintf("the %s is %q, not %q", f.Label(), a, b))
			}
		}
		if len(wrong) == 0 {
			wrong = append(wrong, "a track or disc total changed")
		}
		return fmt.Errorf("%w: %s", ErrCheck, strings.Join(wrong, "; "))
	}
	var lost, added []string
	for k, v := range in.Raw {
		if !changed[k] && got.Raw[k] != v {
			lost = append(lost, k)
		}
	}
	for k := range got.Raw {
		if _, ok := in.Raw[k]; !ok && !changed[k] {
			added = append(added, k)
		}
	}
	if len(lost) > 0 {
		slices.Sort(lost)
		return fmt.Errorf("%w: these tags weren't kept: %s", ErrCheck, strings.Join(lost, ", "))
	}
	if len(added) > 0 {
		slices.Sort(added)
		return fmt.Errorf("%w: it has tags it didn't have: %s", ErrCheck, strings.Join(added, ", "))
	}
	switch {
	case e.Cover != "" && !got.HasCover:
		return fmt.Errorf("%w: the new cover art is missing", ErrCheck)
	case !e.RemoveCover && e.Cover == "" && in.HasCover != got.HasCover:
		return fmt.Errorf("%w: the cover art changed", ErrCheck)
	}
	return nil
}

// Writable says why path's tags can't be changed in place (a link, not a
// plain file, read-only, too long a name), or nil if they can.
func Writable(path string) error {
	_, err := writable(path)
	return err
}

// CoverPicture is the front cover kept in a file's tags (FLAC, MP3, M4A or
// AIFF): a JPEG's or PNG's bytes, by the type its tags give and its first
// bytes; nil if it has none or the tags can't be read here.
func CoverPicture(path string) []byte {
	ts, _, _, err := open(path)
	if err != nil {
		return nil
	}
	for _, c := range ts.covers() {
		kind, b := ts.picData(c)
		if kind == "jpeg" && bytes.HasPrefix(b, jpegStart) || kind == "png" && bytes.HasPrefix(b, pngStart) {
			return b
		}
	}
	return nil
}

// picKind is "jpeg" or "png" for a picture's MIME type (or ID3 v2.2 or
// iTunes-style name), or "".
func picKind(mime string) string {
	switch strings.ToLower(mime) {
	case "image/jpeg", "image/jpg", "jpg", "jpeg":
		return "jpeg"
	case "image/png", "png":
		return "png"
	}
	return ""
}

// How a JPEG and a PNG file begin.
var (
	jpegStart = []byte{0xff, 0xd8, 0xff}
	pngStart  = []byte{0x89, 'P', 'N', 'G'}
)
