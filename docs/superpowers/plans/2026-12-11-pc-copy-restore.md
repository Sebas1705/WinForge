# PC copy, delivery 2 (restore wizard) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A wizard restores a PC copy one step at a time, shows before it writes, survives an interruption and lists what is left to do by hand.

**Architecture:** A new package `internal/restore` opens a copy into a private verified file, keeps per-item progress in `restore.json`, and exposes ten steps behind one interface (`Preview` reads this PC, `Apply` writes). Every command, folder and registry access is injected, so tests use fakes. `restorebind.go` exposes the steps to Wails; `frontend/src/views/Restore.tsx` replaces the "Rebuild" tab of the Backup page. Steps 1 (catalog apps) and 4 (settings sets) reuse the existing install flow and `internal/settings`.

**Tech Stack:** Go, Wails v2, React/TypeScript, vitest, `golang.org/x/sys/windows/registry`.

**Spec:** `docs/superpowers/specs/2026-12-10-pc-copy-design.md` (sections *Restoring* and *Trust*). Delivery 1 (capture) is merged: `internal/pccopy`, `settings.Extra`, `Manifest.HasInventory`.

## Global Constraints

- Public repository: no personal data or paths in code, tests or fixtures. Code and docs in English; every UI string in `en` and `es`.
- A copy may come from someone else: nothing in it runs without being shown. Ids, names, versions and URLs that reach a command are matched against a strict pattern (Task 2) and passed as arguments, never through a shell. Tools are found in their known install folders, not through `PATH`.
- Paths stay inside their roots, and a link or junction on the way is refused (`settings.contained`, extended in Task 1 to the restore package).
- Tests never read or change the real PC: no `WINFORGE_LIVE=1`, no running recipes, winget, npm or registry writes outside fakes. The sandbox trial (Task 13) is the only real run, and is the owner's.
- `FormatVersion` stays 2. A copy without `inventory.json` (made before v0.22.0) still restores apps, settings sets and folders.
- Before each commit: `gofmt -l .` empty, `go vet ./...`, `GOOS=linux go vet ./internal/... ./cmd/...`, `go test ./...`; frontend `NODE_OPTIONS=--no-experimental-webstorage npm test` and `npm run build`.
- Commits carry only the owner's identity, no trailers. No push, tag or release without the owner asking.

## Review Focus

1. Restore stopped midway (window closed, restart, power cut) and started again with the same copy: finished items are shown as done, the one in flight is checked against the PC, a script of unknown result asks before running again.
2. The zip is swapped or edited after the preview: the wizard works from its private copy, so what was previewed is what is applied; a different file gets a fresh state.
3. A hostile copy: `PATH` entry with `;` tricks, package id `--source evil`, a remote `ext::sh -c ...` or `file://`, repository path `..\..\x`, an environment variable named `a=b`, a recipe named like a catalog one. Each is refused and shown as refused.
4. This PC already has something different: an environment variable with another value, a settings file that differs, a recipe file with the same name and other content, a repository folder that exists. Nothing is overwritten unseen.
5. A tool the step needs is missing (git, npm, Go, Ollama, winget) or the PC is offline: that item says "install X first" or "no network", the others carry on.

---

### Task 1: Links and junctions in every restore write

**Files:** Modify `internal/settings/contain.go` (export `Contained`, keep a lower-case alias used by `backup.go`). Test `internal/settings/contain_test.go`.

