package hub

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	queryNotificationState = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
	getWindowLong          = user32.NewProc("GetWindowLongW")
	monitorFromWindow      = user32.NewProc("MonitorFromWindow")
)

// fullscreenInFront reports whether a game or another full-screen app has the screen.
func fullscreenInFront() bool {
	const runningD3DFullScreen, presentationMode = 3, 4
	var state int32
	if hr, _, _ := queryNotificationState.Call(uintptr(unsafe.Pointer(&state))); hr == 0 &&
		(state == runningD3DFullScreen || state == presentationMode) {
		return true
	}

	window, _, _ := getForegroundWin.Call()
	if window == 0 {
		return false
	}
	var class [64]uint16
	if n, err := windows.GetClassName(windows.HWND(window), &class[0], int32(len(class))); err == nil {
		// The desktop itself spans the whole screen.
		if name := windows.UTF16ToString(class[:n]); name == "Progman" || name == "WorkerW" {
			return false
		}
	}
	var bounds rect
	if ok, _, _ := getWindowRect.Call(window, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return false
	}
	const nearestMonitor = 2
	monitor, _, _ := monitorFromWindow.Call(window, nearestMonitor)
	var info struct {
		size       uint32
		full, work rect
		flags      uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return false
	}
	const styleIndex = -16
	style, _, _ := getWindowLong.Call(window, uintptr(styleIndex&0xFFFFFFFF))
	return coversScreen(bounds, info.full, uint32(style))
}
