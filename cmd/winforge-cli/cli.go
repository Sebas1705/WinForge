package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/cliout"
	"github.com/Sebas1705/WinForge/internal/exitcode"
	"github.com/Sebas1705/WinForge/internal/install"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/planrun"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/sched"
	appsettings "github.com/Sebas1705/WinForge/internal/settings"
	"github.com/Sebas1705/WinForge/internal/system"
)

// deps is everything the commands need from the machine; tests fill it with fakes.
type deps struct {
	catalog  func() (*catalog.Catalog, error)
	snapshot func(context.Context) (system.Inventory, error)
	exec     install.Executor
	elevated func() bool
	lockPath func() (string, error)
	readFile func(string) ([]byte, error)
	health   func(ctx context.Context, withUpdates bool) (*healthOut, error)
	updates  func(args []string, o cliout.Options, out, errw io.Writer) int
	// profileStore is where the profiles made in the app are kept; recipes is where local recipes are
	// read from and where this PC's approvals are kept.
	profileStore func() (*profile.Store, error)
	recipes      func() (localrecipes.Sources, error)
	// settings reports damaged or unavailable settings of the person (see settingsProblems).
	settings func(*catalog.Catalog) []string
	// backup is where `backup` reads app settings from.
	backup func() (appsettings.Roots, appsettings.Runner)
	// full is what `backup --full` reads besides them.
	full func(repoRoot string) (pccopy.Full, error)
}

// configuredProfileStore is the profiles folder the person chose in the app (for example one inside
// Google Drive), or the default folder when they chose none or it is not available right now.
func configuredProfileStore() (*profile.Store, error) {
	if cs, err := appconfig.DefaultStore(); err == nil {
		if cfg, lerr := cs.Load(); lerr == nil && cfg.ProfilesDir != "" && filepath.IsAbs(cfg.ProfilesDir) {
			if profile.CheckDir(cfg.ProfilesDir) == nil {
				return &profile.Store{Dir: filepath.Clean(cfg.ProfilesDir)}, nil
			}
		}
	}
	return profile.DefaultStore()
}

func realDeps() deps {
	return deps{
		catalog: func() (*catalog.Catalog, error) {
			cat, err := catalog.Load(catalogdata.FS)
			if err != nil {
				return nil, err
			}
			// Local recipes join only when their exact bytes were approved (see `recipes`).
			if src, derr := localrecipes.DefaultSources(); derr == nil {
				_, _ = src.Attach(cat)
			}
			return cat, nil
		},
		profileStore: configuredProfileStore,
		recipes:      localrecipes.DefaultSources,
		settings:     realSettingsProblems,
		backup: func() (appsettings.Roots, appsettings.Runner) {
			return appsettings.DefaultRoots(), appsettings.OSRunner{}
		},
		full: func(repoRoot string) (pccopy.Full, error) {
			var profilesDir string
			store, err := configuredProfileStore()
			if err == nil {
				profilesDir = store.Dir
			}
			return pccopy.SystemFull(repoRoot, profilesDir), err
		},
		snapshot: system.Snapshot,
		exec:     install.OSExecutor{},
		elevated: system.IsElevated,
		lockPath: func() (string, error) {
			dir, err := sched.DefaultDir() // the same lock as `updates`: two winget runs must not overlap
			return filepath.Join(dir, "run.lock"), err
		},
		readFile: os.ReadFile,
		health:   collectHealth,
		updates: func(args []string, o cliout.Options, out, errw io.Writer) int {
			return sched.RunCLIWith(args, o, out, errw, sched.Deps{})
		},
	}
}

// cmdCtx is one command's view of the run: where its output goes.
type cmdCtx struct {
	ctx  context.Context
	o    cliout.Options
	out  io.Writer
	errw io.Writer
	d    deps
	cmd  string
	cat  *catalog.Catalog
	// file is the value of --file: a profile file to use instead of a profile id.
	file string
	// fullCopy and repos are backup's --full and --repos.
	fullCopy bool
	repos    string
}

// printf writes a command's result for a person. With --json the document is the result, so
// nothing is printed here.
func (c *cmdCtx) printf(format string, a ...any) {
	if !c.o.JSON {
		fmt.Fprintf(c.out, format, a...)
	}
}

