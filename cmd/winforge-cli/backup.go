package main

import (
	"errors"
	"io/fs"
	"os"

	"github.com/Sebas1705/WinForge/internal/cliout"
	"github.com/Sebas1705/WinForge/internal/exitcode"
	appsettings "github.com/Sebas1705/WinForge/internal/settings"
)

// backupDoc is the --json document of `backup`: the envelope and
//
//	path      the archive that was written
//	sets[]    each settings set inside it (id, files, bytes)
//	files     how many files that is in total
//
// The archive is read back before the command succeeds. When it fails there is no archive and the
// document is only the envelope.
type backupDoc struct {
	cliout.Envelope
	Path  string              `json:"path"`
	Sets  []appsettings.Found `json:"sets"`
	Files int                 `json:"files"`
}

// backupCmd writes the settings of the apps on the app's own list (see internal/settings) into one
// zip, the same archive the Backup page makes and restores.
func (c *cmdCtx) backupCmd(args []string) int {
	if len(args) != 1 {
		return c.usageErr("")
	}
	path := args[0]
	roots, runner := c.d.backup()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return c.usageErr(path + " already exists: choose another name")
	}
	if err != nil {
		return c.fail(exitcode.Failures, "", "could not create the backup: "+err.Error())
	}
	var ids []string
	for _, s := range appsettings.Detect(roots, runner) {
		ids = append(ids, s.ID)
	}
	host, _ := os.Hostname()
	m, err := appsettings.Create(f, appsettings.Options{IDs: ids, Roots: roots, Run: runner, Host: host, App: "winforge-cli"})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = verifyArchive(path)
	}
	if err != nil {
		_ = os.Remove(path) // never leave a half-written backup that looks real
		return c.fail(exitcode.Failures, "", "no backup was written: "+err.Error())
	}
	doc := &backupDoc{Path: path, Sets: m.Sets}
	for _, s := range m.Sets {
		doc.Files += s.Files
		c.logf("  %-16s %d file(s)\n", s.ID, s.Files)
	}
	c.printf("%d file(s) of %d app(s) saved to %s\n", doc.Files, len(m.Sets), path)
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}

func verifyArchive(path string) error {
	r, err := os.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	st, err := r.Stat()
	if err != nil {
		return err
	}
	in, err := appsettings.Verify(r, st.Size())
	if err != nil {
		return err
	}
	if !in.OK() {
		return errors.New("the archive does not read back intact")
	}
	return nil
}
