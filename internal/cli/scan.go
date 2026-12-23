package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// scanEnv is what the scan command needs from the system; tests replace it.
type scanEnv struct {
	find       func(configured string) (ffmpeg.Tools, error)
	prober     func(ffprobe string) library.Prober
	isTerminal func(io.Writer) bool
	now        func() time.Time
	// check runs ffprobe once before a scan: one that starts but can't work
	// (the wrong architecture, blocked by antivirus) would otherwise fail every
	// file, which looks like damaged or protected music.
	check func(ctx context.Context, ffprobe string) error
}

var env = scanEnv{
	find:       func(c string) (ffmpeg.Tools, error) { return ffmpeg.Finder{Configured: c}.Find() },
	prober:     func(p string) library.Prober { return probe.Prober{FFprobe: p} },
	isTerminal: isTerminal,
	now:        time.Now,
	check: func(ctx context.Context, ffprobe string) error {
		_, err := ffmpeg.Version(ctx, ffmpeg.Exec{}, ffprobe)
		return err
	},
}

// isTerminal: w is a console or terminal, so a progress line can be redrawn.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

type scanFlags struct {
	json      bool
	albums    bool
	drmList   string
	kind      string
	minTracks int
	ffmpeg    string
}

func newScanCmd() *cobra.Command {
	var f scanFlags
	cmd := &cobra.Command{
		Use:   "scan FOLDER",
		Short: "Look through a music folder and report what's in it",
		Long: "Scan reads every audio file under FOLDER and reports the albums, formats and file types it found,\n" +
			"and anything that needs a look: small albums, albums whose track order isn't known, and\n" +
			"copy-protected (DRM) tracks. It changes nothing.\n\n" +
			"FOLDER can be an Apple Music or iTunes library, a VinylStudio export, a backup made by a JB7,\n" +
			"or any folder of albums.",
		Example: "  brennan scan ~/Music/Music/Media/Music\n" +
			"  brennan scan --albums /Volumes/JB7STICK      (Windows: brennan scan --albums E:\\)\n" +
			"  brennan scan --drm-list drm.csv ~/Music/Music/Media/Music\n" +
			"      (Windows: brennan scan --drm-list drm.csv \"C:\\Users\\sam\\Music\\iTunes\\iTunes Media\\Music\")\n" +
			"  brennan scan --json ~/Music > library.json",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScan(cmd.Context(), args[0], f, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.json, "json", false, "print the full result as JSON, for scripts")
	fl.BoolVar(&f.albums, "albums", false, "list every album, with the folder name it gets on a JB7")
	fl.StringVar(&f.drmList, "drm-list", "", "write the copy-protected (and possibly protected) tracks to `FILE`, a new .csv file")
	fl.StringVar(&f.kind, "kind", string(library.KindAuto), "`KIND` of layout: "+kindNames()+
		" (folder: names from the tags)")
	fl.IntVar(&f.minTracks, "min-tracks", library.DefaultMinTracks, "call an album small below `N` tracks")
	fl.StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	return cmd
}

func kindNames() string {
	var s []string
	for _, k := range library.Kinds() {
		s = append(s, string(k))
	}
	return strings.Join(s, ", ")
}

func runScan(ctx context.Context, dir string, f scanFlags, stdout, stderr io.Writer) error {
	kind := library.Kind(f.kind)
	if !slices.Contains(library.Kinds(), kind) {
		return fmt.Errorf("--kind %q: use one of %s", f.kind, kindNames())
	}
	if f.minTracks < 1 {
		return fmt.Errorf("--min-tracks %d: use 1 or more", f.minTracks)
	}
	if f.drmList != "" {
		if err := checkDRMList(f.drmList); err != nil {
			return err
		}
	}
	if err := checkFolder(dir); err != nil {
		return err
	}
	prober, _, err := startProber(ctx, f.ffmpeg)
	if err != nil {
		return err
	}
	lib, err := scanFolder(ctx, dir, prober, library.Options{Kind: kind, MinTracks: f.minTracks}, stderr)
	if err != nil {
		return err
	}
	if f.drmList != "" {
		if err := writeDRMList(f.drmList, lib.Protected()); err != nil {
			return err
		}
	}
	if f.json {
		return writeJSON(stdout, lib)
	}
	return writeReport(stdout, lib, f)
}

// checkFolder: dir is a folder that can be opened.
func checkFolder(dir string) error {
	if st, err := os.Stat(dir); err != nil {
		return fmt.Errorf("can't open %s: %w", dir, errors.Unwrap(err))
	} else if !st.IsDir() {
		return fmt.Errorf("%s isn't a folder", dir)
	}
	return nil
}

// startProber finds ffmpeg and ffprobe (configured is --ffmpeg) and checks
// ffprobe runs.
func startProber(ctx context.Context, configured string) (library.Prober, ffmpeg.Tools, error) {
	tools, err := env.find(configured)
	if err != nil {
		return nil, tools, ffmpegError(err)
	}
	if err := checkTool(ctx, tools.FFprobe); err != nil {
		return nil, tools, err
	}
	return namedProber{env.prober(tools.FFprobe), tools.FFprobe}, tools, nil
}

// checkTool checks ffmpeg or ffprobe runs.
func checkTool(ctx context.Context, path string) error {
	if err := env.check(ctx, path); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s (%s) won't run: %w", strings.TrimSuffix(filepath.Base(path), ".exe"), path, err)
	}
	return nil
}

