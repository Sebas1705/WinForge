package pccopy

import (
	"net/url"
	"regexp"
	"strings"
)

// secretName matches variable names that usually hold a credential. The words
// must stand alone between separators, so MONKEY is not a KEY.
var secretName = regexp.MustCompile(`(?i)(^|[_\-.])(api_?key|access_?key|private_?key|key|token|secret|password|passwd|pwd|credentials?|auth|pat)($|[_\-.])|(?i)(apikey|token|secret|password|passwd)`)

// secretValues match credentials whatever they are called. They are also what
// the file scan looks for.
var secretValues = []*regexp.Regexp{
	regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{30,}`),
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{30,}`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{20,}`),
	regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9\-]{10,}`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}`),
	regexp.MustCompile(`-----BEGIN [A-Z ]*(PRIVATE KEY|CERTIFICATE)?-*`),
	// A URL that carries a password, or a long token as its user.
	regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.\-]*://[^/\s:@]*:[^/\s@]+@`),
	regexp.MustCompile(`https?://[^/\s:@]{12,}@`),
	regexp.MustCompile(`(?i)(password|pwd|accountkey|sharedaccesskey)[ \t]*=[ \t]*[^;\s]+`),
	// Azure SAS credentials in connection strings and URL query strings.
	regexp.MustCompile(`(?i)sharedaccesssignature=`),
	regexp.MustCompile(`(?i)\bhttps?://[^\s"'<>?#]*\?(?:[^\s"'<>#]*&)?sig=[^&;#\s"'<>]+`),
	regexp.MustCompile(`(?i)(?:^|[\s"'=])\??(?:[a-z][a-z0-9._-]*[ \t]*=[ \t]*[^;&\s"'<>]*[;&][ \t]*)*sig[ \t]*=[ \t]*[^&;#\s"'<>]+`),
}

// SecretLooking reports whether a variable looks like it holds a credential,
// by its name or by its value. A copy keeps such a name and drops the value.
func SecretLooking(name, value string) bool {
	return secretName.MatchString(name) || secretValue(value)
}

func secretValue(s string) bool {
	for _, re := range secretValues {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// CleanRemote removes the credentials a git remote URL can carry. An ssh user
// is an account name, so it stays; scp-like remotes are returned as they are.
func CleanRemote(remote string) string {
	if !strings.Contains(remote, "://") {
		return remote
	}
	u, err := url.Parse(remote)
	if err != nil {
		// Better no remote than one with a password in it.
		return ""
	}
	if u.User != nil {
		if u.Scheme == "ssh" {
			u.User = url.User(u.User.Username())
		} else {
			u.User = nil
		}
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String()
}