// logf writes progress and other information: stdout for a person, stderr with --json (so stdout
// stays one document), nothing with --quiet.
func (c *cmdCtx) logf(format string, a ...any) {
	switch {
	case c.o.Quiet:
	case c.o.JSON:
		fmt.Fprintf(c.errw, format, a...)
	default:
		fmt.Fprintf(c.out, format, a...)
	}
}

// problemf is logf for failures: --quiet still shows them (on stderr) when no JSON document says it.
func (c *cmdCtx) problemf(format string, a ...any) {
	switch {
	case c.o.JSON && c.o.Quiet:
	case c.o.JSON || c.o.Quiet:
		fmt.Fprintf(c.errw, format, a...)
	default:
		fmt.Fprintf(c.out, format, a...)
	}
}

func (c *cmdCtx) warnf(format string, a ...any) {
	if !c.o.Quiet {
		fmt.Fprintf(c.errw, format, a...)
	}
}

// done ends a command: it fills the envelope and, with --json, writes the document. msg is the
// sentence shown on stderr (and in error.message) when the code is a failure.
func (c *cmdCtx) done(code int, detail, msg string, env *cliout.Envelope, doc any) int {
	*env = cliout.NewEnvelope(c.cmd, code, detail, msg)
	if msg != "" && !exitcode.Succeeded(code) {
		fmt.Fprintln(c.errw, msg)
	}
	if c.o.JSON {
		_ = cliout.Write(c.out, doc)
	}
	return code
}

// fail ends a command that produced nothing: the document is only the envelope.
func (c *cmdCtx) fail(code int, detail, msg string) int {
	var doc struct{ cliout.Envelope }
	return c.done(code, detail, msg, &doc.Envelope, &doc)
}

func (c *cmdCtx) usageErr(msg string) int {
	if msg != "" {
		fmt.Fprintln(c.errw, msg)
	}
	fmt.Fprintln(c.errw, usageFor(c.cmd))
	var doc struct{ cliout.Envelope }
	doc.Envelope = cliout.NewEnvelope(c.cmd, exitcode.Usage, "", strings.TrimSpace(msg+" "+usageFor(c.cmd)))
	if c.o.JSON {
		_ = cliout.Write(c.out, &doc)
	}
	return exitcode.Usage
}

func (c *cmdCtx) timedOut() bool { return errors.Is(c.ctx.Err(), context.DeadlineExceeded) }

// run is the whole program: args are what follows the program name. It returns the exit code.
func run(ctx context.Context, args []string, out, errw io.Writer, d deps) int {
	rest, o, err := cliout.Split(args)
	if err != nil {
		fmt.Fprintln(errw, err)
		fmt.Fprintln(errw, usage)
		if hasFlag(args, "--json") {
			doc := struct{ cliout.Envelope }{cliout.NewEnvelope("", exitcode.Usage, "", err.Error())}
			_ = cliout.Write(out, doc)
		}
		return exitcode.Usage
	}
	c := &cmdCtx{ctx: ctx, o: o, out: out, errw: errw, d: d}
	if len(rest) == 0 {
		fmt.Fprintln(errw, usage)
		if o.JSON {
			doc := struct{ cliout.Envelope }{cliout.NewEnvelope("", exitcode.Usage, "", "no command given")}
			_ = cliout.Write(out, doc)
		}
		return exitcode.Usage
	}
	cmd := rest[0]
	if cmd == "--help" || cmd == "-h" || cmd == "help" {
		fmt.Fprintln(out, usage)
		return exitcode.OK
	}
	if !contains(commands, cmd) {
		fmt.Fprintln(errw, "unknown command", fmt.Sprintf("%q", cmd))
		fmt.Fprintln(errw, usage)
		if o.JSON {
			doc := struct{ cliout.Envelope }{cliout.NewEnvelope("", exitcode.Usage, "", "unknown command "+cmd)}
			_ = cliout.Write(out, doc)
		}
		return exitcode.Usage
	}
	c.cmd = cmd
	if hasFlag(rest[1:], "--help") || hasFlag(rest[1:], "-h") {
		fmt.Fprint(out, helpFor(cmd))
		return exitcode.OK
	}
	if cmd == "updates" { // before the catalog loads
		return d.updates(rest[1:], o, out, errw)
	}
	if takesFile(cmd) {
		var ferr string
		rest, c.file, ferr = takeFile(rest)
		if ferr != "" {
			return c.usageErr(ferr)
		}
	}
	if cmd == "backup" {
		var msg string
		rest, c.fullCopy, c.repos, msg = takeFull(rest)
		if msg != "" {
			return c.usageErr(msg)
		}
	}
	for _, a := range rest[1:] {
		if strings.HasPrefix(a, "-") {
			return c.usageErr(fmt.Sprintf("unknown option %q", a))
		}
	}
	if o.Timeout > 0 {
		var cancel context.CancelFunc
		c.ctx, cancel = context.WithTimeout(ctx, o.Timeout)
		defer cancel()
	}
	cat, err := d.catalog()
	if err != nil {
		return c.fail(exitcode.Data, "no-catalog", "could not read the catalog: "+err.Error())
	}
	c.cat = cat
	if d.settings != nil {
		for _, p := range d.settings(cat) {
			c.warnf("warning: %s\n", p)
		}
	}
	pargs := rest[1:]
	switch cmd {
	case "profiles":
		return c.profiles(pargs)
	case "scan":
		return c.scanCmd(pargs)
	case "health":
		return c.healthCmd(pargs)
	case "script", "configure", "plan", "apply":
		return c.profileCmd(pargs)
	case "export":
		return c.exportCmd(pargs)
	case "check":
		return c.checkCmd(pargs)
	case "recipes":
		return c.recipesCmd(pargs)
	case "backup":
		return c.backupCmd(pargs)
	}
	return exitcode.Usage
}

