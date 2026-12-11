// Package gitsafe builds git arguments for looking at a repository without
// writing to it and without running the programs its own configuration names.
package gitsafe

import "strings"

// FilterPattern matches the settings of a repository that make "git status" run
// a program over its files.
const FilterPattern = `^filter\..*\.(clean|process)$`

// Args puts args after the options of a read-only look at dir: no index
// refresh, and no repository hook through fsmonitor.
func Args(dir string, args ...string) []string {
	return append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-C", dir}, args...)
}

// DisableFilters returns the options that blank the content filters named by
// keys, the output of "git config --name-only --get-regexp FilterPattern".
func DisableFilters(keys []string) []string {
	var args []string
	for _, key := range keys {
		name, ok := strings.CutPrefix(strings.TrimSpace(key), "filter.")
		if !ok {
			continue
		}
		if end := strings.LastIndex(name, "."); end >= 0 {
			prefix := "filter." + name[:end]
			args = append(args, "-c", prefix+".clean=", "-c", prefix+".process=", "-c", prefix+".required=false")
		}
	}
	return args
}
