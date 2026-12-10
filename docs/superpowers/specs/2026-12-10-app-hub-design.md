# App Hub: a compact launcher inside WinForge

Status: draft, waiting for the owner's approval. Date: 2026-12-10.

## Intent

All of a person's apps in one place, without keeping two tools. Today a separate PowerShell/WPF launcher shows apps in numbered
groups and registers new ones with keyword rules; WinForge installs and manages them. The launcher becomes part of WinForge.

## Goals

- `Ctrl+Shift+Space` opens a small launcher window, from any program, almost at once.
- Every installed app that can be launched shows up by itself: Start Menu shortcuts, Store apps, Steam and Epic games.
- Apps that match the catalog get their name, icon and group without any work.
- Apps that do not match are listed as "to catalog": the person gives each a name and a group, or hides it.
- Works the same with keyboard only: type to search, `1`-`9` switch group, `Enter` launches, `Esc` closes. Digits switch group only while the
  search box is empty (so `7-Zip` can be typed); `Alt+1`-`Alt+9` always do; every group is reachable with Tab and arrows.

## Non-goals

- Replacing the Start menu or the taskbar, or searching files and the web.
- Adding the person's entries to the public catalog, or relaxing its winget id and publisher checks.
- Launching arbitrary commands typed by the person.
- A tray icon, themes of its own, or support for other systems.

## Anti-goals (failure even if it works)

- The hotkey takes seconds, or a console window flashes.
- Popups that interrupt to ask for cataloguing.
- Duplicate entries for the same program (for example the English and Spanish shortcuts of one system tool).
- Hundreds of uncatalogued system tools to classify by hand on first run.

## Constraints

- Go + Wails v2.13 (one window per process) + React. UI text in Spanish and English; light and dark follow the existing setting.
- Detection today (`internal/system`) returns only catalog matches and no launch target. The catalog is embedded in the binary.
- Public repository: nothing personal in code, tests or fixtures.
- Trust model: data files never carry commands.

## Approaches

1. A page inside the main window. Simplest, but launching means going through the whole app. Rejected.
2. A compact window opened by a shortcut that starts WinForge. One codebase, but as slow as a cold start. Rejected.
3. **Chosen:** the same executable runs a resident, hidden launcher process that owns the global hotkey and shows its window.
   Instant, at the cost of a process in memory (expected to be around 100-200 MB because of WebView2; not measured).

## Design

### Process

- `WinForge.exe hub` runs the launcher: starts hidden, registers the hotkey (`RegisterHotKey`), frameless, always on top,
  centred on the monitor with the mouse. `Esc`, losing focus or launching an app hides it; it does not quit.
- Only one launcher runs per user session. A second `WinForge.exe hub` asks the running one to show its window and exits. This
  uses its own mutex and a named pipe with retry and acknowledgement, not Wails' single-instance lock, which can race at start.
- The main window is a separate process. Wails has no global hotkey or monitor-under-cursor API: both are Win32 calls, with
  per-monitor DPI, and the search box must end up with keyboard focus.
- The updater, the installer and the uninstaller must ask the launcher to quit and wait for it before replacing the file. An
  update keeps the feature on; uninstalling removes the sign-in entry. These flows are tested on a disposable VM.
- Theme, language and hotkey move from the web view's `localStorage` to the shared settings file, which the launcher watches.
  A new hotkey is saved only after it registers.
- Off by default. Turning it on in Settings starts it and registers it to start at sign-in for the current user; turning it off
  stops it and removes that entry. Uninstalling or updating WinForge must stop it and clean up.
- The hotkey is configurable; the default is `Ctrl+Shift+Space`. If registration fails because another program holds it,
  Settings says so. As a global hotkey it takes that combination away from editors that use it (VS Code, JetBrains IDEs):
  Settings states this next to the field.
- While a game or another full-screen app is in front the launcher releases the hotkey, so the keys reach that app (in many
  games Ctrl+Shift+Space is walk, crouch and jump at once). A maximized window does not count as full screen.

### Inventory (new package, read-only)

- Sources: Start Menu shortcuts (user and all users), Store apps, installed Steam games, installed Epic games.
- Each item has a stable identity (app user model id, Steam app id, Epic app name, or the normalised shortcut target plus
  arguments) and a launch action resolved on this PC.
- Items with the same identity are one entry. Uninstallers, readmes, help and web links are left out. Entries whose target no
  longer exists are not shown.
- A refresh runs when the launcher starts and in the background when it is shown; the window opens from the cached result.
- Each source has its own launch and "still installed" check (a Store app or a Steam game may have no executable to test).
  A Steam or Epic game that also has a shortcut is one entry, merged only on explicit evidence.
- Catalog matching is per item and needs verifiable evidence (app user model id, or executable path and publisher under the
  catalog entry's detection rules). `system.Detect` only says that an app is installed, so it is not enough by itself.
  Ambiguous matches stay unmatched. A matched item takes the catalog name, icon and category.

### The person's entries

- `hub/apps.json` inside the profiles folder, so it travels with the profiles. Per identity: name, group, hidden. Groups with
  their order. It stores no paths to run and no commands: launching always uses what this PC's inventory found. Identities are portable
  where possible (package, Steam and Epic ids; paths written with known-folder tokens). Copying or switching the profiles
  folder must carry this file, which today's copy skips because it is in a subfolder.
- Default groups come from the top catalog category. Up to nine are reachable with number keys.
- A damaged file is reported and never overwritten; the launcher then works with catalog data only.
- First run: if the Start Menu holds folders named `<digit> <name>`, offer once to import them as groups, and their
  shortcuts into those groups.

### Interface

- Launcher: search box, group chips with counts, grid of icons, a corner badge "N to catalog".
- The badge opens the main window (or brings it forward) on a "Launcher" page listing those items: name, group, hide; several at once. The same page
  edits groups and already catalogued entries.
- Icons come from the shortcut, executable or package, with the bundled catalog icon or initials as fallback; cached on disk.

## Success

- With the launcher running, the window is visible and accepts typing within about 300 ms of the hotkey.
- On a PC with the old launcher, every app it showed that still launches is present, with no duplicates.
- Closing it leaves nothing on screen; turning the feature off leaves no process and no sign-in entry.

## Verification

Unit tests for inventory parsing, identity and de-duplication, matching, the entries file and the import, with fake sources
(no test reads the real PC). Frontend tests with the mocked API for keyboard use, both languages and both themes. Manual on a
real PC: hotkey, focus, multi-monitor and scaling, sign-in start, update and uninstall.

## Left to the builder

Package and binding names, how the frontend tells the two windows apart, the cache format, and the exact Win32 calls.