// takesFile says whether a command accepts --file <profile.json> in place of a profile id.
func takesFile(cmd string) bool {
	switch cmd {
	case "plan", "apply", "script", "configure":
		return true
	}
	return false
}

// takeFull removes backup's --full and `--repos <dir>` from args.
func takeFull(args []string) (rest []string, full bool, repos, msg string) {
	rest = append(rest, args[0])
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--full":
			full = true
		case a == "--repos" || strings.HasPrefix(a, "--repos="):
			val, ok := strings.CutPrefix(a, "--repos=")
			if !ok {
				if i+1 >= len(args) {
					return nil, false, "", "--repos needs a folder"
				}
				i++
				val = args[i]
			}
			if val == "" || strings.HasPrefix(val, "-") || repos != "" {
				return nil, false, "", "--repos takes one folder"
			}
			repos = val
		default:
			rest = append(rest, a)
		}
	}
	if repos != "" && !full {
		return nil, false, "", "--repos needs --full"
	}
	return rest, full, repos, ""
}

// takeFile removes `--file <path>` (or `--file=<path>`) from args, wherever it stands after the
// command, and returns the path. msg is a usage mistake when the option has no value or is repeated.
func takeFile(args []string) (rest []string, file, msg string) {
	rest = append(rest, args[0])
	seen := false
	for i := 1; i < len(args); i++ {
		a := args[i]
		var val string
		switch {
		case a == "--file":
			if i+1 >= len(args) {
				return nil, "", "--file needs a path"
			}
			i++
			val = args[i]
		case strings.HasPrefix(a, "--file="):
			val = strings.TrimPrefix(a, "--file=")
		default:
			rest = append(rest, a)
			continue
		}
		if seen {
			return nil, "", "--file was given twice"
		}
		if val == "" {
			return nil, "", "--file needs a path"
		}
		seen, file = true, val
	}
	return rest, file, ""
}

func hasFlag(args []string, f string) bool { return contains(args, f) }

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// snapshot takes the inventory. problem is a ready sentence when winget (or the inventory) was
// not usable; the inventory is still as good as registry and PATH detection can make it.
func (c *cmdCtx) detect() (installed map[string]system.Installed, snapErr error) {
	inv, err := c.d.snapshot(c.ctx)
	return system.Detect(c.cat, inv), err
}

// snapCode maps an inventory error to the exit code that reports it ("" detail: no problem).
func (c *cmdCtx) snapCode(err error) (code int, detail, msg string) {
	switch {
	case err == nil:
		return exitcode.OK, "", ""
	case c.timedOut() || errors.Is(err, context.DeadlineExceeded):
		return exitcode.Timeout, "timeout", "the time limit was reached while scanning this PC"
	case errors.Is(err, system.ErrNoWinget):
		return exitcode.Prereq, "no-winget", err.Error()
	}
	return exitcode.OK, "check-failed", err.Error() // degraded, still usable: a warning
}

