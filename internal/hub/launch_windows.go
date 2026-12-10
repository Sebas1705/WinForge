package hub

import (
	"errors"
	"runtime"

	"golang.org/x/sys/windows"
)

func launchLocal(item Item) error {
	target := launchPath(item)
	if target == "" {
		return errors.New("app has no launch action")
	}
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	done, err := initShell()
	if err != nil {
		return err
	}
	defer done()
	open, _ := windows.UTF16PtrFromString("open")
	return windows.ShellExecute(0, open, file, nil, nil, windows.SW_NORMAL)
}

func initShell() (func(), error) {
	runtime.LockOSThread()
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if err != nil && err != windows.Errno(1) { // S_FALSE also requires CoUninitialize.
		runtime.UnlockOSThread()
		return nil, err
	}
	return func() {
		windows.CoUninitialize()
		runtime.UnlockOSThread()
	}, nil
}