// namedProber remembers where ffprobe is, for messages.
type namedProber struct {
	library.Prober
	path string
}

// scanFolder scans dir with progress on stderr, and lists folders it couldn't open.
func scanFolder(ctx context.Context, dir string, prober library.Prober, opt library.Options, stderr io.Writer) (*library.Library, error) {
	prog := newProgress(stderr, env.isTerminal(stderr), env.now)
	opt.Prober, opt.Progress = prober, prog.report
	lib, err := library.Scan(ctx, dir, opt)
	prog.done()
	if ctx.Err() != nil {
		// Ctrl-C reaches ffprobe too, and can fail the last files before the scan
		// hears of it: don't report those as damaged.
		return nil, ctx.Err()
	}
	if err != nil {
		if np, ok := prober.(namedProber); ok && errors.Is(err, probe.ErrCantRun) {
			return nil, fmt.Errorf("ffprobe (%s) won't run: %s", np.path,
				strings.TrimPrefix(err.Error(), probe.ErrCantRun.Error()+": "))
		}
		return nil, err
	}
	for _, s := range lib.Skipped {
		_, _ = fmt.Fprintf(stderr, "Couldn't open %s: %v\n", s.Path, reason(s.Err))
	}
	return lib, nil
}

// reason is an error without the operation and path a *fs.PathError adds,
// for messages that already name the path.
func reason(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func ffmpegError(err error) error {
	var ce *ffmpeg.ConfiguredError
	if errors.As(err, &ce) {
		return fmt.Errorf("--ffmpeg: %w", err)
	}
	return errors.New("can't find ffmpeg and ffprobe, which Brennan Toolkit uses to read music files.\n" +
		"They come with Brennan Toolkit, in the same folder as brennan: keep the three together\n" +
		"(on Windows, extract the whole zip first). Or install ffmpeg, which includes both:\n" +
		"  Mac (with Homebrew):  brew install ffmpeg\n" +
		"  Windows:              winget install --id Gyan.FFmpeg   (then open a new window)\n" +
		"  Linux:                sudo apt install ffmpeg   (or your system's package manager)\n" +
		"If ffmpeg is installed somewhere else, say where with --ffmpeg")
}

// csvHeader starts every DRM list, so an earlier one can be recognised.
const csvHeader = "Artist,Album,Track,Status,File"

// checkDRMList refuses a --drm-list path that could be someone's file: it must
// end .csv and be new, or a DRM list this command wrote before (a regular file,
// not a link, starting with our header).
func checkDRMList(path string) error {
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		return fmt.Errorf("--drm-list %s: give a file name ending .csv", path)
	}
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("--drm-list: %w", err)
	}
	if st.Mode().IsRegular() {
		if f, err := os.Open(path); err == nil {
			head := make([]byte, len(csvHeader))
			_, rerr := io.ReadFull(f, head)
			_ = f.Close()
			if rerr == nil && string(head) == csvHeader {
				return nil
			}
		}
	}
	return fmt.Errorf("--drm-list %s: that file is already there and isn't a DRM list; give a new name", path)
}

// writeDRMList writes the list beside its final name, then renames it into
// place, so a failure never leaves half a file.
func writeDRMList(path string, tracks []library.ProtectedTrack) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".drm-list-*.csv")
	if err != nil {
		return fmt.Errorf("--drm-list: %w", err)
	}
	werr := library.WriteProtectedCSV(tmp, tracks)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), path)
	}
	if werr != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("--drm-list: %w", werr)
	}
	return nil
}

// progress draws one line on a terminal, redrawn at most every 100 ms. On
// anything else (a file, a pipe) it stays quiet.
type progress struct {
	w     io.Writer
	on    bool
	now   func() time.Time
	mu    sync.Mutex
	last  time.Time
	width int
}

