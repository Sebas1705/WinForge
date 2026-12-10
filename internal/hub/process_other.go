//go:build !windows

package hub

import (
	"context"
	"net"
)

func Listen(context.Context, uint32, uint32, func()) error { return ErrPipeUnavailable }
func LockResident() (func(), error)                        { return nil, ErrPipeUnavailable }
func ListenPipe(string) (net.Listener, error)              { return nil, ErrPipeUnavailable }
func SendPipe(string, string) error                        { return ErrPipeUnavailable }
func StopResident() error                                  { return ErrPipeUnavailable }
func CenterWindow(string)                                  {}
func AllowForeground(uint32)                               {}
