package hub

import (
	"errors"
	"fmt"
	"net"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func currentUserSID() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

func userACL(sid string) string { return "D:P(A;;GA;;;" + sid + ")" }

func residentMutexName(sid string) *uint16 {
	return windows.StringToUTF16Ptr(`Local\WinForge-hub-` + sid)
}

// LockResident keeps the per-session launcher mutex alive until the returned function is called.
// A nil function means another launcher owns the mutex.
func LockResident() (func(), error) {
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString(userACL(sid))
	if err != nil {
		return nil, err
	}
	attributes := windows.SecurityAttributes{SecurityDescriptor: sd}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	handle, err := windows.CreateMutex(&attributes, false, residentMutexName(sid))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(handle)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return func() { _ = windows.CloseHandle(handle) }, nil
}

func pipeName(role, sid string) string { return `\\.\pipe\WinForge-` + role + "-" + sid }

func ListenPipe(role string) (net.Listener, error) {
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(pipeName(role, sid), &winio.PipeConfig{SecurityDescriptor: userACL(sid)})
}

func dialPipe(role, sid string) (net.Conn, error) {
	timeout := 75 * time.Millisecond
	return winio.DialPipe(pipeName(role, sid), &timeout)
}

func pipeServerPID(conn net.Conn) (uint32, error) {
	// go-winio embeds its file, which exposes the Windows pipe handle.
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return 0, errors.New("WinForge pipe handle is unavailable")
	}
	var pid uint32
	err := windows.GetNamedPipeServerProcessId(windows.Handle(pipe.Fd()), &pid)
	return pid, err
}

func SendPipe(role, cmd string) error {
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	return Send(func() (net.Conn, error) {
		conn, err := dialPipe(role, sid)
		if err == nil && cmd == "show" {
			if pid, err := pipeServerPID(conn); err == nil {
				AllowForeground(pid)
			}
		}
		return conn, err
	}, cmd)
}

func ResidentRunning() (bool, error) {
	sid, err := currentUserSID()
	if err != nil {
		return false, err
	}
	mutex, err := windows.OpenMutex(windows.SYNCHRONIZE, false, residentMutexName(sid))
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_ = windows.CloseHandle(mutex)
	return true, nil
}

// StopResident asks the launcher to quit and waits for the process to release its files.
func StopResident() error {
	running, err := ResidentRunning()
	if err != nil || !running {
		return err
	}
	sid, err := currentUserSID()
	if err != nil {
		return err
	}

	var process windows.Handle
	err = Send(func() (net.Conn, error) {
		conn, err := dialPipe("hub", sid)
		if err != nil {
			return nil, err
		}
		pid, err := pipeServerPID(conn)
		if err == nil {
			process, err = windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
		}
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		return conn, nil
	}, "quit")
	if process != 0 {
		defer windows.CloseHandle(process)
	}
	if err != nil {
		return err
	}
	result, err := windows.WaitForSingleObject(process, 5000)
	if err != nil {
		return err
	}
	if result != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("waiting for WinForge Hub to exit: wait result %#x", result)
	}
	return nil
}
