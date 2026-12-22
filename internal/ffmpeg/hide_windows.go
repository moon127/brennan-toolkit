//go:build windows

package ffmpeg

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW: run a console program without a console.
const createNoWindow = 0x08000000

// hideWindow stops ffmpeg flashing a console window when the app (a GUI program,
// D20) runs it. Not measured by the coverage gate (D7); TestExecRuns runs it on
// the Windows CI job.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
