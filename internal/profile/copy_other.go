//go:build !windows

package profile

import "os"

func publishNewFile(src, dst string) error {
	if err := os.Link(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}