// ---------------------------------------------------------------------------------------------
// profiles

// profilesDoc is the --json document of `profiles`: the envelope and
//
//	profiles[]  {id, kind, name}, sorted by id
type profilesDoc struct {
	cliout.Envelope
	Profiles []profileJSON `json:"profiles"`
}

type profileJSON struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func (c *cmdCtx) profiles(args []string) int {
	if len(args) > 0 {
		return c.usageErr("profiles takes no arguments")
	}
	ids := make([]string, 0, len(c.cat.Profiles))
	for id := range c.cat.Profiles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	doc := &profilesDoc{Profiles: []profileJSON{}}
	for _, id := range ids {
		p := c.cat.Profiles[id]
		c.printf("%-16s %-5s %s\n", id, p.Kind, p.Name)
		doc.Profiles = append(doc.Profiles, profileJSON{ID: id, Kind: string(p.Kind), Name: p.Name})
	}
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}

// ---------------------------------------------------------------------------------------------
// scan

// scanDoc is the --json document of `scan`: the envelope and
//
//	installed[]       {id, name, version, sources[]} for each catalog app found on this PC, sorted by id;
//	                  sources are winget | registry | path | file
//	installedCount    how many catalog apps are installed
//	catalogCount      how many apps the catalog has
//	warnings[]        sentences about a degraded scan (for example winget could not list apps)
//
// error.detail is "no-winget" (exit 4) when winget is missing: installed[] is still filled from the
// registry and PATH, but it can be incomplete.
type scanDoc struct {
	cliout.Envelope
	Installed      []installedJSON `json:"installed"`
	InstalledCount int             `json:"installedCount"`
	CatalogCount   int             `json:"catalogCount"`
	Warnings       []string        `json:"warnings"`
}

type installedJSON struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Sources []string `json:"sources"`
}

func (c *cmdCtx) scanCmd(args []string) int {
	if len(args) > 0 {
		return c.usageErr("scan takes no arguments")
	}
	installed, serr := c.detect()
	code, detail, msg := c.snapCode(serr)
	if code == exitcode.Timeout {
		return c.fail(code, detail, msg)
	}
	doc := &scanDoc{Installed: []installedJSON{}, Warnings: []string{}, CatalogCount: len(c.cat.Apps), InstalledCount: len(installed)}
	if serr != nil && code == exitcode.OK {
		c.warnf("warning: %v\n", serr)
		doc.Warnings = append(doc.Warnings, serr.Error())
	}
	for _, id := range sortedInstalled(installed) {
		i := installed[id]
		c.printf("%-28s %-16s %v\n", id, i.Version, i.Sources)
		name := id
		if a := c.cat.Apps[id]; a != nil {
			name = a.Name
		}
		doc.Installed = append(doc.Installed, installedJSON{ID: id, Name: name, Version: i.Version, Sources: append([]string{}, i.Sources...)})
	}
	c.printf("\n%d of %d catalog apps installed\n", len(installed), len(c.cat.Apps))
	return c.done(code, detail, msg, &doc.Envelope, doc)
}

func sortedInstalled(m map[string]system.Installed) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ---------------------------------------------------------------------------------------------
// script, configure, plan, apply

// scriptDoc is the --json document of `script`: the envelope and profile (the id), script (the
// PowerShell text).
type scriptDoc struct {
	cliout.Envelope
	Profile string `json:"profile"`
	Script  string `json:"script"`
}

