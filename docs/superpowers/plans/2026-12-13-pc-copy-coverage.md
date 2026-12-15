# Copy of this PC: preferences, startup, Android and scheduled tasks. Implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The copy also carries four things a reinstall loses today, and the restore wizard puts them back item by item.

**Architecture:** `internal/pccopy` collects three new inventory lists and the task XML files; `internal/restore` gets
one step per part, each a `Step` registered in `restorebind.go`. Existing packages are reused: `privacy.System` for the
registry, `startup.Manager` for startup entries, `tasks.System` and `tasks.ParseXML` for tasks.

**Tech Stack:** Go (Wails v2), React and TypeScript with vitest.

**Spec:** [2026-12-13-pc-copy-coverage-design.md](../specs/2026-12-13-pc-copy-coverage-design.md)

## Global Constraints

- Preview before any write; every outcome is reported through `progress` before the next item starts.
- Tools are found in known install folders, never through `PATH`, and never run through `cmd.exe`.
- A source that cannot be read becomes a `pccopy.Gap`, never a silent absence.
- No test writes the real registry, task scheduler or SDK. No `WINFORGE_LIVE=1`.
- Every UI text exists in English and Spanish (`frontend/src/lib/i18n.restore.ts`: `restore.step.<id>` and `.hint`).
- Public repository: no real names, paths, task names or emulator names in code or fixtures.
- LF line endings. `GOOS=linux go vet ./internal/...` stays clean: Windows calls go in `_windows.go` files.
- Wizard order: `apps, packages, recipes, settings, winforge, env, features, preferences, tools, android, repos, tasks, startup, manual`.

## Review Focus

- A copy made by an older WinForge (none of the new lists): the new steps show nothing and do not fail.
- A preference Windows refuses to write (`TaskbarDa`): that entry fails with the reason and the others still apply.
- A startup entry whose program is not installed yet, or whose name changed: listed as blocked, never created.
- No Android SDK, no Java or no accepted licence on either end: a gap at capture, blocked entries at restore.
- A task XML that names another account in an unexpected place, or runs a path that does not exist: blocked, not registered.

## Every task ends with

`gofmt -l internal` (prints nothing), `go vet ./...`, `go test ./...`, `GOOS=linux go vet ./internal/...`; when the
frontend changed, `npx tsc --noEmit`, `npm test` and `npm run build` in `frontend`. Then one commit with the message the
task gives. Each PR below is opened only when the owner asks.

---

## PR A: preferences

### Task 1: The list and its capture

**Files:**
- Create: `internal/pccopy/preferences.go`, `internal/pccopy/preferences_test.go`
- Modify: `internal/pccopy/inventory.go`, `internal/pccopy/collect.go`, `internal/pccopy/collect_windows.go`

**Interfaces (produces):**
```go
type Preference struct {
	ID    string `json:"id"`    // for example "file-extensions"
	Value string `json:"value"` // decimal or digit string
}
type PrefDef struct {
	ID, Path, Name string
	Type           uint32 // privacy.TypeDWord or privacy.TypeString
	Min, Max       int
}
func Preferences() []PrefDef
func (d PrefDef) Parse(v privacy.Value) (string, bool) // false: absent, wrong type or out of range
func (d PrefDef) Encode(s string) (typ uint32, data []byte, ok bool)
// Inventory.Preferences []Preference `json:"preferences,omitempty"`
// Sources.Registry func(path, name string) (privacy.Value, error)
```

- [ ] **Step 1:** Write `TestPreferenceRoundTripAndRange`: for each `Preferences()` entry, `Encode(min)` then `Parse`
  returns `min`; `Encode(max+1)` and `Encode("x")` are not ok; a `Value` of the other type does not parse. The list holds
  exactly the values of the spec's table, one `PrefDef` per value name, ids unique.
- [ ] **Step 2:** Write `TestCollectPreferences` with a map-backed `Registry`: present values are listed, absent ones
  are not, and a read error adds a gap with source `preferences`.
- [ ] **Step 3:** Run `go test ./internal/pccopy -run Preference` and see it fail to build.
- [ ] **Step 4:** Implement. DWORD data is 4 bytes little endian; strings are UTF-16LE with a final NUL.
- [ ] **Step 5:** Run the checks. Commit `feat: copy a fixed list of Windows preferences`.

### Task 2: The restore step

**Files:**
- Create: `internal/restore/preferences.go`, `internal/restore/preferences_test.go`
- Modify: `restorebind.go` (register after `features`; `restoreSystem.prefs privacy.System`)

