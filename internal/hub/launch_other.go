//go:build !windows

package hub

import "errors"

func launchLocal(Item) error {
	return errors.New("app launching is only available on Windows")
}