// configureDoc is the --json document of `configure`: the envelope and profile (the id), format
// ("winget-configure") and content (the file's text).
type configureDoc struct {
	cliout.Envelope
	Profile string `json:"profile"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

// planDoc is the --json document of `plan`: the envelope and
//
//	profile           the profile id
//	alreadyInstalled  ids of profile apps that need nothing
//	steps[]           {kind, id, name, version?, admin?} in the order they would run;
//	                  kind is app | recipe | upgrade | uninstall | rollback
//	skippedRecipes[]  recipes left out because the app they follow is neither installed nor planned
//	needsAdmin        true when some step needs administrator rights
type planDoc struct {
	cliout.Envelope
	Profile          string         `json:"profile"`
	AlreadyInstalled []string       `json:"alreadyInstalled"`
	Steps            []install.Step `json:"steps"`
	SkippedRecipes   []string       `json:"skippedRecipes"`
	NeedsAdmin       bool           `json:"needsAdmin"`
}

// applyDoc is the --json document of `apply`: the envelope and
//
//	profile           the profile id
//	alreadyInstalled  ids of profile apps that needed nothing
//	skippedRecipes[]  recipes left out (see plan)
//	needsAdmin        true when some step needs administrator rights
//	rebootRequired    true when a step finished but asks for a restart (exit code 8 when all else worked)
//	counts            {ok, failed, skipped}: how many steps ended each way
//	steps[]           one per planned step, in order:
//	                    id, kind (app | recipe | upgrade | uninstall | rollback), name,
//	                    result  ok | failed | skipped,
//	                    reason  for failed an install.Explain word (admin, busy, network, hash,
//	                            cancelled, disk, installer, ...); for skipped "dependency", "cancelled",
//	                            or what stopped the whole run (admin, prerequisite, busy); "reboot" is
//	                            not a reason here, see the reboot field,
//	                    message the installer's own error text when it failed (English, not for parsing),
//	                    from    the version installed before the step ("" when it was not installed),
//	                    to      the version installed after it ("" when removed or not installed),
//	                    reboot  true when the step finished but Windows has to restart,
//	                    admin   true when the step needs administrator rights
//
// When the run was refused before it started (exit 7, 4 or 3) every step is "skipped" with that reason.
type applyDoc struct {
	cliout.Envelope
	Profile          string         `json:"profile"`
	AlreadyInstalled []string       `json:"alreadyInstalled"`
	SkippedRecipes   []string       `json:"skippedRecipes"`
	NeedsAdmin       bool           `json:"needsAdmin"`
	RebootRequired   bool           `json:"rebootRequired"`
	Counts           map[string]int `json:"counts"`
	Steps            []stepJSON     `json:"steps"`
}

type stepJSON = planrun.Step

func (c *cmdCtx) profileCmd(args []string) int {
	id, name, res, code, ok := c.target(args)
	if !ok {
		return code
	}
	if c.cmd == "configure" {
		b, err := profile.WingetConfigure(name, res.Apps, res.Recipes, c.cat)
		if err != nil {
			return c.fail(exitcode.Failures, "", err.Error())
		}
		if !c.o.JSON {
			c.out.Write(b)
		}
		doc := &configureDoc{Profile: id, Format: "winget-configure", Content: string(b)}
		return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
	}

	installed, serr := c.detect()
	code, detail, msg := c.snapCode(serr)
	if code == exitcode.Timeout {
		return c.fail(code, detail, msg)
	}
	if serr != nil && code == exitcode.OK {
		c.warnf("warning: %v\n", serr)
	}
	plan := install.BuildPlan(c.cat, res, installed)
	switch c.cmd {
	case "script":
		s := install.Script(c.cat, plan, name)
		c.printf("%s", s)
		doc := &scriptDoc{Profile: id, Script: s}
		return c.done(code, detail, msg, &doc.Envelope, doc)
	case "plan":
		c.printf("%d already installed, %d steps\n", len(plan.AlreadyInstalled), len(plan.Steps))
		for _, s := range plan.Steps {
			c.printf("  %-7s %-28s %s\n", s.Kind, s.ID, adminMark(s.Admin))
		}
		for _, r := range plan.SkippedRecipes {
			c.printf("  skipped recipe %s (its app is not part of this plan)\n", r)
		}
		doc := &planDoc{Profile: id, AlreadyInstalled: nz(plan.AlreadyInstalled), Steps: plan.Steps, SkippedRecipes: nz(plan.SkippedRecipes), NeedsAdmin: plan.NeedsAdmin}
		if doc.Steps == nil {
			doc.Steps = []install.Step{}
		}
		return c.done(code, detail, msg, &doc.Envelope, doc)
	}
	return c.apply(id, plan, installed, serr)
}

// target works out which profile a command is about: a catalog profile id, the id of a profile made
// in the app (the profiles folder), or --file <profile.json>. ok is false when the command is over
// and code is its exit code.
func (c *cmdCtx) target(args []string) (id, name string, res *catalog.Resolved, code int, ok bool) {
	if c.file != "" {
		if len(args) != 0 {
			return "", "", nil, c.usageErr("give a profile id or --file, not both"), false
		}
		b, err := c.d.readFile(c.file)
		if err != nil {
			return "", "", nil, c.fail(exitcode.Data, "unreadable", err.Error()), false
		}
		imp, err := profile.Import(b, c.cat)
		if err != nil {
			return "", "", nil, c.fail(exitcode.Data, "invalid", err.Error()), false
		}
		return c.resolveImported(imp)
	}
	if len(args) != 1 {
		return "", "", nil, c.usageErr(""), false
	}
	id = args[0]
	if p := c.cat.Profiles[id]; p != nil {
		r, err := c.cat.Resolve(id)
		if err != nil {
			return "", "", nil, c.usageErr(err.Error()), false
		}
		return id, p.Name, r, exitcode.OK, true
	}
	if c.d.profileStore != nil {
		if s, err := c.d.profileStore(); err == nil {
			if list, err := s.List(c.cat); err == nil {
				for _, p := range list {
					if p.ID == id {
						// List dropped what this catalog does not know; Missing reads the file again to name it.
						return c.resolveImported(&profile.Imported{Profile: p, UnknownApps: s.Missing(p.ID, c.cat)})
					}
				}
			}
		}
	}
	return "", "", nil, c.usageErr(fmt.Sprintf("unknown profile %q (not a catalog profile and not in your profiles folder; use --file for a file)", id)), false
}

func (c *cmdCtx) resolveImported(imp *profile.Imported) (id, name string, res *catalog.Resolved, code int, ok bool) {
	if len(imp.UnknownApps) > 0 {
		c.warnf("warning: %d apps are not in this catalog and were left out: %s\n", len(imp.UnknownApps), strings.Join(imp.UnknownApps, ", "))
	}
	for _, r := range imp.UnknownRecipes {
		if strings.HasPrefix(r, localrecipes.Prefix) {
			c.warnf("warning: local recipe %s is not approved on this PC and will not run (see: winforge-cli recipes)\n", r)
		} else {
			c.warnf("warning: recipe %s is not in this catalog and was left out\n", r)
		}
	}
	p := imp.Profile
	r, err := c.cat.ResolveProfile(&p)
	if err != nil {
		return "", "", nil, c.fail(exitcode.Data, "invalid", err.Error()), false
	}
	return p.ID, p.Name, r, exitcode.OK, true
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func adminMark(a bool) string {
	if a {
		return "(needs admin)"
	}
	return ""
}

func (c *cmdCtx) apply(id string, plan install.Plan, installed map[string]system.Installed, serr error) int {
	doc := &applyDoc{Profile: id, AlreadyInstalled: nz(plan.AlreadyInstalled), SkippedRecipes: nz(plan.SkippedRecipes),
		NeedsAdmin: plan.NeedsAdmin, Counts: map[string]int{"ok": 0, "failed": 0, "skipped": 0}, Steps: []stepJSON{}}
	opts := planrun.Options{
		Exec:          c.d.exec,
		Elevated:      c.d.elevated,
		RequireAdmin:  c.o.NonInteractive,
		LockPath:      c.d.lockPath,
		Installed:     installed,
		WingetMissing: errors.Is(serr, system.ErrNoWinget),
		OnWarn:        func(m string) { c.warnf("warning: %s\n", m) },
		OnStart: func() {
			c.logf("%d already installed, %d steps\n", len(plan.AlreadyInstalled), len(plan.Steps))
			for _, s := range plan.Steps {
				c.logf("  %-7s %-28s %s\n", s.Kind, s.ID, adminMark(s.Admin))
			}
			for _, r := range plan.SkippedRecipes {
				c.logf("  skipped recipe %s (its app is not part of this plan)\n", r)
			}
		},
		OnEvent: func(e install.Event) {
			switch e.Status {
			case install.StatusStart:
				c.logf("-> %s %s\n", e.Step.Kind, e.Step.ID)
			case install.StatusOutput:
				c.logf("   %s\n", e.Line)
			case install.StatusFailed, install.StatusSkipped:
				c.problemf("   %s: %s\n", e.Status, e.Err)
			}
		},
	}
	if serr != nil {
		opts.WingetMessage = serr.Error()
	}
	if c.o.JSON { // the document reports the version each step ended on, which takes one rescan
		opts.Detect = c.detect
	}
	rep := planrun.Run(c.ctx, c.cat, plan, opts)
	doc.Steps, doc.Counts, doc.RebootRequired = rep.Steps, rep.Counts, rep.RebootRequired
	switch rep.Refused {
	case planrun.RefusedPrerequisite:
		return c.done(exitcode.Prereq, rep.Refused, rep.RefusedMessage, &doc.Envelope, doc)
	case planrun.RefusedAdmin:
		return c.done(exitcode.Admin, rep.Refused, rep.RefusedMessage, &doc.Envelope, doc)
	case planrun.RefusedBusy:
		return c.done(exitcode.Busy, rep.Refused, rep.RefusedMessage, &doc.Envelope, doc)
	}
	failed := rep.Failed
	if len(failed) > 0 {
		c.problemf("failed: %v\n", failed)
	}
	switch {
	case c.timedOut():
		return c.done(exitcode.Timeout, "timeout", "the time limit was reached; the remaining steps were not run", &doc.Envelope, doc)
	case c.ctx.Err() != nil:
		return c.done(exitcode.Failures, "cancelled", "the run was cancelled", &doc.Envelope, doc)
	case len(failed) > 0:
		return c.done(exitcode.Failures, "", fmt.Sprintf("%d of %d steps failed", len(failed), len(plan.Steps)), &doc.Envelope, doc)
	case doc.RebootRequired:
		return c.done(exitcode.Reboot, "", "", &doc.Envelope, doc)
	}
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}

// ---------------------------------------------------------------------------------------------
// export, check

// exportDoc is the --json document of `export`: the envelope and profile, the exported profile
// file itself (the same JSON the plain command prints: {winforge, profile}).
type exportDoc struct {
	cliout.Envelope
	Profile json.RawMessage `json:"profile"`
}

func (c *cmdCtx) exportCmd(args []string) int {
	if len(args) < 1 || len(args) > 2 || (len(args) == 2 && args[1] != "pin") {
		return c.usageErr("")
	}
	installed, serr := c.detect()
	code, detail, msg := c.snapCode(serr)
	if code == exitcode.Timeout {
		return c.fail(code, detail, msg)
	}
	if serr != nil && code == exitcode.OK {
		c.warnf("warning: %v\n", serr)
	}
	versions := map[string]string{}
	for id, i := range installed {
		versions[id] = i.Version
	}
	p := profile.FromInstalled(args[0], args[0], versions, len(args) == 2)
	b, err := profile.Export(p)
	if err != nil {
		return c.fail(exitcode.Failures, "", err.Error())
	}
	if !c.o.JSON {
		c.out.Write(b)
	}
	doc := &exportDoc{Profile: json.RawMessage(b)}
	return c.done(code, detail, msg, &doc.Envelope, doc)
}

// checkDoc is the --json document of `check`: the envelope and
//
//	file            the path that was given
//	name            the profile's name
//	apps            how many apps it lists
//	unknownApps[]   ids this catalog does not know
//	unknownRecipes[]
//
// An unreadable or invalid file is exit 5 and the document is only the envelope.
type checkDoc struct {
	cliout.Envelope
	File           string   `json:"file"`
	Name           string   `json:"name"`
	Apps           int      `json:"apps"`
	UnknownApps    []string `json:"unknownApps"`
	UnknownRecipes []string `json:"unknownRecipes"`
}

func (c *cmdCtx) checkCmd(args []string) int {
	if len(args) != 1 {
		return c.usageErr("")
	}
	b, err := c.d.readFile(args[0])
	if err != nil {
		return c.fail(exitcode.Data, "unreadable", err.Error())
	}
	imp, err := profile.Import(b, c.cat)
	if err != nil {
		return c.fail(exitcode.Data, "invalid", err.Error())
	}
	c.printf("ok: %q, %d apps, %d unknown apps, %d unknown recipes\n",
		imp.Profile.Name, len(imp.Profile.Apps), len(imp.UnknownApps), len(imp.UnknownRecipes))
	doc := &checkDoc{File: args[0], Name: imp.Profile.Name, Apps: len(imp.Profile.Apps), UnknownApps: nz(imp.UnknownApps), UnknownRecipes: nz(imp.UnknownRecipes)}
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}
