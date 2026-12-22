// Package ffmpeg finds the ffmpeg and ffprobe programs and runs them (D3, D4).
//
// Lookup order: a path the user configured, then the copy bundled next to
// Brennan Toolkit, then PATH. That order also meets the LGPL: users can swap in
// their own ffmpeg. Callers must always pass -map (docs/dev/FFMPEG.md): our build
// has no video encoders, so ffmpeg fails if it tries to encode cover art.
package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Source says where a Tools came from.
type Source string

// The places Find looks, in order.
const (
	FromConfigured Source = "configured"
	FromBundled    Source = "bundled"
	FromPath       Source = "PATH"
)

// Tools are the two programs, found together.
type Tools struct {
	FFmpeg  string
	FFprobe string
	From    Source
}

// ErrNotFound means no usable ffmpeg and ffprobe were found.
var ErrNotFound = errors.New("ffmpeg and ffprobe not found")

// ConfiguredError means the configured path doesn't hold a usable pair. It wraps
// ErrNotFound, and names exactly what was tried, so the setting can be fixed.
type ConfiguredError struct {
	Tried []string
}

func (e *ConfiguredError) Error() string {
	return "the configured ffmpeg isn't usable: need runnable " + strings.Join(e.Tried, " and ")
}

func (e *ConfiguredError) Unwrap() error { return ErrNotFound }

// macFolders are where Homebrew and MacPorts install ffmpeg. An app opened from
// Finder gets a minimal PATH without them.
var macFolders = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}

// Finder looks for the tools. The zero value uses the real system; tests set
// the function fields.
type Finder struct {
	// Configured is a folder holding ffmpeg and ffprobe, or the path to an ffmpeg
	// program (used as it is, with ffprobe looked for beside it). Empty means not
	// configured.
	Configured string
	// Executable returns Brennan Toolkit's own path (default os.Executable).
	Executable func() (string, error)
	// LookPath searches PATH (default exec.LookPath).
	LookPath func(string) (string, error)
	// GOOS is the system to name programs for (default runtime.GOOS).
	GOOS string
	// Extra folders tried after PATH (default: Homebrew's and MacPorts' on macOS).
	Extra []string
}

// Find returns the first complete pair, in lookup order. A configured path that
// doesn't hold a usable pair is a *ConfiguredError rather than a silent
// fallback, so a typo in the setting isn't hidden.
func (f Finder) Find() (Tools, error) {
	goos := f.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	exe := ""
	if goos == "windows" {
		exe = ".exe"
	}
	usable := isProgram

	if f.Configured != "" {
		ff := filepath.Join(f.Configured, "ffmpeg"+exe)
		fp := filepath.Join(f.Configured, "ffprobe"+exe)
		if st, err := os.Stat(f.Configured); err == nil && !st.IsDir() {
			ff = f.Configured
			base := filepath.Base(ff)
			probe := "ffprobe" + exe
			if rest, ok := strings.CutPrefix(base, "ffmpeg"); ok {
				probe = "ffprobe" + rest // ffmpeg-7 → ffprobe-7
			}
			fp = filepath.Join(filepath.Dir(ff), probe)
		}
		if usable(ff) && usable(fp) {
			return Tools{FFmpeg: ff, FFprobe: fp, From: FromConfigured}, nil
		}
		return Tools{}, &ConfiguredError{Tried: []string{ff, fp}}
	}

	executable := f.Executable
	if executable == nil {
		executable = os.Executable
	}
	if self, err := executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(self); err == nil {
			self = resolved
		}
		if t, ok := pair(filepath.Dir(self), exe, usable); ok {
			t.From = FromBundled
			return t, nil
		}
	}

	lookPath := f.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if ff, err := lookPath("ffmpeg"); err == nil {
		// Prefer the ffprobe beside it, so the two are the same version.
		if fp := filepath.Join(filepath.Dir(ff), "ffprobe"+exe); usable(fp) {
			return Tools{FFmpeg: ff, FFprobe: fp, From: FromPath}, nil
		}
		if fp, err := lookPath("ffprobe"); err == nil {
			return Tools{FFmpeg: ff, FFprobe: fp, From: FromPath}, nil
		}
	}

	extra := f.Extra
	if extra == nil && goos == "darwin" {
		extra = macFolders
	}
	for _, dir := range extra {
		if t, ok := pair(dir, exe, usable); ok {
			t.From = FromPath
			return t, nil
		}
	}
	return Tools{}, ErrNotFound
}

