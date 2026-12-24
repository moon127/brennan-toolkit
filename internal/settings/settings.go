// Package settings remembers the app's choices between runs (NF-7): the last
// folders and drive used, and the options picked, for each task. Only the app
// uses them: the command line always does what its options say, so a script
// runs the same way every time.
//
// Choices that delete or skip a check (delete originals, --yes, a dry run) are
// never remembered: each run starts with them off.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
)

// Settings are the remembered choices. An empty string or nil means "not
// chosen yet": the app then uses its own default. A pointer keeps a real 0 or
// false apart from "not chosen".
type Settings struct {
	Add    Add    `json:"add"`
	Shrink Shrink `json:"shrink"`
	Fix    Fix    `json:"fix"`
	FFmpeg string `json:"ffmpeg,omitempty"` // the ffmpeg chosen in Advanced; the CLI has --ffmpeg
}

// Fix is what "Fix my music" remembers.
type Fix struct {
	Folder string `json:"folder,omitempty"` // the folder checked last
	Backup string `json:"backup,omitempty"` // where originals were backed up last
	// DiscogsToken is the user's Discogs personal access token, for looking
	// albums up there. The settings file is readable by its owner only; the
	// token is sent to Discogs alone and never shown or logged.
	DiscogsToken string `json:"discogsToken,omitempty"`
}

// Add is what the "Add music" task remembers (brennan add's options).
type Add struct {
	Device  string `json:"device,omitempty"`  // the player: jb7 (when empty) or b2
	Library string `json:"library,omitempty"` // the music folder added from last
	Drive   string `json:"drive,omitempty"`   // the USB drive used last: check it again before using it
	Share   string `json:"share,omitempty"`   // the player's network share used last, likewise
	// Apart: Drive and Share are kept apart (always set now). Without it, a
	// Drive saved with the network share chosen is the share.
	Apart    bool   `json:"apart,omitempty"`
	Kind     string `json:"kind,omitempty"`     // library.Kind
	As       string `json:"as,omitempty"`       // auto, best, mp3 or wav: for the JB7
	B2As     string `json:"b2As,omitempty"`     // best or mp3: for a B2-family player
	Bitrate  string `json:"bitrate,omitempty"`  // MP3 bit rate, such as "320k"
	IDFiles  string `json:"idFiles,omitempty"`  // tags, musicbrainz or none
	Existing string `json:"existing,omitempty"` // skip, replace or stop
	Suffix   string `json:"suffix,omitempty"`   // folder suffix, such as "[DL]"
	Numbered *bool  `json:"numbered,omitempty"` // "NN Title" track names
	Eject    *bool  `json:"eject,omitempty"`    // eject the drive when done
	PauseMS  *int   `json:"pauseMs,omitempty"`  // between tracks, in milliseconds
}

// Shrink is what the "Shrink" task remembers (brennan shrink's options, but
// never --delete-originals).
type Shrink struct {
	Folder  string `json:"folder,omitempty"`  // the folder shrunk last
	As      string `json:"as,omitempty"`      // flac, aac or mp3
	From    string `json:"from,omitempty"`    // lossless, aac or all
	Bitrate string `json:"bitrate,omitempty"` // AAC or MP3 bit rate
	Out     string `json:"out,omitempty"`     // where copies go; "" beside the originals
	// CopyRest: with Out, the rest is copied as it is too (a complete library).
	CopyRest bool `json:"copyRest,omitempty"`
}

// MaxPause is the longest pause between tracks kept; a longer one is dropped.
const MaxPause = time.Minute

// clean drops values the app can't use (from a hand-edited file, or a later
// version), so their defaults are used instead.
func (s *Settings) clean() {
	bitrates := make([]string, len(encode.Bitrates))
	for i, n := range encode.Bitrates {
		bitrates[i] = strconv.Itoa(n) + "k"
	}
	kinds := make([]string, len(library.Kinds()))
	for i, k := range library.Kinds() {
		kinds[i] = string(k)
	}
	for _, f := range []struct {
		v  *string
		ok []string
	}{
		{&s.Add.Device, []string{"jb7", "b2", "b2-share"}},
		{&s.Add.Kind, kinds},
		{&s.Add.As, []string{"auto", "best", "mp3", "wav"}},
		{&s.Add.B2As, []string{"best", "mp3"}},
		{&s.Add.Bitrate, bitrates},
		{&s.Add.IDFiles, []string{"tags", "musicbrainz", "none"}},
		{&s.Add.Existing, []string{"skip", "replace", "stop"}},
		{&s.Shrink.As, []string{"flac", "aac", "mp3"}},
		{&s.Shrink.From, []string{"lossless", "aac", "all"}},
		{&s.Shrink.Bitrate, bitrates},
	} {
		if !slices.Contains(f.ok, *f.v) {
			*f.v = ""
		}
	}
	s.Fix.DiscogsToken = strings.TrimSpace(s.Fix.DiscogsToken) // pasted with a space or a new line
	if !ValidToken(s.Fix.DiscogsToken) {
		s.Fix.DiscogsToken = ""
	}
	if p := s.Add.PauseMS; p != nil && (*p < 0 || time.Duration(*p)*time.Millisecond > MaxPause) {
		s.Add.PauseMS = nil
	}
}