**Interfaces (consumes):** Task 1. **Produces:** `func NewPreferencesStep(c *Copy, e Env, sys privacy.System) *PreferencesStep`
with `ID() == "preferences"`; entry ids are preference ids.

- [ ] **Step 1:** Write `TestPreferencesPreviewAndApply` over a fake `privacy.System`: an equal value is `Done` and
  unticked; a different one is ticked with `Previous` holding the old value; an unknown id or an out of range value in the
  copy is not offered; `Apply` writes the exact type and bytes, and a `Set` error on one id yields `Failed` for it and
  `Done` for the next; a copy without `preferences` gives no entries.
- [ ] **Step 2:** Run it and see it fail.
- [ ] **Step 3:** Implement. Never call delete. `Outcome.Detail` of a done entry is `sign out to see it`.
- [ ] **Step 4:** Run the checks. Commit `feat: restore Windows preferences`.

### Task 3: Texts and review counts

**Files:** Modify `frontend/src/lib/i18n.restore.ts`, `frontend/src/lib/i18n.backup.ts` (`backup.review.holds`),
`internal/pccopy/gather.go` (`Counts["preferences"]`), `README.md`; test `frontend/src/test/restore.test.tsx`.

- [ ] **Step 1:** Add a test that the step renders its title and hint in both languages and that an entry title comes
  from `restore.pref.<id>` (the backend title is the id).
- [ ] **Step 2:** Add the step texts, one `restore.pref.<id>` per definition in both languages, and the count.
- [ ] **Step 3:** Run the checks. Commit `feat: name the preferences in the copy review and the wizard`.

---

## PR B: startup

### Task 4: Capture and restore

**Files:**
- Create: `internal/pccopy/startup.go`, `internal/restore/startup.go` and their tests
- Modify: `internal/pccopy/inventory.go`, `collect.go`, `collect_windows.go`, `restorebind.go` (register after `repos`)

**Interfaces:**
```go
type StartupEntry struct {
	ID      string `json:"id"` // startup.MakeID(origin, name)
	Enabled bool   `json:"enabled"`
}
// Inventory.Startup []StartupEntry `json:"startup,omitempty"`
// Sources.Startup func() ([]startup.Item, error)
func NewStartupStep(c *Copy, e Env, m *startup.Manager) *StartupStep // ID() == "startup"
```

- [ ] **Step 1:** Write `TestCollectStartupKeepsNoCommands`: the marshalled inventory holds ids and states and none of
  the fake items' commands or targets.
- [ ] **Step 2:** Write `TestStartupStepNeverCreates` over a fake `startup.System`: a missing entry is `Blocked` with
  `waiting for its program`; a machine entry without elevation is `Blocked` with `needs administrator` and `Risk "admin"`;
  an equal state is `Done`; `Apply` calls only `SetApproved`.
- [ ] **Step 3:** Run both and see them fail.
- [ ] **Step 4:** Implement with `Manager.List` and `Manager.Toggle`. Entries are ticked unless done or blocked.
- [ ] **Step 5:** Run the checks. Commit `feat: copy which programs start with Windows`.

### Task 5: Texts and counts

Same files and steps as Task 3, for `startup` (`Counts["startup"]`). Commit `feat: show startup entries in the wizard`.

---

## PR C: Android

### Task 6: Capture

**Files:**
- Create: `internal/pccopy/android.go`, `internal/pccopy/android_test.go`
- Modify: `internal/pccopy/inventory.go`, `collect.go`, `collect_windows.go`

**Interfaces:**
```go
type Android struct {
	Packages []string   `json:"packages,omitempty"` // "platforms;android-36"
	Avds     []Avd      `json:"avds,omitempty"`
}
type Avd struct {
	Name   string            `json:"name"`
	Image  string            `json:"image"` // "system-images;android-36;google_apis;x86_64"
	Device string            `json:"device"`
	Config map[string]string `json:"config,omitempty"`
}
// Inventory.Android *Android `json:"android,omitempty"`
// Sources.AndroidSDK, Sources.AndroidAvdHome string
var sdkPackage = regexp.MustCompile(`^[a-z][a-z0-9-]*(;[A-Za-z0-9][A-Za-z0-9._-]*){0,3}$`)
var avdName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var AvdKeys    = []string{"hw.ramSize", "hw.lcd.density", "hw.lcd.width", "hw.lcd.height", "disk.dataPartition.size"}
```

