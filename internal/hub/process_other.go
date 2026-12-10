//go:build !windows

package hub

import (
	"context"
	"net"
)

type LoginAutostart struct{}

func (LoginAutostart) Set(string) error { return ErrPipeUnavailable }
func (LoginAutostart) Remove() error    { return ErrPipeUnavailable }

func Listen(context.Context, uint32, uint32, func(), func()) error { return ErrPipeUnavailable }
func CheckHotkey(uint32, uint32) error                             { return ErrPipeUnavailable }
func ResidentRunning() (bool, error)                               { return false, ErrPipeUnavailable }
func LockResident() (func(), error)                                { return nil, ErrPipeUnavailable }
func ListenPipe(string) (net.Listener, error)                      { return nil, ErrPipeUnavailable }
func SendPipe(string, string) error                                { return ErrPipeUnavailable }
func StopResident() error                                          { return ErrPipeUnavailable }
func PlaceWindow(string, string)                                   {}
func AllowForeground(uint32)                                       {}

func WatchFocus(context.Context, string, func()) {}
