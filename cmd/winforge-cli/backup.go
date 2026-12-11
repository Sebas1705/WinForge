package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Sebas1705/WinForge/internal/cliout"
	"github.com/Sebas1705/WinForge/internal/exitcode"
	"github.com/Sebas1705/WinForge/internal/pccopy"
	appsettings "github.com/Sebas1705/WinForge/internal/settings"
)

// backupDoc is the --json document of `backup`: the envelope and
//
//	path      the archive that was written
//	sets[]    each settings set inside it (id, files, bytes)
//	files     how many settings files that is in total
//	unread[]  settings files that exist and could not be read
//
// and, with --full,
//
//	gaps[]      what could not be read (source, reason)
//	onlyHere[]  repositories with work that exists only on this PC
//	suspects[]  files copied as they are that look like they hold a secret
//
// The archive is read back before the command succeeds. When it fails there is no archive and the
// document is only the envelope.
type backupDoc struct {
	cliout.Envelope
	Path     string              `json:"path"`
	Sets     []appsettings.Found `json:"sets"`
	Files    int                 `json:"files"`
	Unread   []string            `json:"unread,omitempty"`
	Gaps     []pccopy.Gap        `json:"gaps,omitempty"`
	OnlyHere []pccopy.Repo       `json:"onlyHere,omitempty"`
	Suspects []string            `json:"suspects,omitempty"`
}

// backupCmd writes the settings of the apps on the app's own list (see internal/settings) into one
// zip, the same archive the Backup page makes and restores.
func (c *cmdCtx) backupCmd(args []string) int {
	if len(args) != 1 {
		return c.usageErr("")
	}
	path := args[0]
	// A file that is already there is never replaced.
	if _, err := os.Lstat(path); err == nil {
		return c.usageErr(path + " already exists: choose another name")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return c.fail(exitcode.Failures, "", "could not create the backup: "+err.Error())
	}
	roots, runner := c.d.backup()
	var ids []string
	for _, s := range appsettings.Detect(roots, runner) {
		ids = append(ids, s.ID)
	}
	host, _ := os.Hostname()
	o := appsettings.Options{IDs: ids, Roots: roots, Run: runner, Host: host, App: "winforge-cli"}
	doc := &backupDoc{Path: path}
	if c.fullCopy {
		b, err := c.gather(roots, ids, host)
		if err != nil {
			return c.fail(exitcode.Failures, "", "no backup was written: "+err.Error())
		}
		o.Profile, o.Apps, o.Extra = b.Profile, b.Apps, b.Extra
		doc.Gaps, doc.OnlyHere, doc.Suspects = b.Inventory.Gaps, pccopy.OnlyHere(b.Inventory.Repos), b.Suspects
	}
	m, err := appsettings.Write(path, o)
	if err != nil {
		return c.fail(exitcode.Failures, "", "no backup was written: "+err.Error())
	}
	doc.Sets, doc.Unread = append([]appsettings.Found{}, m.Sets...), m.Unread
	for _, s := range m.Sets {
		doc.Files += s.Files
		c.logf("  %-16s %d file(s)\n", s.ID, s.Files)
	}
	for _, name := range doc.Unread {
		c.warnf("not copied, it could not be read: %s\n", name)
	}
	for _, g := range doc.Gaps {
		c.warnf("not read: %s: %s\n", g.Source, g.Reason)
	}
	for _, r := range doc.OnlyHere {
		c.warnf("work that exists only on this PC: %s\n", r.Path)
	}
	for _, s := range doc.Suspects {
		c.warnf("may hold a secret: %s\n", s)
	}
	if c.fullCopy {
		c.warnf("the zip is not encrypted: keep it where only you can read it\n")
	}
	c.printf("%d file(s) of %d app(s) saved to %s\n", doc.Files, len(m.Sets), path)
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}

// gather collects what `--full` adds to the settings.
func (c *cmdCtx) gather(roots appsettings.Roots, ids []string, host string) (*pccopy.Bundle, error) {
	repos := c.repos
	if repos != "" {
		abs, err := filepath.Abs(repos)
		if err != nil {
			return nil, err
		}
		repos = abs
	}
	full, err := c.d.full(repos)
	if err != nil {
		c.warnf("warning: %v\n", err)
	}
	installed, serr := c.detect()
	if serr != nil {
		c.warnf("warning: %v\n", serr)
	}
	full.Installed = map[string]string{}
	for id, i := range installed {
		full.Installed[id] = i.Version
	}
	full.Catalog, full.Host = c.cat, host
	full.Raw = appsettings.Files(ids, roots)
	return pccopy.Gather(c.ctx, full)
}
