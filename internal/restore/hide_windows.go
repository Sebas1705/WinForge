//go:build windows

package restore

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps console tools from flashing a window over the app.
const createNoWindow = 0x08000000

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
