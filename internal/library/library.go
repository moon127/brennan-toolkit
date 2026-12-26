// Package library scans a music folder into artists, albums and tracks, and
// flags what needs attention: DRM-protected tracks, small albums and albums
// whose play order is unknown (SC-1..SC-9). It reads; it never changes anything.
// Device naming is not its business: it stays device-neutral (D16).
package library

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/moon127/brennan-toolkit/internal/layout"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// extensions are the audio files a scan looks at (SC-3), lower case.
var extensions = []string{"mp3", "m4a", "m4p", "mp4", "aac", "flac", "wav", "wave", "aiff", "aif", "wma", "ogg",
	"opus", "ape", "wv"}

// IsAudio reports whether a file name has one of the extensions a scan reads.

// The names an album gets when neither its tags nor its folders give one.
const (
	UnknownArtist = "Unknown Artist"
	UnknownAlbum  = "Unknown Album"
)

func IsAudio(name string) bool {
	return slices.Contains(extensions, strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")))
}

// DefaultMinTracks is the default for Options.MinTracks (SC-6).
const DefaultMinTracks = 4

// CompilationArtist is the artist shown for a compilation. It's for display:
// a device names compilations its own way (the JB7 uses "Various").
const CompilationArtist = "Various Artists"

// Prober inspects one file. probe.Prober is the real one.
type Prober interface {
	Probe(ctx context.Context, path string) (probe.Info, error)
}

// Kind is what sort of library this is, which decides where album names come
// from (plan §4.1). Auto guesses per folder.
type Kind string

// The kinds of library.
const (
	KindAuto        Kind = "auto"
	KindITunes      Kind = "itunes"      // Artist/Album/track: names from the folders
	KindVinylStudio Kind = "vinylstudio" // "Artist   Album"/track, as VinylStudio and the JB7 name them
	KindFolder      Kind = "folder"      // any folders: names from the tags, folder names as a fallback
)

// Kinds lists the kinds, for flags and menus.
func Kinds() []Kind { return []Kind{KindAuto, KindITunes, KindVinylStudio, KindFolder} }

// Label is the kind's name for people.
func (k Kind) Label() string {
	switch k {
	case KindITunes:
		return "iTunes (Artist/Album)"
	case KindVinylStudio:
		return "VinylStudio or JB7 (Artist   Album)"
	case KindFolder:
		return "Any folders (names from tags)"
	}
	return "Work it out"
}

// Phase is the stage a scan is at, for progress.
type Phase string

// The scan phases.
const (
	Finding Phase = "finding" // walking the folders; Done counts files found, Total is 0
	Reading Phase = "reading" // probing files: Done of Total
)

// Progress is one progress report.
type Progress struct {
	Phase       Phase
	Done, Total int
}

// Options control a scan.
type Options struct {
	Prober    Prober
	Kind      Kind // "" means KindAuto
	MinTracks int  // an album with fewer tracks is flagged as small; 0 means DefaultMinTracks
	Workers   int  // files probed at once; 0 means one per CPU
	// Progress, if set, is told how the scan is going. Calls come one at a time,
	// but from several goroutines: keep it quick.
	Progress func(Progress)
}

// Track is one audio file.
type Track struct {
	Path     string // absolute
	Name     string // the file name
	Size     int64
	Info     probe.Info
	Err      error // ffprobe couldn't read it; Info is empty
	Disc     int   // from a disc folder, the tags or a "1-01" prefix; 0 if unknown
	Number   int   // from the tags or the file name; 0 if unknown
	numbered bool  // the file name starts with a number
	sided    bool  // the album is in side order, and the file name may start with its position
	entry    int   // position in its folder as the file system lists it
	// Protected: DRM, from the .m4p extension or a protected codec (SC-5).
	Protected bool
	// MaybeProtected: an .m4a or .mp4 that ffprobe couldn't read. It may be
	// protected, or just damaged (SC-5).
	MaybeProtected bool
}

var numberPrefix = regexp.MustCompile(`^\d+[ .\-_)]+\s*`)

// Title is the track's title: its tag, or else its file name without the
// extension, disc prefix and track number (LY-9) and, in a JB7-style
// "Artist   Title" name, without the artist.
func (t *Track) Title() string {
	if t.Info.Tags.Title != "" {
		return t.Info.Tags.Title
	}
	_, title := t.nameParts()
	return title
}

// Sided reports whether the track's album plays in side order (A1, A2,
// B1…), its number taken from its side position (D78).
func (t *Track) Sided() bool { return t.sided }

// Artist is the track's own artist: its tag, or else the "Artist" of a
// JB7-style "Artist   Title" file name (the JB7 names a compilation's tracks
// that way, with no tags). Empty if neither says.
func (t *Track) Artist() string {
	if t.Info.Tags.Artist != "" {
		return t.Info.Tags.Artist
	}
	artist, _ := t.nameParts()
	return artist
}

// nameParts reads "[D-]NN Artist   Title.ext", or any part of it, or a
// record's "A1-Title.ext".
func (t *Track) nameParts() (artist, title string) {
	name := strings.TrimSuffix(t.Name, filepath.Ext(t.Name))
	if _, rest, ok := layout.NamePosition(name); ok && t.sided {
		return "", rest
	}
	if _, rest, ok := layout.ParseDiscPrefix(name); ok {
		name = rest
	}
	if s := numberPrefix.ReplaceAllString(name, ""); s != "" {
		name = s
	}
	if parts := twoSpaces.Split(strings.TrimSpace(name), 2); len(parts) == 2 && parts[0] != "" && parts[1] != "" {
		return parts[0], parts[1]
	}
	return "", name
}

var twoSpaces = regexp.MustCompile(`\s{2,}`)

// Album is one album: a folder of tracks, or a folder of disc folders.
type Album struct {
	Dir    string // absolute; stable across scans, so it identifies the album
	Artist string
	Title  string
	Kind   Kind   // how the names were read: KindITunes, KindVinylStudio or KindFolder
	Suffix string // a VinylStudio or JB7 folder's "[DL]"-style suffix, kept for the device name (LY-4)
	// FolderOrder: a JB7 backup, whose unnumbered tracks play in the folder's own
	// order (§2.0.1), so that order is kept and isn't "unknown".
	FolderOrder bool
	Compilation bool     // its tracks keep their own artists
	Disc        int      // this folder is one disc of several ("… CD2"); 0 otherwise
	Tracks      []*Track // in play order
	Small       bool     // fewer tracks than Options.MinTracks (SC-6)
}

// Protected reports whether any track is DRM-protected (SC-6).
func (a *Album) Protected() bool {
	return slices.ContainsFunc(a.Tracks, func(t *Track) bool { return t.Protected })
}

// OrderUnknown reports whether some track has no number in its tags or file
// name, so the play order is a guess (SC-6).
func (a *Album) OrderUnknown() bool {
	return !a.FolderOrder && slices.ContainsFunc(a.Tracks, func(t *Track) bool { return t.Number == 0 })
}

// Discs lists the disc numbers the album's tracks are on, sorted; nil for a
// single disc.
func (a *Album) Discs() []int {
	var discs []int
	for _, t := range a.Tracks {
		if t.Disc > 0 && !slices.Contains(discs, t.Disc) {
			discs = append(discs, t.Disc)
		}
	}
	slices.Sort(discs)
	if len(discs) < 2 {
		return nil
	}
	return discs
}

// Part is one disc of an album, or the whole of a single-disc album.
type Part struct {
	Disc   int // 0 for a single-disc album
	Tracks []*Track
}

// Parts splits the album by disc, which is how it goes onto a device: one
// folder per part ("Album CD1", "Album CD2", LY-3). Tracks with no disc go with
// the first disc. A single-disc album is one part: Disc 0, or this folder's
// Disc when it is one disc of several ("Album CD2").
func (a *Album) Parts() []Part {
	discs := a.Discs()
	if discs == nil {
		return []Part{{Disc: a.Disc, Tracks: a.Tracks}}
	}
	parts := make([]Part, len(discs))
	for i, d := range discs {
		parts[i].Disc = d
	}
	for _, t := range a.Tracks {
		i := max(slices.Index(discs, t.Disc), 0)
		parts[i].Tracks = append(parts[i].Tracks, t)
	}
	return parts
}

// PlayOrder is the tracks in the order they play: by disc, then track number,
// then file name in natural order ("2" before "10"). Tracks without a number
// come after the numbered ones on their disc. (Mixing them by name instead
// wouldn't be a consistent order: 2 "a" < "m" < 1 "z" < 2 "a".) A track with
// no disc counts as disc 1. In a JB7 backup, tracks without numbers keep the
// folder's own order, which is the order the JB7 plays them in.
func (a *Album) PlayOrder() []*Track {
	out := slices.Clone(a.Tracks)
	slices.SortStableFunc(out, func(x, y *Track) int {
		if dx, dy := max(x.Disc, 1), max(y.Disc, 1); dx != dy {
			return dx - dy
		}
		if (x.Number == 0) != (y.Number == 0) {
			if x.Number == 0 {
				return 1
			}
			return -1
		}
		if x.Number != y.Number {
			return x.Number - y.Number
		}
		if a.FolderOrder && x.entry != y.entry {
			return x.entry - y.entry
		}
		return naturalCompare(x.Name, y.Name)
	})
	return out
}

// Artist is one artist and their albums.
type Artist struct {
	Name   string
	Albums []*Album
}

// Skipped is a folder the scan couldn't open.
type Skipped struct {
	Path string
	Err  error
}

// Library is the result of a scan.
type Library struct {
	Root      string   // the folder scanned (inside hardfi/music on a JB7 backup drive, SC-2)
	Albums    []*Album // by artist, then title, ignoring case
	Skipped   []Skipped
	MinTracks int
}

// Artists groups the albums by artist, ignoring case, in order (SC-8: choosing
// an artist chooses all their albums).
func (l *Library) Artists() []Artist {
	var out []Artist
	for _, a := range l.Albums {
		if n := len(out); n > 0 && strings.EqualFold(out[n-1].Name, a.Artist) {
			out[n-1].Albums = append(out[n-1].Albums, a)
			continue
		}
		out = append(out, Artist{Name: a.Artist, Albums: []*Album{a}})
	}
	return out
}

// Album returns the album in dir, or nil.
func (l *Library) Album(dir string) *Album {
	for _, a := range l.Albums {
		if a.Dir == dir {
			return a
		}
	}
	return nil
}

// Root finds where to scan: dir itself or, for a JB7 backup drive (a hardfi
// folder and nothing else that could hold music), its hardfi/music or hardfi
// folder (SC-2). A library that just happens to hold a hardfi folder is
// scanned whole.
func Root(dir string) string {
	if filepath.Base(dir) == "hardfi" && isDir(filepath.Join(dir, "music")) {
		return filepath.Join(dir, "music")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir
	}
	hasHardfi := false
	for _, e := range entries {
		switch {
		case e.IsDir() && e.Name() == "hardfi":
			hasHardfi = true
		case skip(e.Name()) || hiddenByAttribute(e):
		case e.IsDir() || IsAudio(e.Name()):
			return dir // other music could be here
		}
	}
	if !hasHardfi {
		return dir
	}
	for _, sub := range []string{filepath.Join("hardfi", "music"), "hardfi"} {
		if isDir(filepath.Join(dir, sub)) {
			return filepath.Join(dir, sub)
		}
	}
	return dir
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// ErrNoProber means Options.Prober wasn't set.
var ErrNoProber = errors.New("library: no prober")

// Scan reads every album under dir (see Root). It skips hidden entries and
// system folders, and doesn't follow links to folders. A file that can't be
// read is kept, with Err set; a folder that can't be opened is listed in
// Skipped. If ffprobe can't run at all, or ctx is cancelled, the scan stops
// with an error.
func Scan(ctx context.Context, dir string, opt Options) (*Library, error) {
	if opt.Prober == nil {
		return nil, ErrNoProber
	}
	if opt.MinTracks <= 0 {
		opt.MinTracks = DefaultMinTracks
	}
	if opt.Kind == "" {
		opt.Kind = KindAuto
	}
	root, err := filepath.Abs(Root(dir))
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(root); err != nil {
		return nil, err
	} else if !st.IsDir() {
		return nil, &fs.PathError{Op: "scan", Path: root, Err: errors.New("not a folder")}
	}

	lib := &Library{Root: root, MinTracks: opt.MinTracks}
	albums, err := findAlbums(ctx, root, opt, lib)
	if err != nil {
		return nil, err
	}
	if err := probeAll(ctx, albums, opt); err != nil {
		return nil, err
	}
	for _, a := range albums {
		finishAlbum(root, a, opt)
	}
	slices.SortStableFunc(albums, func(x, y *Album) int {
		if c := compareFold(x.Artist, y.Artist); c != 0 {
			return c
		}
		if c := compareFold(x.Title, y.Title); c != 0 {
			return c
		}
		if x.Disc != y.Disc {
			return x.Disc - y.Disc
		}
		return strings.Compare(x.Dir, y.Dir)
	})
	lib.Albums = albums
	return lib, nil
}

func compareFold(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }

// systemFolders are Windows' own folders at a drive's root, never music.
var systemFolders = []string{"$recycle.bin", "recycler", "system volume information"}

// skip reports whether a file or folder is hidden or the system's own.
// Hidden: a scan passes over it, as hidden (a leading "." or, on Windows, the
// hidden attribute) or a folder the system keeps for itself.
func Hidden(e fs.DirEntry) bool { return skip(e.Name()) || hiddenByAttribute(e) }

func skip(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains(systemFolders, strings.ToLower(name))
}

var discFolder = regexp.MustCompile(`(?i)^(?:cd|dis[ck])\s*(\d+)$`)

// albumDir is the album a folder of tracks belongs to: the folder itself, or
// for a disc folder ("CD1", "Disc 2") its parent, with the disc number.
func albumDir(root, dir string) (string, int) {
	if dir != root {
		if m := discFolder.FindStringSubmatch(filepath.Base(dir)); m != nil {
			n, _ := strconv.Atoi(m[1])
			return filepath.Dir(dir), n
		}
	}
	return dir, 0
}

// findAlbums walks root: every folder holding audio files is an album, or a
// disc of one.
func findAlbums(ctx context.Context, root string, opt Options, lib *Library) ([]*Album, error) {
	byDir := map[string]*Album{}
	entries := map[string]map[string]int{}
	var order []*Album
	found := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if path == root {
				return err
			}
			lib.Skipped = append(lib.Skipped, Skipped{Path: path, Err: err})
			return nil // an unreadable folder doesn't stop the scan
		}
		if path != root && (skip(d.Name()) || hiddenByAttribute(d)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// WalkDir doesn't follow links; a link to a file is still read.
		if d.IsDir() || !IsAudio(d.Name()) {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			lib.Skipped = append(lib.Skipped, Skipped{Path: path, Err: err}) // a broken link
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		folder := filepath.Dir(path)
		dir, disc := albumDir(root, folder)
		a := byDir[dir]
		if a == nil {
			a = &Album{Dir: dir}
			byDir[dir] = a
			order = append(order, a)
		}
		if _, ok := entries[folder]; !ok {
			entries[folder] = entryOrder(folder)
		}
		a.Tracks = append(a.Tracks, &Track{Path: path, Name: d.Name(), Size: info.Size(), Disc: disc,
			numbered: layout.HasTrackNumber(d.Name()), entry: entries[folder][d.Name()]})
		found++
		if opt.Progress != nil && found%100 == 0 {
			opt.Progress(Progress{Phase: Finding, Done: found})
		}
		return nil
	})
	if err == nil && opt.Progress != nil {
		opt.Progress(Progress{Phase: Finding, Done: found})
	}
	return order, err
}

// entryOrder is each name's position in dir as the file system lists it,
// unsorted (os.ReadDir sorts). On the JB7's FAT drive that's the play order.
func entryOrder(dir string) map[string]int {
	pos := map[string]int{}
	f, err := os.Open(dir)
	if err != nil {
		return pos
	}
	defer func() { _ = f.Close() }()
	names, _ := f.Readdirnames(-1)
	for i, n := range names {
		pos[n] = i
	}
	return pos
}

// probeAll probes every track, Workers at a time. It stops at the first sign
// that ffprobe can't run, or when ctx ends.
func probeAll(ctx context.Context, albums []*Album, opt Options) error {
	var tracks []*Track
	for _, a := range albums {
		tracks = append(tracks, a.Tracks...)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	workers := opt.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	jobs := make(chan *Track)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range min(workers, max(len(tracks), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				probeOne(ctx, opt.Prober, t)
				if errors.Is(t.Err, probe.ErrCantRun) {
					cancel(t.Err)
				}
				if opt.Progress != nil {
					mu.Lock()
					done++
					opt.Progress(Progress{Phase: Reading, Done: done, Total: len(tracks)})
					mu.Unlock()
				}
			}
		}()
	}
send:
	for _, t := range tracks {
		select {
		case jobs <- t:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	return context.Cause(ctx)
}

func probeOne(ctx context.Context, p Prober, t *Track) {
	ext := strings.ToLower(filepath.Ext(t.Name))
	t.Info, t.Err = p.Probe(ctx, t.Path)
	switch {
	case ext == ".m4p", t.Info.Protected:
		t.Protected = true
	case t.Err != nil && (ext == ".m4a" || ext == ".mp4") && t.Size > 0 &&
		ctx.Err() == nil && !errors.Is(t.Err, probe.ErrNoAudio) && !errors.Is(t.Err, probe.ErrCantRun):
		// An iTunes file ffprobe can't read may be protected, or damaged (SC-5).
		t.MaybeProtected = true
	}
	tags := t.Info.Tags
	if t.Disc == 0 {
		t.Disc = tags.Disc
	}
	name := t.Name
	if d, rest, ok := layout.ParseDiscPrefix(name); ok {
		name = rest
		if t.Disc == 0 {
			t.Disc = d
		}
	}
	t.Number = tags.Track
	if d := leadingDigits(name); t.Number == 0 && t.numbered && len(d) <= 3 {
		t.Number, _ = strconv.Atoi(d) // more digits is a date or an ID, not a track
	}
}

var (
	jb7Disc  = regexp.MustCompile(`^(.*\S) CD(\d+)$`)
	suffixes = regexp.MustCompile(`(?:\s*\[[^\[\]]*\])+$`)
)

var variousNames = []string{"various", "various artists", "va", "compilations"}

// finishAlbum sets the album's names and flags (SC-1, SC-6).
func finishAlbum(root string, a *Album, opt Options) {
	name := filepath.Base(a.Dir)
	rel, _ := filepath.Rel(root, a.Dir)
	depth := 0
	if rel != "." {
		depth = len(strings.Split(rel, string(filepath.Separator)))
	}
	tagArtist, tagAlbum, tagsAgree := tagNames(a)
	parent := filepath.Base(filepath.Dir(a.Dir))
	// An album folder in a JB7's hardfi/music, however deep the scan began.
	onJB7 := parent == "music" && filepath.Base(filepath.Dir(filepath.Dir(a.Dir))) == "hardfi"

	kind := opt.Kind
	if kind == KindAuto {
		switch {
		case onJB7:
			kind = KindVinylStudio
		// "Artist   Album" only directly under the root (VinylStudio's export,
		// the JB7's music folder): elsewhere a double space is just a typo.
		case depth == 1 && strings.Contains(strings.TrimSpace(name), "  "):
			kind = KindVinylStudio
		// Artist/Album, unless the tracks' own tags all say another artist (a
		// Downloads/Bandcamp/Album folder isn't by "Bandcamp").
		case depth == 2 && (!tagsAgree || strings.EqualFold(tagArtist, parent) || compilationTags(a)):
			kind = KindITunes
		default:
			kind = KindFolder
		}
	}
	if kind == KindVinylStudio {
		if artist, title := layout.ParseAlbumDir(name); artist != title || twoSpaces.MatchString(strings.TrimSpace(name)) {
			a.Artist, a.Title = artist, title
			a.Suffix = strings.TrimSpace(suffixes.FindString(strings.TrimSpace(name)))
			if m := jb7Disc.FindStringSubmatch(a.Title); m != nil { // "Album CD2", as the JB7 names discs
				a.Title = m[1]
				a.Disc, _ = strconv.Atoi(m[2])
			}
		} else {
			kind = KindFolder // no "Artist   Album" in this name: use the tags
		}
	}
	a.Kind = kind
	a.FolderOrder = onJB7
	switch kind {
	case KindVinylStudio:
	case KindITunes:
		a.Title = name
		if depth >= 2 {
			a.Artist = parent
			// "Dido/Dido - No Angel", as a record program's folders sorted by
			// artist are: the album is "No Angel" (D78).
			if t, ok := strings.CutPrefix(name, parent+" - "); ok && strings.TrimSpace(t) != "" {
				a.Title = strings.TrimSpace(t)
			}
		}
	default:
		a.Artist, a.Title = tagArtist, tagAlbum
		// No tags to go by: a folder named "Artist - Album", as VinylFlow
		// names them, chosen itself or at the top of the folder chosen (D78).
		if artist, title, ok := strings.Cut(name, " - "); ok && tagArtist == "" && tagAlbum == "" && depth <= 1 &&
			strings.TrimSpace(artist) != "" && strings.TrimSpace(title) != "" {
			a.Artist, a.Title = strings.TrimSpace(artist), strings.TrimSpace(title)
		}
		if a.Title == "" {
			a.Title = name
		}
		if a.Artist == "" && depth > 1 {
			a.Artist = parent
		}
	}
	if slices.Contains(variousNames, strings.ToLower(a.Artist)) || compilationTags(a) {
		a.Compilation = true
		a.Artist = CompilationArtist
	}
	if a.Artist == "" {
		a.Artist = firstNonEmpty(tagArtist, UnknownArtist)
	}
	if a.Title == "" {
		a.Title = UnknownAlbum
	}
	if a.Disc > 0 {
		for _, t := range a.Tracks {
			if t.Disc == 0 {
				t.Disc = a.Disc
			}
		}
	}
	sides(a)
	a.Small = len(a.Tracks) < opt.MinTracks
	a.Tracks = a.PlayOrder()
}

// sides puts an album recorded from a record in the order of its tracks'
// side positions (A1, A2, B1…), from their tags or, failing those, their file
// names ("A1-Title.flac", as VinylFlow names them, but not in a JB7 backup):
// numbered 1 to N in that order, as one album, so a double LP isn't split by
// record (D78). Only when every track has a position and, read from file
// names alone, the sides start at A (so "B52 - Song" isn't taken for side
// B). Two at one place leave the order as it was, unless the album's discs
// (folders or tags) are records of their own, each with its sides: then it's
// in side order disc by disc, each disc numbered from 1.
func sides(a *Album) {
	pos := make(map[*Track]layout.Position, len(a.Tracks))
	fromTags, first := true, 0
	for _, t := range a.Tracks {
		p, ok := layout.ParsePosition(t.Info.Tags.Position)
		if !ok {
			fromTags = false
			if a.FolderOrder {
				return
			}
			if p, _, ok = layout.NamePosition(strings.TrimSuffix(t.Name, filepath.Ext(t.Name))); !ok {
				return
			}
		}
		pos[t] = p
		if first == 0 || p.Side < first {
			first = p.Side
		}
	}
	if len(pos) == 0 || first != 1 && !fromTags {
		return
	}
	if inOrder(a.Tracks, pos, func(*Track) int { return 0 }) {
		for _, t := range a.Tracks {
			t.Disc = a.Disc // one album, the folder's disc if it's one
		}
		return
	}
	// Two at one place: records of their own, each its disc?
	if a.Discs() != nil {
		inOrder(a.Tracks, pos, func(t *Track) int { return max(t.Disc, 1) })
	}
}

// inOrder numbers the tracks by disc (as disc gives it), then position, and
// marks them in side order; one disc keeps the folder's disc. Not when two
// share a place on a disc.
func inOrder(tracks []*Track, pos map[*Track]layout.Position, disc func(*Track) int) bool {
	order := slices.Clone(tracks)
	slices.SortStableFunc(order, func(x, y *Track) int {
		if c := cmp.Compare(disc(x), disc(y)); c != 0 {
			return c
		}
		switch px, py := pos[x], pos[y]; {
		case px.Less(py):
			return -1
		case py.Less(px):
			return 1
		}
		return naturalCompare(x.Name, y.Name)
	})
	for i := 1; i < len(order); i++ {
		if disc(order[i]) == disc(order[i-1]) && pos[order[i]] == pos[order[i-1]] {
			return false // two tracks at one place: not a record's order
		}
	}
	n, last := 0, 0
	for _, t := range order {
		if d := disc(t); d != last {
			n, last = 0, d
		}
		n++
		t.Number, t.sided = n, true
	}
	return true
}

// tagNames: the album artist (or, failing that, the artist) and album most
// tracks agree on, and whether every track has both and they all agree.
func tagNames(a *Album) (artist, album string, agree bool) {
	artists, albums := map[string]int{}, map[string]int{}
	for _, t := range a.Tracks {
		tg := t.Info.Tags
		if v := firstNonEmpty(tg.AlbumArtist, tg.Artist); v != "" {
			artists[v]++
		}
		if tg.Album != "" {
			albums[tg.Album]++
		}
	}
	artist, album = mostCommon(artists), mostCommon(albums)
	n := len(a.Tracks)
	agree = artist != "" && album != "" && artists[artist] == n && albums[album] == n
	return artist, album, agree
}

// compilationTags: most of the album's tracks are tagged as a compilation.
func compilationTags(a *Album) bool {
	n := 0
	for _, t := range a.Tracks {
		if t.Info.Tags.Compilation {
			n++
		}
	}
	return n*2 > len(a.Tracks)
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func mostCommon(m map[string]int) string {
	best, n := "", 0
	for k, c := range m {
		if c > n || (c == n && k < best) {
			best, n = k, c
		}
	}
	return best
}

// naturalCompare orders names with their numbers by value ("2 x" before
// "10 x"), and otherwise ignores case.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := leadingDigits(a), leadingDigits(b)
		if da != "" && db != "" {
			na, nb := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if len(na) != len(nb) {
				return len(na) - len(nb)
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		if ca, cb := unicode.ToLower(ra), unicode.ToLower(rb); ca != cb {
			return int(ca) - int(cb)
		}
		a, b = a[na:], b[nb:]
	}
	return len(a) - len(b)
}

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// FolderImages names the album pictures in dir, best first: cover, folder or
// front, then any other picture that isn't named as another part of the art
// (a back, disc or booklet), nor bigger than MaxFolderImage.
func FolderImages(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var found []string
	for _, e := range entries {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".jpg", ".jpeg", ".png":
			info, err := e.Info()
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") || err != nil || info.Size() > MaxFolderImage || notFront(e.Name()) {
				continue
			}
			found = append(found, e.Name())
		}
	}
	rank := func(f string) int {
		for i, name := range []string{"cover", "folder", "front"} {
			if strings.EqualFold(strings.TrimSuffix(f, filepath.Ext(f)), name) {
				return i
			}
		}
		return 3
	}
	slices.SortStableFunc(found, func(a, b string) int { return rank(a) - rank(b) })
	return found
}

// MaxFolderImage is the biggest album picture used: a bigger one is a scan,
// too big to copy into each track, or for a player to show.
const MaxFolderImage = 4 << 20

// notFront: a picture's name says it's another part of the album's art.
func notFront(name string) bool {
	n := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	for _, w := range []string{"back", "cd", "disc", "disk", "booklet", "inside", "inlay", "tray", "rear", "label", "spine", "insert"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}
