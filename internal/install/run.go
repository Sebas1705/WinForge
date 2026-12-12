package install

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Sebas1705/WinForge/internal/catalog"
)

// Status is the lifecycle of a step as reported to the UI.
type Status string

const (
	StatusStart   Status = "start"
	StatusOutput  Status = "output"
	StatusOK      Status = "ok"
	StatusSkipped Status = "skipped"
	StatusFailed  Status = "failed"
)

// Event is emitted while a plan runs.
type Event struct {
	Step   Step   `json:"step"`
	Status Status `json:"status"`
	Line   string `json:"line,omitempty"`
	Err    string `json:"error,omitempty"`
	// Reason is why a step failed, or "reboot" on a step that needs a restart; see Explain.
	Reason string `json:"reason,omitempty"`
	// Percent is download progress (1-100) on output lines that carry it.
	Percent int `json:"percent,omitempty"`
}

// Executor runs a command and streams its output lines. It exists so the
// runner can be tested without touching the machine.
type Executor interface {
	Run(ctx context.Context, name string, args []string, onLine func(string)) (exitCode int, err error)
}

// winget exit codes that mean "nothing to do". They are HRESULTs: Windows
// reports them unsigned (2316632161) while an int32 view gives the negative
// form, so they are always compared through uint32(code).
const (
	wingetAlreadyInstalled uint32 = 0x8A150061
	wingetNoUpgrade        uint32 = 0x8A15002B // no newer version applies
)

