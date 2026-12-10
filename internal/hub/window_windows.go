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
	getDpiForMonitor   = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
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

// PlaceWindow gives this process's window its configured size and centres it in the work area
// under the cursor.
func PlaceWindow(title, size string) {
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
	// The size setting is in logical pixels: scale it for the monitor the window goes to.
	const effectiveDPI, standardDPI = 0, 96
	var dpiX, dpiY uint32
	if hr, _, _ := getDpiForMonitor.Call(monitor, effectiveDPI, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); hr != 0 || dpiX == 0 {
		dpiX = standardDPI
	}
	width, height := WindowSize(size)
	width, height = FitSize(width*int(dpiX)/standardDPI, height*int(dpiX)/standardDPI,
		int(info.work.right-info.work.left), int(info.work.bottom-info.work.top))

	const noZOrderOrActivate = 0x0004 | 0x0010
	for range 2 {
		// Moving to another monitor can first resize the window via Wails' WM_DPICHANGED handler.
		x := int(info.work.left) + (int(info.work.right-info.work.left)-width)/2
		y := int(info.work.top) + (int(info.work.bottom-info.work.top)-height)/2
		setWindowPos.Call(window, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), noZOrderOrActivate)
	}
}