Package ids come from folders: `platform-tools`, `emulator`, `cmdline-tools;<v>`, `platforms;<v>`, `build-tools;<v>`,
`sources;<v>`, `ndk;<v>`, `cmake;<v>`, `system-images;<api>;<tag>;<abi>`. From each `<name>.avd/config.ini`: `Image` is
`image.sysdir.1` with `\` turned into `;` and the trailing one removed, `Device` is `hw.device.name`.

- [ ] **Step 1:** Write `TestCollectAndroid` over a temp SDK and AVD home: the ids above are listed sorted; folders
  such as `.temp` and `licenses` are not; the AVD has `Image` `system-images;android-36;google_apis;x86_64` for a
  `config.ini` with `image.sysdir.1=system-images\android-36\google_apis\x86_64\`; only `AvdKeys` are in `Config`; a bad
  name is skipped and adds a gap with source `android`; no SDK folder gives `Android == nil` and no gap.
- [ ] **Step 2:** Run it and see it fail.
- [ ] **Step 3:** Implement. The SDK is `%ANDROID_HOME%`, else `%LOCALAPPDATA%\Android\Sdk`; AVDs are in `~/.android/avd`.
- [ ] **Step 4:** Run the checks. Commit `feat: copy the Android SDK packages and emulator definitions`.

### Task 7: Restore

**Files:**
- Create: `internal/restore/android.go`, `internal/restore/android_test.go`
- Modify: `internal/restore/step.go` (`Dirs.AndroidSDK`, `Dirs.AvdHome`), `internal/restore/system.go`, `restorebind.go`
  (register after `tools`)

**Interfaces:** `func NewAndroidStep(c *Copy, e Env) *AndroidStep`; ids `pkg/<package>` and `avd/<name>`.

The SDK managers are Java programs. Run them as their `.bat` files do, never the `.bat` itself:
`java -Dcom.android.sdklib.toolsdir=<tools> -classpath <tools>\lib\sdkmanager-classpath.jar com.android.sdklib.tool.sdkmanager.SdkManagerCli --sdk_root=<sdk> <ids>`
and
`java -Dcom.android.sdkmanager.toolsdir=<tools> -classpath <tools>\lib\avdmanager-classpath.jar com.android.sdklib.tool.AvdManagerCli create avd -n <name> -k <image> -d <device>`,
where `<tools>` is `<sdk>\cmdline-tools\latest`. `avdmanager` asks about a custom hardware profile: give it `no` on
standard input, which needs an `Env.RunInput(ctx, exe, stdin string, args ...string)`.

- [ ] **Step 1:** Write `TestAndroidStepBlocksAndRuns` with a fake machine: without the jar every entry is `Blocked`
  `install the SDK command-line tools first`; without `java` `install a JDK first`; without
  `<sdk>/licenses/android-sdk-license` packages are `Blocked` `accept the Android licences first`; an installed package
  folder is `Done`; an existing `<name>.avd` is `Done`; an AVD whose image is not installed is `Blocked`.
- [ ] **Step 2:** Write `TestAndroidStepArguments`: `Apply` runs `java` with exactly the argument lists above; ids that
  do not match `sdkPackage` or `avdName` are not offered; after creating an AVD, the `AvdKeys` of the copy whose values
  match `^[0-9]+[KMG]?$` are set in its `config.ini` and nothing else changes.
- [ ] **Step 3:** Run both and see them fail.
- [ ] **Step 4:** Implement. Packages are ticked unless done or blocked; AVDs too.
- [ ] **Step 5:** Run the checks. Commit `feat: restore the Android SDK packages and emulators`.

### Task 8: Texts and counts

Same files and steps as Task 3, for `android` (`Counts["android"]` = packages plus AVDs). Commit
`feat: show Android in the copy review and the wizard`.

---

## PR D: scheduled tasks

### Task 9: ADR

**Files:** Create `docs/adr/0003-scheduled-tasks-in-a-copy.md`; modify `docs/adr/README.md`.

- [ ] **Step 1:** Record the decision of spec part 4: which tasks travel, approval by hash of the XML shown, only the
  account name and SID rewritten, never overwrite, never follow to scripts. Format of ADR 0002.
- [ ] **Step 2:** Commit `docs: record how a copy carries scheduled tasks`.

### Task 10: Capture

**Files:**
- Create: `internal/pccopy/tasks.go`, `internal/pccopy/tasks_test.go`
- Modify: `internal/pccopy/inventory.go`, `gather.go`, `collect_windows.go`, `internal/settings/backup.go` (`extraName`)

**Interfaces:**
```go
type Task struct {
	ID    string   `json:"id"`              // tasks.MakeID(folder, name)
	File  string   `json:"file,omitempty"`  // "tasks/001.xml"; empty: named but not copied
	Runs  []string `json:"runs,omitempty"`  // files the task runs that the copy does not hold
}
// Inventory.Tasks []Task `json:"tasks,omitempty"`
// Sources.Tasks tasks.System; Full.ExcludedTasks []string (task ids the person left out: named, not copied)
func yours(p tasks.Parsed, me []string) bool
```

`yours` is true when `UserID` is one of `me` (ignoring case) and `Author` is empty or one of `me`. WinForge's own tasks
are left out, using the same test as `tasks.Classify` (`ReasonOwn`).

- [ ] **Step 1:** Write `TestYoursRule` with XML for: own task without author (true), own with own author (true), vendor
  author (false), group principal (false), another user (false).
- [ ] **Step 2:** Write `TestGatherTasks`: copied tasks have `tasks/NNN.xml` in `Bundle.Extra` with the exact bytes,
  the others appear without `File`; a task in `ExcludedTasks` has no `File` and no entry in `Extra`; a task whose XML
  holds `password=abc123` is in `Bundle.Suspects`; `Runs` names an
  existing script argument outside the chosen folders and settings files.
- [ ] **Step 3:** Write `TestExtraNameAllowsTasks`: `tasks/001.xml` yes; `tasks/a/b.xml`, `tasks/x.ps1`, `tasks/../x.xml` no.
- [ ] **Step 4:** Run them, see them fail, implement.
- [ ] **Step 5:** Run the checks. Commit `feat: copy the person's own scheduled tasks`.

