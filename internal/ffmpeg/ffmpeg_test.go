package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func touch(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func noPath(string) (string, error) { return "", exec.ErrNotFound }
func noSelf() (string, error)       { return "", errors.New("no") }

func TestFindConfiguredFolder(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe"))
	got, err := Finder{Configured: dir, GOOS: "linux", LookPath: noPath}.Find()
	if err != nil || got.From != FromConfigured || got.FFprobe != filepath.Join(dir, "ffprobe") {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

func TestFindConfiguredProgram(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "ffmpeg.exe"), filepath.Join(dir, "ffprobe.exe"))
	got, err := Finder{Configured: filepath.Join(dir, "ffmpeg.exe"), GOOS: "windows"}.Find()
	if err != nil || got.FFmpeg != filepath.Join(dir, "ffmpeg.exe") || got.FFprobe != filepath.Join(dir, "ffprobe.exe") {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

// A configured program is used as it is, with its matching ffprobe.
func TestFindConfiguredVersionedProgram(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "ffmpeg-7"), filepath.Join(dir, "ffprobe-7"), filepath.Join(dir, "ffmpeg"))
	got, err := Finder{Configured: filepath.Join(dir, "ffmpeg-7"), GOOS: "linux"}.Find()
	if err != nil || got.FFmpeg != filepath.Join(dir, "ffmpeg-7") || got.FFprobe != filepath.Join(dir, "ffprobe-7") {
		t.Fatalf("Find = %+v, %v", got, err)
	}
	touch(t, filepath.Join(dir, "myff"), filepath.Join(dir, "ffprobe"))
	got, err = Finder{Configured: filepath.Join(dir, "myff"), GOOS: "linux"}.Find()
	if err != nil || got.FFmpeg != filepath.Join(dir, "myff") || got.FFprobe != filepath.Join(dir, "ffprobe") {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

// A configured folder that doesn't hold both is an error naming what was
// tried, not a quiet fallback.
func TestFindConfiguredMissing(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "ffmpeg"))
	_, err := Finder{Configured: dir, GOOS: "linux",
		LookPath: func(n string) (string, error) { return "/usr/bin/" + n, nil }}.Find()
	var ce *ConfiguredError
	if !errors.As(err, &ce) || !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), filepath.Join(dir, "ffprobe")) {
		t.Fatalf("err = %v, want a ConfiguredError naming %s", err, filepath.Join(dir, "ffprobe"))
	}
}

func TestFindBundled(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "brennan")
	touch(t, self, filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe"))
	got, err := Finder{GOOS: "linux", Executable: func() (string, error) { return self, nil },
		LookPath: func(n string) (string, error) { return "/usr/bin/" + n, nil }}.Find()
	if err != nil || got.From != FromBundled {
		t.Fatalf("Find = %+v, %v; want the bundled pair, ahead of PATH", got, err)
	}
}