func pair(dir, exe string, usable func(string) bool) (Tools, bool) {
	ff := filepath.Join(dir, "ffmpeg"+exe)
	fp := filepath.Join(dir, "ffprobe"+exe)
	if usable(ff) && usable(fp) {
		return Tools{FFmpeg: ff, FFprobe: fp}, true
	}
	return Tools{}, false
}

// isProgram: a regular file, executable except on Windows. A bundled copy that
// lost its executable bit (files downloaded from CI do) is skipped, not chosen and
// then failing on every run. This goes by the system we're running on, not
// Finder.GOOS (which only names the programs): Windows has no executable bit.
func isProgram(p string) bool {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" || st.Mode()&0o111 != 0
}

// Cmd is one run of a program.
type Cmd struct {
	Name string
	Args []string
	// Stdout receives the program's standard output as it runs (for example
	// ffmpeg's -progress pipe:1). Nil discards it.
	Stdout io.Writer
}

// Runner runs programs. Exec is the real one; tests use a fake.
type Runner interface {
	Run(ctx context.Context, c Cmd) error
}

// RunError is a program that failed. Its message ends with the last lines of
// the program's standard error, which is where ffmpeg explains itself.
type RunError struct {
	Program string
	Err     error  // the exit error
	Stderr  []byte // the end of standard error (at most stderrKeep bytes)
}

// errorLines is how many lines of standard error a RunError shows: ffmpeg's last
// line is often a generic "Conversion failed!", with the cause just before it.
const errorLines = 3

func (e *RunError) Error() string {
	msg := e.Program + ": " + e.Err.Error()
	if tail := lastLines(e.Stderr, errorLines); tail != "" {
		msg += ": " + tail
	}
	return msg
}

func (e *RunError) Unwrap() error { return e.Err }

func lastLines(b []byte, n int) string {
	var keep []string
	lines := strings.Split(strings.ReplaceAll(string(b), "\r", "\n"), "\n")
	for i := len(lines) - 1; i >= 0 && len(keep) < n; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			keep = append([]string{l}, keep...)
		}
	}
	return strings.Join(keep, "; ")
}

// stderrKeep caps how much standard error is kept: ffmpeg can log a lot.
const stderrKeep = 16 << 10

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(p), nil
}

// waitDelay is how long Run waits for output after stopping a program.
const waitDelay = 2 * time.Second

// Exec is the real Runner. On Windows it hides the console window a console
// program would otherwise open when the app runs it.
type Exec struct{}

// Run runs c. When ctx ends first, the program is stopped and the error wraps
// ctx's error, so a user's Cancel can be told apart from a failure. A stopped
// ffmpeg leaves a partial output file: the caller deletes it.
func (Exec) Run(ctx context.Context, c Cmd) error {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	// After a cancel, don't wait long for output pipes a stray child process
	// might hold open.
	cmd.WaitDelay = waitDelay
	hideWindow(cmd)
	stderr := &tailBuffer{max: stderrKeep}
	cmd.Stdout = c.Stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	base := filepath.Base(c.Name)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", base, ctxErr)
	}
	return &RunError{Program: base, Err: err, Stderr: stderr.buf}
}

// Output runs a program and returns its standard output.
func Output(ctx context.Context, r Runner, name string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := r.Run(ctx, Cmd{Name: name, Args: args, Stdout: &out})
	return out.Bytes(), err
}

var versionLine = regexp.MustCompile(`^ff(?:mpeg|probe) version (\S+)`)

// Version returns the version a program reports, e.g. "9.1", or "n9.1-3-gabc"
// for a git build.
func Version(ctx context.Context, r Runner, program string) (string, error) {
	out, err := Output(ctx, r, program, "-hide_banner", "-version")
	if err != nil {
		return "", err
	}
	line, _, _ := bytes.Cut(out, []byte("\n"))
	m := versionLine.FindSubmatch(bytes.TrimSpace(line))
	if m == nil {
		return "", fmt.Errorf("%s: unrecognised version output %q", filepath.Base(program), line)
	}
	return string(m[1]), nil
}