func newProgress(w io.Writer, on bool, now func() time.Time) *progress {
	return &progress{w: w, on: on, now: now}
}

func (p *progress) report(r library.Progress) {
	if !p.on {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if t := p.now(); t.Sub(p.last) >= 100*time.Millisecond || (r.Total > 0 && r.Done == r.Total) {
		p.last = t
		line := fmt.Sprintf("Finding music files: %s", count(r.Done))
		if r.Phase == library.Reading {
			line = fmt.Sprintf("Reading files: %s of %s", count(r.Done), count(r.Total))
		}
		p.draw(line)
	}
}

func (p *progress) draw(line string) {
	pad := max(p.width-len(line), 0)
	_, _ = fmt.Fprintf(p.w, "\r%s%s", line, strings.Repeat(" ", pad))
	p.width = len(line)
}

func (p *progress) done() {
	if !p.on || p.width == 0 {
		return
	}
	p.draw("")
	_, _ = fmt.Fprint(p.w, "\r")
}

// --- the report

func writeReport(w io.Writer, lib *library.Library, f scanFlags) error {
	s := lib.Summarise()
	b := &strings.Builder{}
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(b, format, a...) }
	say("Scanned %s\n", lib.Root)
	if s.Tracks == 0 {
		say("No music files found.\n")
		return writeTrimmed(w, b.String())
	}
	say("%s in %s by %s · %s · %s\n",
		plural(s.Tracks, "track"), plural(s.Albums, "album"), plural(s.Artists, "artist"), size(s.Size), duration(s.Duration))

	say("\nFormats\n")
	t := newTable(b, "Format", "Tracks", "Bitrate")
	for _, c := range s.Codecs {
		t.row(codecName(c.Codec, c.Compressible), count(c.Tracks), bitrates(c.MinBitRate, c.MaxBitRate))
	}
	t.flush()

	say("\nFile types\n")
	t = newTable(b, "Type", "Tracks", "JB7 plays it", "Notes")
	jb7 := device.JB7()
	for _, ty := range s.Types {
		note := ""
		if ty.Protected > 0 {
			note = fmt.Sprintf("%s copy-protected (DRM)", count(ty.Protected))
		}
		if ty.MaybeProtected > 0 {
			note = joinNote(note, fmt.Sprintf("%s possibly copy-protected", count(ty.MaybeProtected)))
		}
		plays := yesNo(jb7.Plays(ty.Ext))
		if ty.Protected == ty.Tracks {
			plays = "no: can't be converted"
		}
		t.row("."+ty.Ext, count(ty.Tracks), plays, note)
	}
	t.flush()

	if f.albums {
		say("\nAlbums\n")
		t = newTable(b, "Artist", "Album", "Tracks", "On a JB7", "Needs a look")
		for _, a := range lib.Albums {
			t.row(a.Artist, a.Title, count(len(a.Tracks)), strings.Join(jb7Folders(a), ", "),
				strings.Join(albumFlags(a, lib.MinTracks), "; "))
		}
		t.flush()
	} else {
		var flagged []*library.Album
		for _, a := range lib.Albums {
			if len(albumFlags(a, lib.MinTracks)) > 0 {
				flagged = append(flagged, a)
			}
		}
		if len(flagged) > 0 {
			say("\nNeeds a look: %s\n", plural(len(flagged), "album"))
			t = newTable(b)
			for _, a := range flagged {
				t.row(a.Artist, a.Title, strings.Join(albumFlags(a, lib.MinTracks), "; "))
			}
			t.flush()
		}
	}

	drm := lib.Protected()
	if len(drm) == 0 && f.drmList != "" {
		say("\nNo copy-protected tracks; %s lists none.\n", f.drmList)
	}
	if len(drm) > 0 {
		sure := 0
		for _, t := range drm {
			if !t.Maybe {
				sure++
			}
		}
		var what []string
		if sure > 0 {
			what = append(what, plural(sure, "track")+" copy-protected (DRM)")
		}
		if n := len(drm) - sure; n > 0 {
			what = append(what, plural(n, "track")+" possibly copy-protected (unreadable)")
		}
		say("\nFound %s. These can't be converted.\n", strings.Join(what, " and "))
		if f.drmList != "" {
			say("They're listed in %s.\n", f.drmList)
		} else {
			say("To get a list of them, add --drm-list FILE.\n")
		}
	}
	return writeTrimmed(w, b.String())
}

