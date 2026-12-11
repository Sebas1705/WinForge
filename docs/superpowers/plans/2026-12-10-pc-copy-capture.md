# PC copy, delivery 1 (capture) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One button (and one CLI command) writes a zip that holds everything the design lists, and reports what it left out.

**Architecture:** The existing backup (`internal/settings`) gains extra checksummed entries. A new package `internal/pccopy` collects the inventory through injected functions and builds those entries. The Backup page and `winforge-cli backup` use it.

**Tech Stack:** Go, Wails v2, React/TypeScript, vitest.

**Spec:** `docs/superpowers/specs/2026-12-10-pc-copy-design.md`. The restore wizard is a separate, later plan.

## Global Constraints

- Public repository: no personal data or paths in code, tests or fixtures. Code and docs in English; UI strings in `en` and `es`.
- No passwords, tokens, browser profiles or SSH keys in a copy. Capturing runs no recipe code.
- A source that cannot be read is reported, never dropped in silence.
- `FormatVersion` stays 2; older WinForge must restore the settings sets of a new copy.
- Tests never read or change the real PC: commands, folders and registry are injected. No `WINFORGE_LIVE=1`.
- Before each commit: `gofmt -l .` empty, `go vet ./...`, `GOOS=linux go vet ./internal/... ./cmd/...`, `go test ./...`; frontend `NODE_OPTIONS=--no-experimental-webstorage npm test` and `npm run build`.
- Commits carry only the owner's identity, no trailers. No push without the owner asking.

## Review Focus

1. A junction inside a restore destination: nothing is written outside the root.
2. A secret in a place with an innocent name (`MY_VAR=ghp_...`, a URL with `user:password@`): value left out or warned.
3. A tool that hangs (Ollama stopped, npm on a dead network): the copy finishes and says what was not read.
4. A huge or locked chosen folder, or a full destination disk: no half-written zip is left behind.
5. Non-ASCII and spaces in paths, repository names and program names: they survive the round trip unchanged.

---

### Task 1: Restore refuses links and junctions

**Files:** Create `internal/settings/contain.go`, `contain_test.go`, `contain_windows_test.go`. Modify `internal/settings/backup.go` (`Restore`, `RestoreFolders`, `writeEntry`).

**Interfaces:** Produces `func contained(root, target string) error`: error if any existing component of `target` below `root` is a symlink or reparse point, or if `target` is not below `root`.

- [ ] Write `TestContainedRefusesALinkOnTheWay`: `root/a` linked to a folder outside; `contained(root, root/a/f)` errors; `root/b/f` with plain folders is nil. On Windows the same with a junction (`mklink /J`), and `TestRestoreDoesNotFollowAJunction`: `RestoreFolders` into a destination holding a junction writes nothing outside.
- [ ] Run `go test ./internal/settings -run "Contained|Junction"`: FAIL.
- [ ] Implement with `os.Lstat` per component (`ModeSymlink` or `ModeIrregular`); call it in `writeEntry` for the target and for its temporary and backup files. A refused entry counts as failed.
- [ ] Run again: PASS. Commit.

### Task 2: Extra entries in the archive

**Files:** Modify `internal/settings/backup.go`. Test `internal/settings/extra_test.go`.

**Interfaces:** Produces `Options.Extra map[string][]byte` (keys `inventory.json`, `recipes/<name>.yml`, `winforge/<rel>`), `Manifest.HasInventory bool`, `func Extra(ra io.ReaderAt, size int64) (map[string][]byte, error)` returning only those three kinds, checksum-verified.

- [ ] Write `TestExtraEntriesAreSummedAndReadBack`: create with the three kinds, `Verify(...).OK()`, `Extra` returns equal bytes. `TestExtraRefusesOtherNames`: `Create` errors on `../x`, `manifest.json`, `profile.json`, `vscode/x`. `TestAnExtraEntryCountsAsContent`: a copy with only `Extra` is not "nothing to back up".
- [ ] Run: FAIL. Implement in `Create` and `Extra` (limit 8 MB per entry, as `readEntry`). Run: PASS. Commit.

### Task 3: Inventory types and the secret rules

**Files:** Create `internal/pccopy/inventory.go`, `secrets.go`, `secrets_test.go`.

**Interfaces:** Produces

```go
type Package struct{ ID, Source, Version string }
type Game struct{ Store, ID, Name string }
type Variable struct{ Name, Value string; Secret bool }
type GoTool struct{ Path, Version string }
type Repo struct{ Path, Remote, Branch string; Dirty, Unpushed, Stashes int }
type Gap struct{ Source, Reason string }
type Inventory struct {
	Version int; Packages []Package; Programs []string; Games []Game; Env []Variable
	Features, Npm []string; Go []GoTool; Ollama []string; Repos []Repo; Gaps []Gap
}
func SecretLooking(name, value string) bool
func CleanRemote(url string) string
```

- [ ] Write table tests: `SecretLooking` true for `API_KEY`, `GH_TOKEN`, `DB_PASSWORD`, value `ghp_`+36 chars under `MY_VAR`, `-----BEGIN`, a URL with `user:pass@`; false for `JAVA_HOME`, `Path`. `CleanRemote("https://u:p@host/r.git") == "https://host/r.git"`; `git@host:o/r.git` unchanged.
- [ ] Run: FAIL. Implement. Run: PASS. Commit.

### Task 4: Collectors for apps, games, environment, features

**Files:** Create `internal/pccopy/collect.go`, `collect_windows.go`, `collect_other.go`, `collect_test.go`. Modify `internal/system/winget.go` (keep the source).

**Interfaces:** Consumes Task 3. Produces

