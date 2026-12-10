package hub

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	registerHotkey   = user32.NewProc("RegisterHotKey")
	unregisterHotkey = user32.NewProc("UnregisterHotKey")
	peekMessage      = user32.NewProc("PeekMessageW")
	waitForInput     = user32.NewProc("MsgWaitForMultipleObjects")
)

// Listen owns the thread's hotkey registration until ctx is canceled. While a game or another
// full-screen app is in front it gives the combination up, so those keys reach that app.
func Listen(ctx context.Context, mods, vk uint32, registered, pressed func()) error {
	const (
		hotkeyID    = 1
		modNoRepeat = 0x4000
		wmHotkey    = 0x0312
		qsHotkey    = 0x0080
		pmRemove    = 1
	)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	register := func() (uintptr, uintptr, error) {
		return registerHotkey.Call(0, hotkeyID, uintptr(mods|modNoRepeat), uintptr(vk))
	}
	ok, _, err := register()
	if ok == 0 {
		if errors.Is(err, windows.ERROR_HOTKEY_ALREADY_REGISTERED) {
			return ErrHotkeyTaken
		}
		return fmt.Errorf("register hotkey: %w", err)
	}
	held := true
	defer func() {
		if held {
			unregisterHotkey.Call(0, hotkeyID)
		}
	}()
	if registered != nil {
		registered()
	}

	var msg struct {
		hwnd           uintptr
		message        uint32
		wParam, lParam uintptr
		time           uint32
		x, y           int32
		private        uint32
	}
	for ctx.Err() == nil {
		switch blocked := fullscreenInFront(); {
		case blocked && held:
			unregisterHotkey.Call(0, hotkeyID)
			held = false
		case !blocked && !held:
			// Retried on the next pass if another program took it meanwhile.
			ok, _, _ := register()
			held = ok != 0
		}
		ready, _, err := waitForInput.Call(0, 0, 0, 100, qsHotkey)
		if uint32(ready) == windows.WAIT_FAILED {
			return fmt.Errorf("wait for hotkey: %w", err)
		}
		for ctx.Err() == nil {
			ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, wmHotkey, wmHotkey, pmRemove)
			if ok == 0 {
				break
			}
			if msg.wParam == hotkeyID {
				pressed()
			}
		}
	}
	return nil
}

// CheckHotkey registers and releases the shortcut without processing messages.
func CheckHotkey(mods, vk uint32) error {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return Listen(ctx, mods, vk, nil, nil)
}
