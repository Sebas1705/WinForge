package widgets

import (
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func volumes() ([]Volume, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var out []Volume
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		name := string(rune('A'+i)) + ":"
		root, err := windows.UTF16PtrFromString(name + `\`)
		if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
			continue
		}
		v := Volume{Name: name}
		if windows.GetDiskFreeSpaceEx(root, nil, &v.Total, &v.Free) != nil {
			continue
		}
		label := make([]uint16, windows.MAX_PATH+1)
		if windows.GetVolumeInformation(root, &label[0], uint32(len(label)), nil, nil, nil, nil, 0) == nil {
			v.Label = strings.TrimSpace(windows.UTF16ToString(label))
		}
		out = append(out, v)
	}
	return out, nil
}

// rainmeterRunning looks for Rainmeter's control window.
func rainmeterRunning() bool {
	class, err := windows.UTF16PtrFromString("DummyRainWClass")
	if err != nil {
		return false
	}
	find := windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowW")
	window, _, _ := find.Call(uintptr(unsafe.Pointer(class)), 0)
	return window != 0
}
