//go:build !windows

package restore

import "errors"

type noRegistry struct{}

func (noRegistry) Get(string) (string, bool, bool, error) {
	return "", false, false, errors.New("the user environment is only on Windows")
}
func (noRegistry) Set(string, string, bool) error {
	return errors.New("the user environment is only on Windows")
}

// UserRegistry is the user's environment; off Windows it refuses everything.
func UserRegistry() Registry { return noRegistry{} }
