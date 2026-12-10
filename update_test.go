package main

import (
	"errors"
	"testing"
)

func TestStartUpdateInstaller(t *testing.T) {
	t.Run("waits for the hub before launching", func(t *testing.T) {
		stopped := false
		launchErr := errors.New("installer launch failed")
		err := startUpdateInstaller(func() error {
			stopped = true
			return nil
		}, func() error {
			if !stopped {
				t.Fatal("installer launched before the hub stopped")
			}
			return launchErr
		})
		if !errors.Is(err, launchErr) {
			t.Fatalf("got %v, want %v", err, launchErr)
		}
	})

	t.Run("blocks the installer if the hub cannot stop", func(t *testing.T) {
		stopErr := errors.New("hub did not quit")
		err := startUpdateInstaller(func() error {
			return stopErr
		}, func() error {
			t.Fatal("installer launched after a hub shutdown failure")
			return nil
		})
		if !errors.Is(err, stopErr) {
			t.Fatalf("got %v, want %v", err, stopErr)
		}
	})
}