// WingetArgs builds the install command line for an app.
func WingetArgs(app *catalog.App, version string) []string {
	args := []string{"install", "--id", app.Winget, "--exact", "--source", "winget",
		"--silent", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if version != "" {
		args = append(args, "--version", version)
	}
	if app.Scope != "" {
		args = append(args, "--scope", app.Scope)
	}
	if app.Override != "" {
		args = append(args, "--override", app.Override)
	}
	return args
}

// WingetPackageArgs builds the install command line for a winget package that
// the catalog does not know. The id and version must already be checked (see
// BuildPackagePlan): they are passed as arguments, never through a shell.
func WingetPackageArgs(id, version string) []string {
	args := []string{"install", "--id", id, "--exact", "--source", "winget",
		"--silent", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if version != "" {
		args = append(args, "--version", version)
	}
	return args
}

// WingetDone says whether a winget exit code means the package is there when
// the command ends: success, "already installed", "nothing to upgrade" or
// "done, restart to finish".
func WingetDone(code int) bool {
	c := uint32(code)
	return c == 0 || c == wingetAlreadyInstalled || c == wingetNoUpgrade || c == exitRebootRequired
}

// WingetUninstallArgs builds the uninstall command line for an installed app.
func WingetUninstallArgs(app *catalog.App) []string {
	return []string{"uninstall", "--id", app.Winget, "--exact", "--source", "winget",
		"--silent", "--accept-source-agreements", "--disable-interactivity"}
}

// WingetUpgradeArgs builds the upgrade command line for an installed app.
func WingetUpgradeArgs(app *catalog.App) []string {
	args := []string{"upgrade", "--id", app.Winget, "--exact", "--source", "winget",
		"--silent", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if app.Override != "" {
		args = append(args, "--override", app.Override)
	}
	return args
}

// Run executes the plan sequentially. A failed app does not stop the plan:
// independent apps still install, but steps depending on the failed app are
// skipped (dependencies and recipes `after`).
func Run(ctx context.Context, cat *catalog.Catalog, plan Plan, ex Executor, emit func(Event)) (failed []string) {
	return RunWith(ctx, cat, plan, ex, nil, emit)
}

// RunWith is Run for plans that may hold kit steps; kit answers them (see KitResolver). A nil kit
// fails every kit step, so a plan read from a file can never run a local installer by itself.
func RunWith(ctx context.Context, cat *catalog.Catalog, plan Plan, ex Executor, kit KitResolver, emit func(Event)) (failed []string) {
	broken := map[string]bool{}
	for _, s := range plan.Steps {
		if ctx.Err() != nil {
			emit(Event{Step: s, Status: StatusSkipped, Err: "cancelled"})
			continue
		}
		if dep := brokenDependency(cat, s, broken); dep != "" {
			broken[s.ID] = true
			emit(Event{Step: s, Status: StatusSkipped, Err: "depends on " + dep + ", which failed"})
			continue
		}
		emit(Event{Step: s, Status: StatusStart})
		// The last lines are kept so a failure can be explained from what the installer said.
		var tail []string
		track := func(e Event) {
			if e.Status == StatusOutput {
				if tail = append(tail, e.Line); len(tail) > 40 {
					tail = tail[1:]
				}
				e.Percent = max(ParsePercent(e.Line), 0)
			}
			emit(e)
		}
		var err error
		var code int
		switch s.Kind {
		case StepApp:
			code, err = runWinget(ctx, WingetArgs(cat.Apps[s.ID], s.Version), s, ex, track)
		case StepUpgrade:
			code, err = runWinget(ctx, WingetUpgradeArgs(cat.Apps[s.ID]), s, ex, track)
		case StepUninstall:
			code, err = runWinget(ctx, WingetUninstallArgs(cat.Apps[s.ID]), s, ex, track)
		case StepRollback:
			code, err = runRollback(ctx, cat.Apps[s.ID], s, ex, track)
		case StepPackage:
			code, err = runWinget(ctx, WingetPackageArgs(s.ID, s.Version), s, ex, track)
		case StepKit:
			code, err = runKit(ctx, kit, s, ex, track)
		case StepRecipe:
			code, err = runRecipe(ctx, cat.Recipes[s.ID], s, ex, track)
		}
		if err == nil && code == exitRebootRequired {
			emit(Event{Step: s, Status: StatusOK, Reason: ReasonReboot})
			continue
		}
		if err != nil {
			broken[s.ID] = true
			failed = append(failed, s.ID)
			reason := explainStep(s, code, tail)
			var ke *KitError
			if errors.As(err, &ke) {
				reason = ke.Reason
			}
			emit(Event{Step: s, Status: StatusFailed, Err: err.Error(), Reason: reason})
			continue
		}
		emit(Event{Step: s, Status: StatusOK})
	}
	return failed
}

func brokenDependency(cat *catalog.Catalog, s Step, broken map[string]bool) string {
	var deps []string
	switch s.Kind {
	case StepApp, StepKit:
		if app := cat.Apps[s.ID]; app != nil { // a kit step may name an id the catalog does not have; it fails in the resolver
			deps = app.Requires
		}
	case StepUpgrade:
		deps = nil
	case StepRecipe:
		deps = cat.Recipes[s.ID].After
	}
	for _, d := range deps {
		if broken[d] {
			return d
		}
	}
	return ""
}

// exitRebootRequired is the Windows Installer's "done, restart to finish".
const exitRebootRequired = 3010

func runWinget(ctx context.Context, args []string, s Step, ex Executor, emit func(Event)) (int, error) {
	onLine := func(l string) { emit(Event{Step: s, Status: StatusOutput, Line: l}) }
	code, err := ex.Run(ctx, "winget", args, onLine)
	if err != nil {
		return code, fmt.Errorf("could not run winget: %w", err)
	}
	if !WingetDone(code) {
		return code, fmt.Errorf("winget exited with code %#x", uint32(code))
	}
	return code, nil
}

func runRecipe(ctx context.Context, r *catalog.Recipe, s Step, ex Executor, emit func(Event)) (int, error) {
	onLine := func(l string) { emit(Event{Step: s, Status: StatusOutput, Line: l}) }
	if strings.TrimSpace(r.Check) != "" {
		code, err := ex.Run(ctx, "powershell", PowerShellArgs(r.Check), func(string) {})
		if err == nil && code == 0 {
			onLine("already satisfied")
			return 0, nil
		}
	}
	code, err := ex.Run(ctx, "powershell", PowerShellArgs(r.PowerShell), CleanCLIXML(onLine))
	if err != nil {
		return code, fmt.Errorf("could not run powershell: %w", err)
	}
	if code != 0 && code != exitRebootRequired {
		return code, fmt.Errorf("recipe exited with code %d", code)
	}
	return code, nil
}

// refreshPath makes tools installed earlier in this run visible: a child
// process inherits the environment WinForge started with, which predates them.
const refreshPath = `$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User'); $ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; $global:LASTEXITCODE = 0;`

// PowerShellArgs wraps a script for powershell.exe. The script is passed as
// -EncodedCommand (UTF-16LE base64), which sidesteps every quoting problem.
func PowerShellArgs(script string) []string {
	full := refreshPath + "\n& {\n" + script + "\n}\nif ($LASTEXITCODE) { exit $LASTEXITCODE }"
	u := utf16.Encode([]rune(full))
	buf := make([]byte, 0, len(u)*2)
	for _, c := range u {
		buf = append(buf, byte(c), byte(c>>8))
	}
	return []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(buf)}
}

// OSExecutor runs real processes.
type OSExecutor struct{}

// killGrace bounds how long Run waits for output after the process is gone.
// A grandchild (an installer's helper, sfc, DISM) can keep the output pipe
// open long after Cancel killed the process we started; without a bound,
// Wait would block until it exits.
const killGrace = 2 * time.Second

// Run implements Executor. winget draws progress with carriage returns, so
// output is split on both \r and \n.
//
// Output goes through cmd.Stdout (not StdoutPipe) so that cmd.Wait owns the
// copy and cmd.WaitDelay can stop waiting for it. On cancel the whole process
// tree is killed where the platform allows it (see killTree).
func (OSExecutor) Run(ctx context.Context, name string, args []string, onLine func(string)) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	hide(cmd)
	killTree(cmd)
	cmd.WaitDelay = killGrace
	lw := &lineWriter{onLine: onLine}
	cmd.Stdout = lw
	cmd.Stderr = lw // same writer: os/exec copies both through one pipe
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	err := cmd.Wait()
	lw.flush()
	if errors.Is(err, exec.ErrWaitDelay) {
		// The process itself finished; only a stray descendant held the pipe.
		return cmd.ProcessState.ExitCode(), nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

// maxLine caps a single unterminated line, as the old bufio.Scanner did.
const maxLine = 1024 * 1024

// lineWriter turns a byte stream into trimmed, non-empty lines split on \r or
// \n. os/exec calls Write from a single goroutine at a time.
type lineWriter struct {
	onLine func(string)
	buf    []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexAny(w.buf, "\r\n")
		if i < 0 {
			break
		}
		w.emit(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > maxLine {
		w.emit(w.buf)
		w.buf = nil
	}
	return len(p), nil
}

// flush emits a trailing line that had no terminator.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.emit(w.buf)
		w.buf = nil
	}
}

func (w *lineWriter) emit(b []byte) {
	if l := strings.TrimSpace(string(b)); l != "" {
		w.onLine(l)
	}
}