// table lines up columns, indented under a heading. It writes to a
// strings.Builder, which can't fail.
type table struct{ tw *tabwriter.Writer }

func newTable(b *strings.Builder, header ...string) *table {
	t := &table{tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)}
	if len(header) > 0 {
		t.row(header...)
	}
	return t
}

func (t *table) row(cells ...string) {
	_, _ = io.WriteString(t.tw, "  "+strings.Join(cells, "\t")+"\t\n")
}

func (t *table) flush() { _ = t.tw.Flush() }

// writeTrimmed writes text without the spaces tabwriter leaves at line ends.
func writeTrimmed(w io.Writer, text string) error {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n"))
	return err
}

// albumFlags are the things worth a look, in words (SC-6).
func albumFlags(a *library.Album, minTracks int) []string {
	var out []string
	var drm, maybe, unreadable int
	for _, t := range a.Tracks {
		switch {
		case t.Protected:
			drm++
		case t.MaybeProtected:
			maybe++
		case t.Err != nil:
			unreadable++
		}
	}
	if drm > 0 {
		out = append(out, plural(drm, "track")+" copy-protected (DRM)")
	}
	if maybe > 0 {
		out = append(out, plural(maybe, "track")+" possibly copy-protected")
	}
	if unreadable > 0 {
		out = append(out, fmt.Sprintf("%s unreadable", plural(unreadable, "track")))
	}
	if a.OrderUnknown() {
		out = append(out, "track order unknown")
	}
	if a.Small {
		out = append(out, fmt.Sprintf("only %s (fewer than %d)", plural(len(a.Tracks), "track"), minTracks))
	}
	return out
}

// jb7Folders: the folder name, or one per disc, the album gets on a JB7.
func jb7Folders(a *library.Album) []string {
	p := device.JB7()
	var out []string
	for _, part := range a.Parts() {
		out = append(out, p.AlbumDir(device.Album{Artist: a.Artist, Title: a.Title, Compilation: a.Compilation,
			Disc: part.Disc, Suffix: a.Suffix}))
	}
	return out
}

var codecNames = map[string]string{
	"mp3": "MP3", "aac": "AAC", "alac": "Apple Lossless (ALAC)", "flac": "FLAC", "vorbis": "Ogg Vorbis",
	"opus": "Opus", "wmav1": "WMA", "wmav2": "WMA", "wmapro": "WMA Pro", "wmalossless": "WMA Lossless",
	"ape": "Monkey's Audio (APE)", "wavpack": "WavPack", "unreadable": "Couldn't be read",
}

func codecName(c string, lossless bool) string {
	name, ok := codecNames[c]
	switch {
	case ok:
	case strings.HasPrefix(c, "pcm_"):
		name = "PCM, as in WAV and AIFF (" + c + ")"
	default:
		name = c
	}
	if lossless && !strings.Contains(strings.ToLower(name), "lossless") {
		name += ", lossless"
	}
	return name
}

func bitrates(lo, hi int64) string {
	k := func(b int64) string { return fmt.Sprintf("%dk", (b+500)/1000) }
	switch {
	case hi == 0:
		return "-"
	case k(lo) == k(hi):
		return k(hi)
	}
	return k(lo) + "–" + k(hi)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no: converted when added"
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return count(n) + " " + word + "s"
}

