//go:build !windows

package restore

import "os/exec"

func hide(*exec.Cmd) {}
