package hub

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	allowForeground    = user32.NewProc("AllowSetForegroundWindow")
	findWindow         = user32.NewProc("FindWindowW")
	getWindowProcessID = user32.NewProc("GetWindowThreadProcessId")
	getCursorPos       = user32.NewProc("GetCursorPos")
	monitorFromRect    = user32.NewProc("MonitorFromRect")
	getMonitorInfo     = user32.NewProc("GetMonitorInfoW")
	getWindowRect      = user32.NewProc("GetWindowRect")
	setWindowPos       = user32.NewProc("SetWindowPos")
)

type rect struct{ left, top, right, bottom int32 }

// AllowForeground lets a process we just contacted or started activate its window.
func AllowForeground(pid uint32) {
	allowForeground.Call(uintptr(pid))
}

// CenterWindow positions this process's window in the work area under the cursor.
func CenterWindow(title string) {
	window, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))))
	if window == 0 {
		return
	}
	var pid uint32
	getWindowProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid != uint32(os.Getpid()) {
		return
	}

	const nearestMonitor = 2
	var cursor struct{ x, y int32 }
	if ok, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 {
		return
	}
	point := rect{cursor.x, cursor.y, cursor.x + 1, cursor.y + 1}
	monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&point)), nearestMonitor)
	var info struct {
		size       uint32
		full, work rect
		flags      uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return
	}
	const noSizeZOrderOrActivate = 0x0001 | 0x0004 | 0x0010
	for range 2 {
		// Moving to another monitor can first resize the window via Wails' WM_DPICHANGED handler.
		var bounds rect
		if ok, _, _ := getWindowRect.Call(window, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
			return
		}
		x := (info.work.left + info.work.right - (bounds.right - bounds.left)) / 2
		y := (info.work.top + info.work.bottom - (bounds.bottom - bounds.top)) / 2
		setWindowPos.Call(window, 0, uintptr(x), uintptr(y), 0, 0, noSizeZOrderOrActivate)
	}
}