// count writes n with thousands separators: 12,345.
func count(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func size(b int64) string {
	units := []string{"bytes", "KB", "MB", "GB", "TB"}
	v, i := float64(b), 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d bytes", b)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func duration(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	days, hours, mins := m/(24*60), m/60%24, m%60
	switch {
	case days > 0:
		return fmt.Sprintf("%d d %d h", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d h %d min", hours, mins)
	case mins == 0:
		return "under 1 min"
	}
	return fmt.Sprintf("%d min", mins)
}

// --- JSON

type jsonLibrary struct {
	Schema  int           `json:"schema"`
	Root    string        `json:"root"`
	Summary jsonSummary   `json:"summary"`
	Albums  []jsonAlbum   `json:"albums"`
	Skipped []jsonSkipped `json:"skipped"`
}

type jsonSummary struct {
	Tracks          int         `json:"tracks"`
	Albums          int         `json:"albums"`
	Artists         int         `json:"artists"`
	Bytes           int64       `json:"bytes"`
	DurationSeconds float64     `json:"duration_seconds"`
	Codecs          []jsonCodec `json:"codecs"`
	Types           []jsonType  `json:"file_types"`
}

type jsonCodec struct {
	Codec      string `json:"codec"`
	Tracks     int    `json:"tracks"`
	MinBitRate int64  `json:"min_bit_rate"`
	MaxBitRate int64  `json:"max_bit_rate"`
	Lossless   bool   `json:"lossless"`
}

type jsonType struct {
	Ext            string `json:"ext"`
	Tracks         int    `json:"tracks"`
	Protected      int    `json:"protected"`
	MaybeProtected int    `json:"maybe_protected"`
	JB7Plays       bool   `json:"jb7_plays"`
}

type jsonAlbum struct {
	Dir            string      `json:"dir"`
	Artist         string      `json:"artist"`
	Title          string      `json:"title"`
	Kind           string      `json:"kind"`
	Compilation    bool        `json:"compilation"`
	Disc           int         `json:"disc"`
	Suffix         string      `json:"suffix"`
	Small          bool        `json:"small"`
	OrderUnknown   bool        `json:"order_unknown"`
	Protected      bool        `json:"protected"`
	MaybeProtected bool        `json:"maybe_protected"`
	JB7Folders     []string    `json:"jb7_folders"`
	Tracks         []jsonTrack `json:"tracks"`
}

type jsonTrack struct {
	Path            string  `json:"path"`
	Title           string  `json:"title"`
	Artist          string  `json:"artist"`
	Disc            int     `json:"disc"`
	Number          int     `json:"number"`
	Bytes           int64   `json:"bytes"`
	Codec           string  `json:"codec"`
	BitRate         int64   `json:"bit_rate"`
	SampleRate      int     `json:"sample_rate"`
	Channels        int     `json:"channels"`
	BitsPerSample   int     `json:"bits_per_sample"`
	DurationSeconds float64 `json:"duration_seconds"`
	HasCover        bool    `json:"has_cover"`
	Protected       bool    `json:"protected"`
	MaybeProtected  bool    `json:"maybe_protected"`
	Error           string  `json:"error,omitempty"`
}

type jsonSkipped struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// memoryAddress is the " @ 0x7f…" ffmpeg puts in messages, different every run.
var memoryAddress = regexp.MustCompile(` @ 0x[0-9a-fA-F]+`)

func writeJSON(w io.Writer, lib *library.Library) error {
	s := lib.Summarise()
	out := jsonLibrary{Schema: 1, Root: lib.Root, Albums: []jsonAlbum{}, Skipped: []jsonSkipped{}, Summary: jsonSummary{
		Tracks: s.Tracks, Albums: s.Albums, Artists: s.Artists, Bytes: s.Size, DurationSeconds: s.Duration.Seconds(),
		Codecs: []jsonCodec{}, Types: []jsonType{},
	}}
	for _, c := range s.Codecs {
		out.Summary.Codecs = append(out.Summary.Codecs, jsonCodec{c.Codec, c.Tracks, c.MinBitRate, c.MaxBitRate, c.Compressible})
	}
	for _, t := range s.Types {
		out.Summary.Types = append(out.Summary.Types, jsonType{t.Ext, t.Tracks, t.Protected, t.MaybeProtected, device.JB7().Plays(t.Ext)})
	}
	for _, a := range lib.Albums {
		ja := jsonAlbum{Dir: a.Dir, Artist: a.Artist, Title: a.Title, Kind: string(a.Kind), Compilation: a.Compilation,
			Disc: a.Disc, Suffix: a.Suffix, Small: a.Small, OrderUnknown: a.OrderUnknown(), Protected: a.Protected(),
			MaybeProtected: slices.ContainsFunc(a.Tracks, func(t *library.Track) bool { return t.MaybeProtected }),
			JB7Folders:     jb7Folders(a), Tracks: []jsonTrack{}}
		for _, t := range a.Tracks {
			jt := jsonTrack{Path: t.Path, Title: t.Title(), Artist: t.Artist(), Disc: t.Disc, Number: t.Number, Bytes: t.Size,
				Codec: t.Info.Codec, BitRate: t.Info.BitRate, SampleRate: t.Info.SampleRate, Channels: t.Info.Channels,
				BitsPerSample: t.Info.BitsPerSample, DurationSeconds: t.Info.Duration.Seconds(), HasCover: t.Info.HasCover,
				Protected: t.Protected, MaybeProtected: t.MaybeProtected}
			if t.Err != nil {
				jt.Error = memoryAddress.ReplaceAllString(t.Err.Error(), "")
			}
			ja.Tracks = append(ja.Tracks, jt)
		}
		out.Albums = append(out.Albums, ja)
	}
	for _, s := range lib.Skipped {
		out.Skipped = append(out.Skipped, jsonSkipped{s.Path, s.Err.Error()})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
