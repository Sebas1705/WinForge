package hub

import (
	"context"
	"os"
	"time"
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
	getForegroundWin   = user32.NewProc("GetForegroundWindow")
	setForegroundWin   = user32.NewProc("SetForegroundWindow")
)

type rect struct{ left, top, right, bottom int32 }

// AllowForeground lets a process we just contacted or started activate its window.
func AllowForeground(pid uint32) {
	allowForeground.Call(uintptr(pid))
}

func ownWindow(title string) uintptr {
	window, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))))
	if window == 0 {
		return 0
	}
	var pid uint32
	getWindowProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid != uint32(os.Getpid()) {
		return 0
	}
	return window
}

// WatchFocus activates this process's window and calls lost once another window takes over.
// It blocks until then or until ctx is canceled.
func WatchFocus(ctx context.Context, title string, lost func()) {
	window := ownWindow(title)
	if window == 0 {
		return
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var watch focusWatch
	for first := true; ; first = false {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if first {
			setForegroundWin.Call(window)
		}
		foreground, _, _ := getForegroundWin.Call()
		if watch.lost(foreground, window) {
			lost()
			return
		}
	}
}

// CenterWindow positions this process's window in the work area under the cursor.
func CenterWindow(title string) {
	window := ownWindow(title)
	if window == 0 {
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