**Interfaces:** Produces `func Contained(root, target string) error` (same behaviour as today's `contained`). Later tasks call it for every write.

- [ ] Add `TestContainedIsExported`: `settings.Contained(root, root/a/f)` is nil for plain folders and errors for `..\x` and for a link on the way (reuse the existing temp-link helper from `contain_test.go`).
- [ ] Run `go test ./internal/settings -run Contained`: FAIL (undefined).
- [ ] Rename to `Contained`, update callers in `backup.go`. Run: PASS. Commit "Export the link check for restore steps".

### Task 2: Strict patterns for everything that reaches a command

**Files:** Create `internal/restore/safe.go`, `safe_test.go`.

**Interfaces:** Produces, each returning a bool and never panicking on any input:

```go
func ValidPackageID(s string) bool          // winget id: Publisher.Name[.Sub], letters, digits, . - _ ; max 128
func ValidVersion(s string) bool            // digits, letters, . - + _ ; max 64; no leading "-"
func ValidNpmSpec(s string) bool            // name@version, scoped names allowed (@scope/name@1.2.3)
func ValidGoSpec(path, version string) bool // module path with a dot in its first element; version v1.2.3 or pseudo-version
func ValidOllamaName(s string) bool         // name[:tag], lower-case letters, digits, . - _ / :
func ValidFeatureName(s string) bool        // Windows optional feature: letters, digits, . - ; no leading "-"
func ValidEnvName(s string) bool            // no "=" , no NUL, not empty, max 255, not starting with "="
func SafeRemote(raw string) (string, bool)  // https:// or ssh:// or scp-style user@host:path; no ext::, file:, no credentials, no leading "-"
func SafeRelPath(s string) (string, bool)   // slash path, no "..", no drive, no leading slash or "-", no empty or "." segments, no reserved Windows names
```

- [ ] Write `TestValidators` as tables with the hostile inputs of Review Focus 3 plus: `--source`, `a b`, `a;b`, `a&b`, `a|b`, `$(x)`, newline, NUL, non-ASCII package name (refused), 10 000 characters, `CON`, `a/../b`, `C:/x`, `\\server\share`. Accepted: `Microsoft.VisualStudioCode`, `@scope/pkg@1.2.3`, `golang.org/x/tools/cmd/stringer` with `v0.30.0`, `llama3.1:8b`, `Microsoft-Windows-Subsystem-Linux`, `git@host.example:org/repo.git`, `https://host.example/org/repo.git`, repository path `Org/Some Repo`.
- [ ] Add `FuzzValidators` (a seed corpus is enough in CI): no function panics and every accepted string contains none of ``;&|<>`$"'\n\r\x00`` and does not start with `-`.
- [ ] Run: FAIL. Implement with anchored `regexp` patterns and `net/url` for remotes. Run: PASS. Commit.

### Task 3: Private verified copy and resumable progress

**Files:** Create `internal/restore/copy.go`, `state.go`, tests next to them. Modify `internal/settings/write.go` (export `WriteAtomic(path string, b []byte) error`: temp file next to it, `Sync`, rename).

**Interfaces:**

```go
type Copy struct {
    Path string // private file
    SHA  string // SHA-256 of the zip, hex
    Manifest *settings.Manifest
    Inventory *pccopy.Inventory // nil when the copy has none
    Extra map[string][]byte      // settings.Extra
}
func Open(src, privateDir string) (*Copy, error) // copies, then verifies the copy; error if !Integrity.OK()
func (c *Copy) Reader() (*os.File, int64, error)

type Status string // "pending" "done" "failed" "skipped" "unknown"
type Item struct{ Status Status; Detail string; At time.Time; Previous string }
type State struct{ Copy string; Items map[string]Item } // keys "<step>/<item id>"
func LoadState(path, sha string) (*State, error)       // a file naming another SHA, or damaged, gives a fresh State
func (s *State) Set(path, key string, it Item) error   // atomic through settings.WriteAtomic
```

- [ ] Write `TestOpenWorksFromAPrivateCopy`: open, then overwrite `src`; `c.Reader()` still reads the original bytes and `c.SHA` is unchanged.
- [ ] Write `TestOpenRefusesADamagedCopy` (flip a byte inside an entry; a missing sum; an entry not in `Sums`) and `TestOpenReadsACopyWithoutInventory` (older copy, `Inventory == nil`, no error).
- [ ] Write `TestStateSurvivesRestartAndIgnoresAnotherCopy`: set two items, reload with the same SHA (equal), reload with another SHA (empty); a truncated `restore.json` gives an empty state, not an error; the write leaves no `.tmp` file behind.
- [ ] Run: FAIL. Implement. `Previous` holds what a step replaced (an environment value, say) so it can be shown and undone by hand. Run: PASS. Commit.

### Task 4: The step contract, the tool locator and the wizard model

**Files:** Create `internal/restore/step.go`, `tools.go`, `wizard.go`, tests.

**Interfaces:**

```go
type Entry struct {
    ID, Title, Detail string
    Ticked   bool   // the default tick
    Done     bool   // this PC already matches
    Blocked  string // why it cannot run now ("install git first"); empty when it can
    Risk     string // "", "code" (runs or is read as code), "admin"
    Body     string // text to show before approving (a script)
}
type Outcome struct{ ID string; Status Status; Detail string }
type Step interface {
    ID() string // apps, packages, recipes, settings, winforge, env, features, tools, repos, manual
    Preview(ctx context.Context) ([]Entry, error)
    Apply(ctx context.Context, ids []string, progress func(Outcome)) error
}
type Env struct { // everything a step needs from the machine
    Run     func(ctx context.Context, exe string, args ...string) ([]byte, error)
    Find    func(tool string) (string, bool)   // tool: winget, git, node, go, ollama
    Dirs    Dirs                               // config, profiles, recipes, roots for settings
    Network func(ctx context.Context) bool
    Elevated func() bool
}
type Wizard struct{ Copy *Copy; Env Env; Steps []Step; StatePath string; State *State }
func NewWizard(c *Copy, e Env, statePath string) (*Wizard, error)
func (w *Wizard) Preview(ctx, step string) ([]Entry, error) // marks entries Done from State and from the step's own check
func (w *Wizard) Apply(ctx, step string, ids []string, progress func(Outcome)) error // records every Outcome in State before returning
```

- [ ] Write `TestFindUsesKnownFoldersNotPath`: with `PATH` pointing at a folder holding a fake `git.exe`, `Find("git")` ignores it and returns the fake `ProgramFiles` location when present; absent in both gives `false`. Known locations are a table in `tools.go` (winget in `%LOCALAPPDATA%\Microsoft\WindowsApps`, git in `%ProgramFiles%\Git\cmd`, node in `%ProgramFiles%\nodejs`, go in `%ProgramFiles%\Go\bin`, ollama in `%LOCALAPPDATA%\Programs\Ollama`), built from injected base folders.
- [ ] Write `TestApplyRecordsEachOutcomeBeforeReturning` with a fake step that fails on its second item: State holds `done` and `failed`; `Apply` of an id not offered by `Preview` is refused; a reopened Wizard shows the first as Done.
- [ ] Write `TestAnInterruptedItemIsCheckedNotTrusted`: State holds an item `pending` with `At` set (it started); the step's check says done → shown Done; check says unknown → `Blocked: "result unknown"` and unticked.
- [ ] Run: FAIL. Implement. Unknown step id errors. Run: PASS. Commit.

### Task 5: Steps 1 and 2: apps of the catalog and packages outside it

**Files:** Create `internal/restore/apps.go`, `packages.go`, tests. Modify `internal/install/plan.go` (new `StepPackage` kind) and `internal/install/run.go` (run it).

**Interfaces:** Consumes the profile of the copy (read with `settings.Profile`, then `profile.Import`) and `Copy.Inventory.Packages`. Produces `func NewAppsStep(c *Copy, cat *catalog.Catalog, installed func() map[string]string) Step` and `func NewPackagesStep(c *Copy, e Env) Step`; `install.StepPackage` with `Step.ID` = winget id, run as `WingetPackageArgs(id, version string) []string` = `install --id <id> --exact --source winget --silent --accept-package-agreements --accept-source-agreements --disable-interactivity [--version v]`.

- [ ] Write `TestAppsStepKeepsRecipesAside`: profile with apps and recipe ids (one unknown); `Preview` lists only apps, `Done` for installed ones; `Apply` returns a `catalog.Profile` through a callback with `Recipes == nil`, and the recipe ids stay readable by Task 6 (`AsideRecipes() []string`).
- [ ] Write `TestPackagesStepIsUntickedAndStrict`: every entry `Ticked == false`, title says "not checked by the catalog"; entries with an invalid id or version are listed `Blocked: "refused: invalid id"` and never reach `Run`; a package already installed (fake `winget list --id X --exact`) is `Done`; source other than `winget` is `Blocked: "source not supported"` (msstore items are listed for step 10).
- [ ] Write `TestPackageStepArgs` in `internal/install`: exact argument slice for id and for id with version; an id starting with `-` is refused by `BuildPackagePlan`.
- [ ] Run: FAIL. Implement; the apps step does not run anything itself, the frontend hands the profile to the existing install dialog (`onInstallProfile`) and reports the outcome through `RestoreRecord` (Task 11). Run: PASS. Commit.

### Task 6: Step 3: local recipes, approved on this PC

**Files:** Create `internal/restore/recipes.go`, test. Modify `internal/localrecipes/localrecipes.go` only if `Sources.Approve` cannot be called for a file written seconds ago (it should).

**Interfaces:** `func NewRecipesStep(c *Copy, e Env, src localrecipes.Sources, cat *catalog.Catalog) Step`. Entry `Body` is the whole recipe file as text, `Risk == "code"`, `ID` the recipe id; the entry carries the SHA-256 of the exact bytes in `Detail`. Apply with ids means "write the file and approve this hash"; running is the normal install plan (the frontend starts it for `AsideRecipes()` that are now approved).

- [ ] Write `TestRecipeIsShownNotWrittenUntilTicked`: `Preview` writes nothing to the recipes folder; `Apply` writes `recipes/<name>.yml` and records approval of exactly that hash (`approved.json`), nothing else.
- [ ] Write `TestARecipeWithOtherContentIsNotOverwritten`: same file name, different bytes on this PC: entry `Blocked: "a different file with this name exists"`, `Previous` holds its hash; nothing written.
- [ ] Write `TestRecipeRefusals`: file name with a separator or not ending `.yml`; id without the `local-` prefix; file over 256 KB; two files with one id; `approved.json` inside the copy is never read (it is not an allowed entry name, `settings.Extra` already drops it).
- [ ] Write `TestUnknownRecipeIdsInTheProfileAreReported`: ids named by the profile but with no file in the copy are listed `Blocked: "the copy has no file for this recipe"` and go to step 10.
- [ ] Run: FAIL. Implement using `localrecipes.Scan` on a temporary folder first to validate the files with the same rules as ADR 0001, then `settings.WriteAtomic` into the recipes folder and `Sources.Approve`. Run: PASS. Commit.

### Task 7: Step 4: settings sets and folders with the code-running files apart

**Files:** Modify `internal/settings/backup.go` (new `RestoreSelected`, `Change.Code`), `sets.go` (`RunsCode(set, rel string) bool`). Create `internal/restore/settings.go`, tests.

**Interfaces:**

```go
type Selection struct{ Files map[string]bool; Extensions map[string]bool } // keys: entry names "<set>/<root>/<rel>", "<set>/extensions.json"
func RestoreSelected(ra io.ReaderAt, size int64, sel Selection, r Roots, run Runner) (*Result, error)
// Restore(ra, size, ids, r, run) becomes a wrapper that selects every non-code file of the sets and no extension.
func RunsCode(set, rel string) bool // PowerShell and shell profiles, .ahk, .gitconfig, .ssh/config, wezterm.lua, Rainmeter.ini
func NewSettingsStep(c *Copy, e Env) Step
```

- [ ] Write `TestRunsCodeTable`: `powershell` profile `.ps1`, `.bashrc`-style shell files, any `.ahk`, git config, `ssh` config, `wezterm.lua` are code; `settings.json` of VS Code, `Everything.ini` are not.
- [ ] Write `TestRestoreSelectedWritesOnlyWhatWasPicked`: three files in a set, two picked; the third is untouched; a picked file whose checksum does not match is skipped and counted; a file replaced keeps its `.winforge-bak`; a junction on the way writes nothing outside (reuse the Windows-only junction test pattern).
- [ ] Write `TestCodeFilesAndExtensionsAreUntickedAndMarked`: entries with `Risk == "code"` have `Ticked == false`; extension lists are separate entries listing the extension ids and `Blocked` when the editor's executable is not found.
- [ ] Write `TestOlderRestoreStillWorks`: `settings.Restore` on the existing fixtures gives the same `Result` as before except code files, which now need a selection (document the behaviour change in the test name `TestRestoreSkipsCodeFilesUnlessSelected`) and the Backup page's old Rebuild flow is removed in Task 12, so no caller relies on it.
- [ ] Run: FAIL. Implement. Folder entries use `settings.RestoreFolders` with the destination chosen in the wizard; nothing that exists is overwritten. Run: PASS. Commit.

### Task 8: Step 5: WinForge's own settings, profiles and widgets

**Files:** Create `internal/restore/winforge.go`, test.

**Interfaces:** `func NewWinforgeStep(c *Copy, e Env) Step`. Maps `winforge/config.json` → config folder, `winforge/profiles/<name>.json` and `winforge/widgets.json`, `winforge/hub/apps.json` → profiles folder, exactly the names `pccopy.OwnFiles` writes.

- [ ] Write `TestWinforgeFilesGoToTheirFolders` with fake `Dirs`: each entry lands in the right folder, state `new`, `changed` or `same` shown in `Detail`; a changed file keeps the old one as `.winforge-bak`; `Done` when identical.
- [ ] Write `TestWinforgeRefusals`: entry `winforge/../x`, `winforge/profiles/..\x.json`, a profile name with a separator, a symlinked profiles folder child (`Contained`), an entry not in the known list: refused and listed as refused. JSON that does not parse is `Blocked: "not valid JSON"` (parse with the existing `profile.Import` for profiles and `json.Valid` for the rest).
- [ ] Run: FAIL. Implement. Run: PASS. Commit.

### Task 9: Step 6: environment variables and PATH

**Files:** Modify `internal/pccopy/inventory.go` (`Variable.Expand bool`), `collect.go`, `collect_windows.go` (read the registry type: `REG_EXPAND_SZ` sets `Expand`; `Sources.Env` returns `map[string]EnvValue{Value string; Expand bool}`), and the capture tests. Create `internal/restore/env.go`, `env_windows.go`, `env_other.go`, tests.

**Interfaces:** `type Registry interface { Get(name string) (value string, expand, ok bool, err error); Set(name, value string, expand bool) error }`; `func NewEnvStep(c *Copy, e Env, reg Registry) Step`. A copy without `Expand` is read as `expand = strings.Contains(value, "%")`.

- [ ] Write `TestCaptureKeepsTheRegistryType` in `internal/pccopy`: a fake `Env` with one expandable value gives `Expand: true` in the inventory; the secret rule still blanks the value.
- [ ] Write `TestEnvStepNeverOverwritesUnseen`: new name → ticked; same value → `Done`; other value → unticked, `Detail` shows both, `Apply` stores the old value in `Item.Previous` before writing; `Secret` variables are listed `Blocked: "value not in the copy: set it by hand"` and go to step 10.
- [ ] Write `TestPathEntriesAreApprovedOneByOne`: `Path` is split on `;`; entries already present (case-insensitive, trailing slash ignored) are `Done`; missing ones are separate entries, all unticked, each shown with whether the folder exists; applying two of three appends only those two to the current value and keeps the registry type of the existing `Path`; an entry containing a quote, a newline or a NUL is refused.
- [ ] Write `TestEnvNamesAreValidated`: `a=b`, empty, `=x`, over-long names are refused.
- [ ] Run: FAIL. Implement; the Windows registry implementation writes `HKCU\Environment` and broadcasts `WM_SETTINGCHANGE` (no test; covered by the sandbox trial). Run: PASS. Commit.

### Task 10: Steps 7 to 9: Windows features, tools, repositories

**Files:** Create `internal/restore/features.go`, `tools.go` (step), `repos.go`, tests.

**Interfaces:** `NewFeaturesStep(c, e, state func() (map[string]int, error)) Step`, `NewToolsStep(c, e) Step`, `NewReposStep(c, e, dest func() string) Step`.

- [ ] Features. Write `TestFeaturesStep`: a name that is disabled on this PC is an entry (`Risk: "admin"`, ticked); already enabled → `Done`; absent on this edition → `Blocked: "not available on this Windows"`; invalid name → refused. `Apply` without elevation returns `ErrNeedsAdmin` and runs nothing; with it, one `dism` call `/online /enable-feature /featurename:<a> /featurename:<b> /norestart` through `Env.Run` (assert the exact args), and the result says a restart may be needed. The frontend offers "Restart as administrator" (`App.RestartAsAdmin`); the saved progress makes the wizard continue where it was.
- [ ] Tools. Write `TestToolsStep`: npm items run `node.exe <npm-cli.js> install -g name@version` (found through `Find`, never `npm.cmd`, so no shell is involved), Go items `go install path@version`, Ollama items `ollama pull name`; each is `Blocked: "install <tool> first"` when `Find` fails, and `Blocked: "no network"` when `Network` is false; an item already present in the fake `ls` output is `Done`; a failing command gives `failed` with its first error line and the next item still runs. Ollama pulls are unticked (large downloads) with the note.
- [ ] Repos. Write `TestReposStep`: for `Path: "Org/Name"` and `Remote: "https://host.example/Org/Name.git"` the command is `git clone -- <remote> <dest>/Org/Name` (assert args; `gitsafe`-style config overrides `-c core.hooksPath=NUL -c protocol.ext.allow=never -c protocol.file.allow=never`); an existing folder → `Done` if it is a repository with that remote, otherwise `Blocked: "a folder with this name exists"`, never touched; `ext::`, `file://`, credentials in the URL and `..` paths are refused; repositories with no remote are `Blocked: "no remote: its work only existed on the old PC"`; entries with `Dirty`, `Unpushed` or `Stashes` carry a note that that work is not in the clone; an unset destination blocks everything with "choose a folder".
- [ ] Run each file's tests: FAIL; implement; PASS. Commit per file.

### Task 11: Step 10 and the Wails bindings

**Files:** Create `internal/restore/manual.go`, test; `restorebind.go`, `restorebind_test.go`. Modify `app.go` only to hold the active wizard.

**Interfaces (Wails):**

```go
func (a *App) RestoreOpen(path string) (*RestoreSummary, error)           // dialog-picked path; builds the Wizard
func (a *App) RestorePreview(step string) ([]restore.Entry, error)
func (a *App) RestoreApply(step string, ids []string) ([]restore.Outcome, error) // emits runtime event "restore:outcome" per item
func (a *App) RestoreRecord(step, id string, status string, detail string) error // for steps run by the install dialog
func (a *App) RestoreSetDest(kind, dir string) error                              // "repos" and "folders" destinations
```

`NewManualStep(w *Wizard) Step` builds the last list from: Secret variables, `Inventory.Programs` not matched by any installed winget package or app (names only), `Games` per store, msstore packages, repositories without remote, every item in State that is `failed`, `unknown` or `Blocked`, and the fixed sign-in guidance (browsers, SSH keys, Git credentials, cloud CLIs, Steam and store clients).

- [ ] Write `TestManualListCollectsEverythingLeftOut`: with a fake wizard holding one failed item, one secret variable, two games, one program and one repo without remote, `Preview` lists each once, none is `Ticked`, and nothing runs (`Apply` returns nil).
- [ ] Write `TestBindingsRefuseBeforeOpen` (every call but `RestoreOpen` returns an error "choose a copy first"), `TestRestoreOpenVerifiesTheCopy` (a damaged zip fails with the integrity problems listed) and `TestSecondOpenReplacesTheFirst`.
- [ ] Run: FAIL. Implement; the Wails JS bindings are generated, so run the project's binding generation step used by existing `*bind.go` tests (see `binding_test.go`) and commit the generated `frontend/wailsjs` changes. Run: PASS. Commit.

### Task 12: The wizard screen

**Files:** Create `frontend/src/views/Restore.tsx`, `frontend/src/views/restore/` (one small component per step kind: `EntryList`, `RecipeReview`, `PathList`, `DestPicker`, `ManualList`), `frontend/src/lib/i18n.restore.ts`, `frontend/src/views/Restore.test.tsx`. Modify `frontend/src/views/Backup.tsx` (the "Rebuild" tab renders `Restore`; the old `Rebuild` component and its i18n keys are deleted), `frontend/src/api.ts` and its mock.

**Interfaces:** Consumes the five bindings of Task 11 and `onInstallProfile`. State in `usePageState("restore:*")` so leaving the page keeps it; progress itself lives in `restore.json`, so closing the app keeps it too.

- [ ] Write the tests with the mocked API: (1) choosing a copy shows the verified badge, host and date, and the ten steps in order with their counts; (2) a step shows entries with ticks, `Done` entries are checked and disabled, `Blocked` ones show their reason and cannot be ticked, `Risk: "code"` entries show a "runs code" badge and start unticked; (3) the recipe review shows the whole script as text (a script containing `<img onerror>` renders as text, not markup) and only "Approve and add" with the hash writes; (4) "Skip" moves on without calling `RestoreApply`; (5) reopening the same copy shows finished steps as done and continues at the first unfinished one; (6) a failed item shows its message and a Retry that applies only that item; (7) the features step without administrator rights shows "Restart as administrator"; (8) every string exists in `es` and `en` (reuse the project's i18n parity test); (9) the page works at 360 px wide and in dark mode (class checks like the existing Backup tests).
- [ ] Run `NODE_OPTIONS=--no-experimental-webstorage npm test -- Restore`: FAIL. Implement the layout inside the current style (`pagehead`, `setlist`, `Row`, `stagebadge`): a left rail of the ten steps with their state, the step panel on the right, a footer with "Skip", "Apply ticked" and "Next". Step 1 calls `onInstallProfile` with the profile minus recipes, then `RestoreRecord`. Step 3 after approval calls `onInstallProfile` with a profile holding only the approved recipe ids.
- [ ] Run tests and `npm run build`: PASS. Commit.

### Task 13: Round trip, hostile copies, documentation

**Files:** Create `internal/restore/roundtrip_test.go`, `hostile_test.go`; `docs/adr/0002-restore-wizard-and-recipe-approval.md`; update `README.md`, `docs/` pages that mention backups, `AGENTS.md` only if layout lines change, memory note outside the repo.

- [ ] `TestRoundTripFakePC`: capture a fake PC with `pccopy.Gather` and `settings.Create` (apps, a recipe, a settings set, a folder, env with a `Path`, features, an npm, Go and Ollama item, two repos), restore into an empty fake PC through every step with all non-risky entries ticked, then compare: files byte-equal, registry fake equal except the entries left unticked, commands issued equal the expected list, step 10 lists exactly the secret variable, the games and the repository without remote.
- [ ] `TestHostileCopiesAreRefusedWholeOrByItem`: a zip with `../` entry names, a Windows drive name, a duplicate entry name, a symlink entry, an entry larger than the limit, an inventory with every hostile value of Review Focus 3, and `profile.json` naming `local-` recipes without files. The wizard opens or refuses cleanly, never writes outside the fake roots and never reaches `Run` with a refused value (the fake `Run` fails the test if called with them). Add `FuzzOpen` over the zip bytes (seed corpus in CI).
- [ ] `TestInterruptionAtEveryStep`: for each step, stop after the first item (cancel the context), reopen, and check the final state equals an uninterrupted run and no item ran twice (count calls in the fake `Run`).
- [ ] ADR 0002 supersedes the "approval screen missing" consequence of ADR 0001: the app approves a recipe by the hash of the exact file it displayed; approvals still never travel with a copy. Add a README section "Restore a copy of this PC" (what the ten steps do, what is never copied, how to resume).
- [ ] Write `docs/restore-trial.md` for the owner: a Windows Sandbox configuration that maps the zip read-only and the installer folder, the steps to follow, and the list "cannot be tried in the sandbox" (drivers, features needing a restart, store apps, sign-ins), to be reported as untried. This is the only real-PC-like run; it is not automated and not run by the agent.
- [ ] Run the full check list from Global Constraints. Commit.

---

## Self-review

- **Spec coverage:** steps 1 to 10 are Tasks 5 to 11; private verified copy and `restore.json` by SHA, Task 3; interruption rules, Task 4 and Task 13; tools located not through `PATH`, Task 4; strict patterns and remotes, Task 2; links and junctions, Tasks 1, 7, 8; recipes approved by hash with a screen, Task 6 and 12; `PATH` one by one with registry type, Task 9 (the capture change it needs is included, since the copy did not store the type); sandbox trial, Task 13. Not covered on purpose: the scheduled copy (delivery 3), a CLI restore (the spec asks only for a wizard), git bundles for repositories without a remote (never captured, so listed in step 10).
- **Gap found while planning:** capture stores no registry type for variables; Task 9 adds it, and older copies fall back to "expandable when it contains `%`".
- **Behaviour change to flag:** `settings.Restore` stops writing code-running files unless selected (Task 7); the only caller is the old Rebuild flow, removed in Task 12.
- **Size:** 13 tasks; Tasks 2 to 4 are the foundation and can ship without a screen, but nothing is useful to the owner until Task 12. Suggested pull requests: A = Tasks 1 to 4, B = 5 to 8, C = 9 to 11, D = 12 to 13.