// ValidToken: a Discogs token as Discogs makes them, letters and digits, or
// none.
func ValidToken(t string) bool {
	return len(t) <= 100 && !strings.ContainsFunc(t, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	})
}

// ErrDamaged: the settings file isn't settings at all, so saving may replace
// it. Any other error from Load means it couldn't be read, and saving would
// lose what's in it.
var ErrDamaged = errors.New("the settings file is damaged")

// damaged is a damaged file's error: its own words, and ErrDamaged.
type damaged struct{ error }

func (d damaged) Unwrap() []error { return []error{d.error, ErrDamaged} }

// file is the settings file's name.
const file = "settings.json"

// Store keeps settings in Dir.
type Store struct{ Dir string }

// Default is the usual store: "Brennan Toolkit" in the system's config folder
// (~/Library/Application Support on macOS, $XDG_CONFIG_HOME or ~/.config on
// Linux, %AppData% on Windows).
func Default() (Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return Store{}, fmt.Errorf("can't find the settings folder: %w", err)
	}
	return Store{Dir: filepath.Join(dir, "Brennan Toolkit")}, nil
}

// Load reads the settings. No file yet gives the zero Settings and no error. A
// setting of the wrong type, or a value the app can't use, is dropped (its
// default is used) and the rest are kept. A file that can't be read as
// settings at all (damaged) gives the zero Settings and an error saying so:
// the app can mention it and go on with its defaults, and the next Save
// replaces it.
func (st Store) Load() (Settings, error) {
	var s Settings
	path := filepath.Join(st.Dir, file)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("can't read the settings: %w", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return Settings{}, fmt.Errorf("the settings file %s couldn't be read, so the defaults are used: %w", path, damaged{err})
	}
	// Setting by setting, so a value of the wrong type is dropped alone.
	decodeEach(top["add"], &s.Add)
	decodeEach(top["shrink"], &s.Shrink)
	decodeEach(top["fix"], &s.Fix)
	_ = json.Unmarshal(top["ffmpeg"], &s.FFmpeg) // a string, or left ""
	s.clean()
	return s, nil
}

// decodeEach reads raw's fields into v one at a time, keeping only those that
// read cleanly: json.Unmarshal would leave a field of the wrong type half set
// (a *bool given "yes" pointing at false).
func decodeEach[T any](raw json.RawMessage, v *T) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return
	}
	for name, value := range fields {
		one, _ := json.Marshal(map[string]json.RawMessage{name: value}) // already valid JSON
		var check T
		if json.Unmarshal(one, &check) == nil {
			_ = json.Unmarshal(one, v)
		}
	}
}

// Save writes the settings, whole: to a new file first, flushed to the disk,
// then renamed over the old one, so a crash or full disk never leaves half a
// file. Two copies of the app saving at once: the last save wins.
func (st Store) Save(s Settings) error {
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return fmt.Errorf("can't make the settings folder: %w", err)
	}
	removeStale(st.Dir)
	b, _ := json.MarshalIndent(s, "", "  ") // plain fields: can't fail
	tmp, err := os.CreateTemp(st.Dir, file+".*")
	if err != nil {
		return fmt.Errorf("can't save the settings: %w", err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone once renamed
	if err := write(tmp, append(b, '\n')); err != nil {
		return fmt.Errorf("can't save the settings: %w", err)
	}
	if err := rename(tmp.Name(), filepath.Join(st.Dir, file)); err != nil {
		return fmt.Errorf("can't save the settings: %w", err)
	}
	return nil
}

// removeStale removes temporary files left by a save that crashed. Only old
// ones: a new one may be another copy of the app's save, still going.
func removeStale(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, file+".*"))
	for _, f := range old {
		if st, err := os.Stat(f); err == nil && time.Since(st.ModTime()) > time.Hour {
			_ = os.Remove(f)
		}
	}
}

// write writes b to f, flushes it to the disk and closes it. Replaceable in tests.
var write = func(f *os.File, b []byte) error {
	_, err := f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// rename renames, trying again for a moment if the file is in use: on Windows
// a program reading the settings (another copy of the app, a virus checker)
// stops it being replaced until it's done.
func rename(from, to string) error {
	var err error
	for range 10 {
		if err = os.Rename(from, to); err == nil || !inUse(err) {
			return err
		}
		time.Sleep(retryWait)
	}
	return err
}

// retryWait is how long rename waits between tries.
var retryWait = 50 * time.Millisecond
