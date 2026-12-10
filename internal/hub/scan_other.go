//go:build !windows

package hub

import (
	"context"
	"errors"
)

// Scan reports that the Start menu inventory is unavailable on this platform.
func Scan(context.Context) ([]Item, error) {
	return nil, errors.New("Start menu scan is only available on Windows")
}

func scanInventory() ([]Item, []Folder, error) {
	items, err := Scan(context.Background())
	return items, nil, err
}
