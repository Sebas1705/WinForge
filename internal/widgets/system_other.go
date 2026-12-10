//go:build !windows

package widgets

import (
	"errors"
	"os/exec"
)

func hide(*exec.Cmd) {}

func volumes() ([]Volume, error) { return nil, errors.New("drives are only read on Windows") }

func rainmeterRunning() bool { return false }
