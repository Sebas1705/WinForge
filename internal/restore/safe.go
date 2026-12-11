// Package restore puts a copy of a PC back, one step at a time.
//
// A copy may come from somebody else, so nothing in it reaches a command
// unless it matches one of the strict patterns of this file, and then only as
// an argument, never through a shell.
package restore

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var (
	packageSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_+-]*$`)
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,63}$`)
	npmPattern     = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*@[0-9][A-Za-z0-9.+_-]*$`)
	goHost         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*(\.[A-Za-z0-9-]+)+$`)
	goElement      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]*$`)
	goVersion      = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+([-+][A-Za-z0-9.+-]+)?$`)
	ollamaPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)*(:[A-Za-z0-9][A-Za-z0-9._-]*)?$`)
	featurePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	hostPattern    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	userPattern    = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	scpPattern     = regexp.MustCompile(`^([A-Za-z0-9._-]+)@([A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?):([A-Za-z0-9._~/-]+)$`)
)

// ValidPackageID reports whether s is a winget package id such as Publisher.Name.
func ValidPackageID(s string) bool {
	if len(s) > 128 {
		return false
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if !packageSegment.MatchString(p) {
			return false
		}
	}
	return true
}

// ValidVersion reports whether s can be passed as a version.
func ValidVersion(s string) bool { return versionPattern.MatchString(s) }

// ValidNpmSpec reports whether s is name@version, with an optional scope.
func ValidNpmSpec(s string) bool { return len(s) <= 214 && npmPattern.MatchString(s) }

// ValidGoSpec reports whether path and version name a module that go install can fetch.
func ValidGoSpec(path, version string) bool {
	if len(path) > 256 || !goVersion.MatchString(version) {
		return false
	}
	elems := strings.Split(path, "/")
	if !goHost.MatchString(elems[0]) {
		return false
	}
	for _, e := range elems[1:] {
		if !goElement.MatchString(e) {
			return false
		}
	}
	return true
}

// ValidOllamaName reports whether s is a model name with an optional tag.
func ValidOllamaName(s string) bool { return len(s) <= 128 && ollamaPattern.MatchString(s) }

// ValidFeatureName reports whether s is a Windows optional feature name.
func ValidFeatureName(s string) bool { return featurePattern.MatchString(s) }

// ValidEnvName reports whether s can be the name of an environment variable.
func ValidEnvName(s string) bool {
	if s == "" || len(s) > 255 || strings.ContainsAny(s, "=\x00") {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// SafeRemote returns raw when it is an https or ssh address of a repository
// without credentials. Anything git treats as a program or a local path
// (ext::, file:, a leading dash) is refused.
func SafeRemote(raw string) (string, bool) {
	if raw == "" || len(raw) > 512 || strings.HasPrefix(raw, "-") || strings.ContainsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("\\\"'`$;&|<>^%", r)
	}) {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		m := scpPattern.FindStringSubmatch(raw)
		if m == nil || !cleanSlashPath(m[4]) {
			return "", false
		}
		return raw, true
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "ssh") {
		return "", false
	}
	if u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || !hostPattern.MatchString(u.Hostname()) {
		return "", false
	}
	if u.Scheme == "https" && u.User != nil {
		return "", false
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword || !userPattern.MatchString(u.User.Username()) {
			return "", false
		}
	}
	if !cleanSlashPath(strings.TrimPrefix(u.Path, "/")) {
		return "", false
	}
	return raw, true
}

// cleanSlashPath is true for a non-empty slash path whose segments are not
// empty, "." or "..".
func cleanSlashPath(p string) bool {
	if p == "" {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

var reserved = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}

func reservedName(seg string) bool {
	base := strings.ToUpper(seg)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.TrimRight(base, " ")
	if reserved[base] {
		return true
	}
	return len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9'
}

// SafeRelPath returns s when it is a relative slash path that stays below
// whatever folder it is joined to on Windows: no "..", no drive, no reserved
// device name, no characters Windows forbids.
func SafeRelPath(s string) (string, bool) {
	if s == "" || len(s) > 240 || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") {
		return "", false
	}
	if strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || strings.ContainsRune("\\:*?\"<>|;&`$'", r)
	}) {
		return "", false
	}
	if !cleanSlashPath(s) {
		return "", false
	}
	for _, seg := range strings.Split(s, "/") {
		if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") || reservedName(seg) {
			return "", false
		}
	}
	return s, true
}