// A bundled copy that lost its executable bit is skipped, not chosen.
func TestFindBundledNotExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no executable bit on Windows")
	}
	dir := t.TempDir()
	self := filepath.Join(dir, "brennan")
	touch(t, self, filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe"))
	if err := os.Chmod(filepath.Join(dir, "ffmpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Finder{GOOS: "linux", Executable: func() (string, error) { return self, nil },
		LookPath: func(n string) (string, error) { return "/opt/x/" + n, nil }}.Find()
	if err != nil || got.From != FromPath {
		t.Fatalf("Find = %+v, %v; want PATH, past the broken bundled copy", got, err)
	}
	// On Windows there's no executable bit to check.
	if !isProgram(filepath.Join(dir, "ffmpeg"), "windows") {
		t.Error("windows: a regular file should count")
	}
}

// A symlink to brennan (e.g. in /usr/local/bin) still finds the bundled copy.
func TestFindBundledThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, links := t.TempDir(), t.TempDir()
	self := filepath.Join(dir, "brennan")
	touch(t, self, filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe"))
	link := filepath.Join(links, "brennan")
	if err := os.Symlink(self, link); err != nil {
		t.Fatal(err)
	}
	got, err := Finder{GOOS: "linux", Executable: func() (string, error) { return link, nil }, LookPath: noPath}.Find()
	if err != nil || got.From != FromBundled {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

// On PATH, the ffprobe beside ffmpeg wins, so the versions match.
func TestFindPathPrefersSibling(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe"))
	got, err := Finder{GOOS: "linux", Executable: noSelf, Extra: []string{},
		LookPath: func(n string) (string, error) {
			if n == "ffmpeg" {
				return filepath.Join(dir, "ffmpeg"), nil
			}
			return "/elsewhere/ffprobe", nil
		}}.Find()
	if err != nil || got.FFprobe != filepath.Join(dir, "ffprobe") || got.From != FromPath {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

func TestFindPath(t *testing.T) {
	got, err := Finder{GOOS: "linux", Executable: noSelf,
		LookPath: func(n string) (string, error) { return "/opt/bin/" + n, nil }}.Find()
	if err != nil || got.From != FromPath || got.FFmpeg != "/opt/bin/ffmpeg" || got.FFprobe != "/opt/bin/ffprobe" {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

// After PATH, extra folders (Homebrew's on macOS, where Finder's PATH lacks them).
func TestFindExtraFolders(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe"))
	got, err := Finder{GOOS: "darwin", Executable: noSelf, LookPath: noPath,
		Extra: []string{t.TempDir(), dir}}.Find()
	if err != nil || got.FFmpeg != filepath.Join(dir, "ffmpeg") || got.From != FromPath {
		t.Fatalf("Find = %+v, %v", got, err)
	}
}

func TestFindNothing(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "brennan")
	touch(t, self, filepath.Join(dir, "ffmpeg")) // ffprobe missing: not a pair
	_, err := Finder{GOOS: "linux", Executable: func() (string, error) { return self, nil },
		LookPath: func(n string) (string, error) {
			if n == "ffmpeg" {
				return "/usr/bin/ffmpeg", nil
			}
			return "", exec.ErrNotFound
		}}.Find()
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	var ce *ConfiguredError
	if errors.As(err, &ce) {
		t.Error("not configured, so not a ConfiguredError")
	}
}

// The zero Finder uses the real system: it must not panic, whatever is installed,
// and anything it finds must be a complete pair.
func TestFindDefaults(t *testing.T) {
	got, err := Finder{}.Find()
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if err == nil && (got.FFmpeg == "" || got.FFprobe == "") {
		t.Fatalf("incomplete pair %+v", got)
	}
	// The macOS defaults apply only to macOS.
	if _, err := (Finder{GOOS: "darwin", Executable: noSelf, LookPath: noPath}).Find(); err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatalf("darwin defaults: %v", err)
	}
}

type fakeRunner struct {
	out []byte
	err error
}

func (f fakeRunner) Run(_ context.Context, c Cmd) error {
	if c.Stdout != nil {
		_, _ = c.Stdout.Write(f.out)
	}
	return f.err
}

func TestVersion(t *testing.T) {
	tests := []struct {
		out, want string
		ok        bool
	}{
		{"ffmpeg version 9.1 Copyright (c) 2000-2026 the FFmpeg developers\nbuilt with clang", "9.1", true},
		{"ffprobe version n9.1-3-gabc123 Copyright", "n9.1-3-gabc123", true},
		{"\r\nffmpeg version 9.1\r\n", "", false},
		{"ffmpeg version 9.1\r\nconfiguration: x", "9.1", true},
		{"something else", "", false},
	}
	for _, tt := range tests {
		got, err := Version(context.Background(), fakeRunner{out: []byte(tt.out)}, "/bin/ffmpeg")
		if got != tt.want || (err == nil) != tt.ok {
			t.Errorf("Version(%q) = %q, %v; want %q, ok=%v", tt.out, got, err, tt.want, tt.ok)
		}
	}
	if _, err := Version(context.Background(), fakeRunner{err: errors.New("boom")}, "ffmpeg"); err == nil {
		t.Error("a failed run should be an error")
	}
}

func helper(mode string) Cmd {
	return Cmd{Name: os.Args[0], Args: []string{"-test.run=TestHelperProcess", "--", mode}}
}

// Exec runs real programs: the test binary itself, re-run as a helper.
func TestExecRuns(t *testing.T) {
	ctx := context.Background()
	out, err := Output(ctx, Exec{}, os.Args[0], "-test.run=TestHelperProcess", "--", "ok")
	if err != nil || !strings.Contains(string(out), "helper says ok") {
		t.Fatalf("out=%q err=%v", out, err)
	}

	err = Exec{}.Run(ctx, helper("fail"))
	var re *RunError
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a RunError", err)
	}
	// The cause before the generic last line is kept, and older lines aren't.
	msg := err.Error()
	if !strings.Contains(msg, "the real cause") || !strings.Contains(msg, "Conversion failed!") || strings.Contains(msg, "old noise") {
		t.Fatalf("message %q", msg)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("exit error not unwrapped: %v", err)
	}

	err = Exec{}.Run(ctx, helper("quietfail"))
	if !errors.As(err, &re) || strings.HasSuffix(err.Error(), ": ") {
		t.Fatalf("err = %v, want a plain failure", err)
	}

	if err := (Exec{}).Run(ctx, Cmd{Name: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("running a missing program should fail")
	}
}

// A cancelled run says it was cancelled, not that the program failed.
func TestExecCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	start := time.Now()
	err := Exec{}.Run(ctx, helper("sleep"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("the program wasn't stopped")
	}
	if waitDelay <= 0 {
		t.Error("no WaitDelay: a child holding the pipes could block Run after a cancel")
	}
}

func TestTailBuffer(t *testing.T) {
	tb := &tailBuffer{max: 5}
	_, _ = tb.Write([]byte("abc"))
	_, _ = tb.Write([]byte("defg"))
	if string(tb.buf) != "cdefg" {
		t.Errorf("kept %q", tb.buf)
	}
	if got := lastLines([]byte("a\r\nb\n\n c \n"), 2); got != "b; c" {
		t.Errorf("lastLines = %q", got)
	}
}

func TestHelperProcess(t *testing.T) {
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) < 2 {
		return // a normal test run: nothing to do
	}
	var b bytes.Buffer
	switch args[1] {
	case "ok":
		_, _ = os.Stdout.WriteString("helper says ok\n")
		os.Exit(0)
	case "fail":
		b.WriteString("old noise\nmore noise\n")
		b.WriteString("[out#0] the real cause\nError while filtering\n\nConversion failed!\n")
		_, _ = os.Stderr.Write(b.Bytes())
		os.Exit(3)
	case "quietfail":
		os.Exit(4)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
}
