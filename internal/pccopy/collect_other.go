//go:build !windows

package pccopy

// SystemSources reads nothing outside Windows.
func SystemSources(string) Sources { return Sources{} }