### Task 11: Restore

**Files:**
- Create: `internal/restore/tasks.go`, `internal/restore/tasks_test.go`
- Modify: `internal/tasks/tasks.go`, `system_windows.go`, `system_other.go`, `fake.go`; `restorebind.go` (register after `repos`, before `startup`)

**Interfaces:**
```go
// added to tasks.System
Register(folder, name, xml string) error // fails when the task exists
func NewTasksStep(c *Copy, e Env, sys tasks.System) *TasksStep // ID() == "tasks"
func retarget(xml string, to Account) (string, bool)
type Account struct{ Name, SID string }
```

`retarget` replaces the text of `Principal/UserId`, `LogonTrigger/UserId` and `RegistrationInfo/Author`, and nothing else.
It returns false when the XML has a `UserId` anywhere else or a second account.

- [ ] **Step 1:** Write `TestRetarget`: the three places change, every other byte is equal; a second account or a
  `UserId` elsewhere returns false.
- [ ] **Step 2:** Write `TestTasksStep`: entries have `Risk "code"`, `Ticked` false and `Body` = the retargeted XML; an
  existing task id is `Done` when its command and arguments match and `Blocked` `a task with this name exists` when not; a
  missing command or script file is `Blocked`; `HighestAvailable` without elevation is `Blocked`; `Apply` registers exactly
  `Body`.
- [ ] **Step 3:** Run both, see them fail, implement. `Register` passes folder, name and XML as base64 JSON on standard
  input to a fixed PowerShell script calling `Register-ScheduledTask -Xml` without `-Force`, as `listScript` does.
- [ ] **Step 4:** Run the checks. Commit `feat: restore scheduled tasks one approved task at a time`.

### Task 12: Approval screen, texts and trial

**Files:** Modify `frontend/src/views/Restore.tsx`, `views/restore/EntryList.tsx`, `lib/i18n.restore.ts`,
`lib/i18n.backup.ts`, `docs/restore-trial.md`, `README.md`; test `frontend/src/test/restore.test.tsx`.

- [ ] **Step 1:** Write a test: on step `tasks` an entry has no checkbox, "Review" shows `body` as text (markup in it is
  not rendered), and only the approve button calls apply with that one id.
- [ ] **Step 2:** Make `review` true for `recipes` and `tasks` and add `tasks` to `NO_APPLY`. The approve hint and button
  for tasks say what will be registered.
- [ ] **Step 3:** In the copy review, name the tasks not copied, list the files to add (`Task.Runs`), and let a copied
  task be left out (`BackupRequest.ExcludedTasks` in `backup.go`), with a test that unticking one saves without it.
- [ ] **Step 4:** Add the step texts, the review count and the
  four new parts to the Windows Sandbox trial (emulators cannot run there).
- [ ] **Step 5:** Run the checks. Commit `feat: approve scheduled tasks in the restore wizard`.