```go
type Sources struct {
	Run      func(ctx context.Context, name string, args ...string) ([]byte, error)
	Env      func() (map[string]string, error)
	Programs func() ([]string, error)            // uninstall registry names
	Features func() (map[string]int, error)      // winfeatures.System.OptionalFeatures
	SteamDirs []string
	RepoRoot  string
}
func Collect(ctx context.Context, s Sources, inCatalog func(wingetID string) bool) Inventory
func system.ParseWingetPackages(b []byte) ([]system.ExportedPackage, error) // ID, Source, Version
```

- [ ] Write `TestPackagesOutsideTheCatalogKeepTheirSource` (a two-source export; catalog ids and `Microsoft.VCLibs.*`, `Microsoft.WindowsAppRuntime.*`, `Microsoft.DotNet.Native.*` are left out); `TestSteamGamesComeFromEveryLibrary` (fixture `libraryfolders.vdf` plus two `appmanifest_*.acf`); `TestSecretVariablesLoseTheirValue`; `TestEnabledFeaturesOnly` (state 1); `TestAFailingSourceBecomesAGap`.
- [ ] Run: FAIL. Implement; each command gets its own 60 s context. Run: PASS. Commit.

### Task 5: Collectors for tools and repositories

**Files:** Create `internal/pccopy/tools.go`, `repos.go` and their tests.

**Interfaces:** Fills `Npm` (`name@version`, without `npm` and `corepack`), `Go` (from `go version -m` of each `~/go/bin/*.exe`; no published version becomes a gap), `Ollama` (first column of `ollama list`), `Repos` (depth 3 under `RepoRoot`, skipping `node_modules`, `.worktrees`, `.claude`).

- [ ] Write parser tests from fixtures for the three tools; `TestRepositoriesReportWorkThatIsOnlyHere` (dirty, unpushed, stash, no remote); `TestAHangingToolEndsWithAGap`.
- [ ] Run: FAIL. Implement; Git status uses the same filter-disabling arguments as `Sources.status` in `internal/widgets/sources.go`, moved to a shared `internal/gitsafe` package. Run: PASS. Commit.

### Task 6: Profile, recipes and WinForge's own settings

**Files:** Create `internal/pccopy/winforge.go`, `winforge_test.go`.

**Interfaces:** Produces

```go
func Profile(installed map[string]string, host string, previous []catalog.Profile, cards *widgets.Config) ([]byte, error)
func OwnFiles(configDir, profilesDir string, recipes localrecipes.Sources) (map[string][]byte, []Gap, error)
```

`Profile` adds the recipe ids of `previous` (the person's PC profiles, newest first: the first that has any) and the cards.

- [ ] Write `TestProfileKeepsTheRecipesOfTheLastPCProfile`; `TestOwnFilesNeverIncludeApprovals` (`approved.json` and `*.lock` absent; `config.json`, profiles, `widgets.json`, `recipes/*.yml` present); `TestAnOversizedFileBecomesAGap`.
- [ ] Run: FAIL. Implement. Run: PASS. Commit.

### Task 7: Two more settings sets

**Files:** Modify `internal/settings/sets.go`. Test `sets_test.go`.

- [ ] Write `TestSoundSwitchAndTranslucentTBAreListed` for `soundswitch` (`RootAppData`, `SoundSwitch/SoundSwitchConfiguration.json`) and `translucenttb` (`RootLocalAppData`, `Packages/28017CharlesMilette.TranslucentTB_v826wp6bftszj/RoamingState/settings.json`).
- [ ] Check the real files of both apps for secrets by key name only; drop a set that holds one. Add names in `lib/i18n.backup.ts`. Run: PASS. Commit.

### Task 8: Warn about raw content

**Files:** Create `internal/pccopy/scan.go`, `scan_test.go`.

**Interfaces:** Produces `func Suspects(roots []string) []string`: files up to 1 MB whose text matches the value patterns of `SecretLooking`, or named `.env`, `*.pem`, `*.pfx`, `id_rsa`, `id_ed25519`.

- [ ] Write `TestSuspectsNamesTheFileNeverTheValue`. Run: FAIL. Implement. Run: PASS. Commit.

### Task 9: App binding and CLI

**Files:** Modify `backup.go`, `cmd/winforge-cli/backup.go`, `README.md`. Test `backup_test.go` in both.

**Interfaces:** `BackupRequest` gains `Full bool` and `RepoRoot string`. Produces `func (a *App) PrepareBackup(req BackupRequest) (*Coverage, error)` where `Coverage{Counts map[string]int; Gaps []pccopy.Gap; OnlyHere []pccopy.Repo; Suspects []string}`; `CreateBackup` uses the same collection. CLI: `winforge-cli backup --full [--repos <dir>] <zip>`.

- [ ] Write `TestAFullBackupHoldsProfileInventoryAndOwnFiles` (fakes), `TestAFailedCopyLeavesNoFile`, and the CLI JSON document with `gaps`.
- [ ] Run: FAIL. Implement; write to `<path>.partial` and rename after `Verify`. Run: PASS. `wails generate module`. Commit.

### Task 10: The Backup page

**Files:** Modify `frontend/src/views/Backup.tsx`, `lib/i18n.backup.ts`, `api.ts`, `test/apiMock.ts`, `test/backup.test.tsx`.

- [ ] Write tests: "Everything on this PC" is ticked by default; before saving, the page lists gaps, repositories with work only here and suspect files, and says the file is not encrypted; Spanish strings exist.
- [ ] Run: FAIL. Implement, with a button to leave a chosen folder out. Run: PASS.
- [ ] Check in the browser preview at 420 px and full width, light and dark. Commit.
