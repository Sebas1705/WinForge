# WinForge

[![CI](https://github.com/Sebas1705/winforge/actions/workflows/ci.yml/badge.svg)](https://github.com/Sebas1705/winforge/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/Sebas1705/winforge?include_prereleases)](https://github.com/Sebas1705/winforge/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Fast, profile-based installation of Windows apps and developer toolchains.

<p align="center">
  <img src="docs/screenshots/1.png" width="290" alt="Catalog: store-style grid of apps with open-source badges and install buttons" />
  <img src="docs/screenshots/2.png" width="290" alt="Rust profile: installed apps and the ones still missing" />
  <img src="docs/screenshots/3.png" width="290" alt="Install plan preview for the Rust profile before anything runs" />
</p>

WinForge scans the PC, shows which apps of a **curated catalog** are installed, and lets you save, export, import and apply **profiles** - from "Essentials" to "Rust", "Android" or "Containers" - installing only what is missing.

- **Catalog**: 870+ apps (a large share open source, filterable), each pinned to a [winget](https://github.com/microsoft/winget-pkgs) package. winget manifests carry the vendor's own installer URL and a SHA-256, and are moderated - that is the reliability this project builds on instead of re-hosting or scraping installers.
- **Profiles**: 40+ — base (Essentials, Everyday, Creator, Gaming, Runtimes, Open-source essentials, Privacy, System tools, …) and developer (Developer base, Java/Kotlin, Android, Web/Node, Python, Go, Rust, .NET, C/C++, Containers, Cloud, Databases, AI tooling). Profiles `extend` each other and apps `require` each other, so `dev-rust` brings the MSVC build tools Rust links with, in the right order.
- **Recipes**: vetted, idempotent post-install steps (Git defaults, `rustup default stable-msvc`, WSL 2 as default, long paths, Developer Mode, `ANDROID_HOME`), sign-in speed-ups (no startup delay, no reopened apps, a launcher's autostart off, Docker Desktop opening at sign-in), a Steam game install request (Wallpaper Engine). Your own recipes can join them, one file each, once you approve their hash.
- **Detection**: winget's inventory, the Uninstall registry keys, PATH and known folders - so tools installed by hand or by a version manager count as installed.
- **Install what you choose**: a whole profile, a subset of it (per-app checkboxes), or a single app from the catalog.
- **Updates**: lists catalog apps that have a newer version (parsed from `winget upgrade`, locale-independent) and updates the ones you tick. Apps outside the catalog are never touched.
- **Ignoring updates**: each update has an Ignore menu: skip that version (a newer one shows again), pause for 7, 30 or 90 days, or never update the app. Ignored updates are listed apart with the reason and a Stop ignoring button, are not counted in the menu badge, and are left out of Update all even when it is asked for by name. A damaged list stops updating rather than updating everything.
- **Portable plans**: any plan can be exported as a readable PowerShell script (`winforge-cli script <profile>` too), so a setup can be replayed on a PC without WinForge.
- **winget configure**: in advanced mode a profile can also be exported as a `.winget` file for `winget configure` (`winforge-cli configure <profile>` prints it), so a setup can be applied on a PC without WinForge or kept in a repository. It writes apps only, as `Microsoft.WinGet.DSC/WinGetPackage` resources, with every value quoted and pinned versions kept; WinForge recipes run scripts and are named in a comment but left out. The output is checked with `winget configure validate`.
- **Profile drift**: after a whole profile is applied, WinForge remembers which catalog apps (and versions) were installed. The profile page then reports what changed since: apps of the profile that are gone, apps installed since that the profile does not list (with an *Add to this profile* button on your own profiles), and versions that moved. *Accept these changes* makes the PC the new reference without touching it, and profile cards show how many changes there are. A selection that only shares a profile's name never rewrites its history.
- **Automatic updates**: a per-user scheduled task named `WinForge updates` (no administrator rights needed, only while you are signed in), daily or weekly at a time you choose, started from the Updates page. *Tell me* (the default) only checks and raises a Windows notification; *Update for me* also updates catalog apps, with the same rules as Update all: ignored, paused and skipped apps are left alone, apps that need administrator rights are reported instead of updated, recipes never run, WinForge itself is never touched and nothing is restarted. Each run is logged (the last 30 are kept) and listed on the page; a damaged ignore list stops the run. The task starts `WinForge.exe updates --scheduled` headless (so no console window flashes); `winforge-cli updates` runs the same code with documented exit codes. WinForge is built with Wails v2, which has no tray icon, so the visible side is a toast whose click opens WinForge on Updates through a `winforge://updates` link registered for your user.
- **History and going back**: every install, update and rollback WinForge makes is recorded (version before and after, result, source) and listed on the Updates page by day, with filters. The newest successful update of an app can be undone with *Go back to {version}*: it installs that exact version through the usual runner after a confirmation that warns some installers refuse downgrades and app data may not match, and offers to also skip the newer version so it is not updated straight back.
- **Uninstall**: the *Uninstall* page removes catalog apps through winget and checks afterwards that they are really gone. It then offers a leftovers review for the apps just removed: folders and shortcuts under a fixed list of places (AppData, ProgramData, Program Files, the Start menu, Desktop shortcuts) whose name equals the app's name, publisher and name, or winget id (never a loose substring), each with the reason it matched. Nothing is ticked, removal goes to the Recycle Bin only, and every path is checked again at the moment it is removed.
- **Icons and links**: each app shows its own icon and opens a detail panel with its website, publisher, license and install command.
- **PC health**: firmware (BIOS age, UEFI, Secure Boot, TPM, virtualization), drivers (missing, unsigned, old, GPU freshness), storage (disk health, free space), security (antivirus, firewall, BitLocker), Windows (support status, pending restart) and Windows Update (pending drivers and firmware). Read-only, with links to the right vendor pages. Each scan also leaves a small snapshot (score, per-area counts, free space and, when WinForge runs as administrator, drive wear and temperature) so the page can show a trend, with a table for screen readers and a Clear history button. On a laptop a battery card reports the full-charge capacity against the design capacity from `powercfg /batteryreport`, with a verdict and the cycle count; nothing identifying the battery is kept.
- **Startup**: the programs that start when you sign in, from the Run registry keys (current user, all users, 32-bit) and the two Startup folders, each with a switch. Switching off works the way Task Manager does, through the `StartupApproved` values, so nothing is deleted: the entry or shortcut stays and the same switch turns it back on. Items for all users need administrator rights and are locked without them. Anything that looks like Windows or security software asks first. Two more tabs list **services** and **scheduled tasks** that are not Microsoft's: services are shown only when every check proves they are third-party (drivers, Windows components and security services are hidden when in doubt) and only their start mode can change; tasks are shown only when they start at sign-in or boot and can only be switched on or off. Neither is ever stopped, run or deleted, WinForge remembers the original state so *Restore original* is there, a service others depend on asks first, and changes to services and to all-users tasks need administrator rights.
- **Developer**: an *environment doctor* and Windows features. The doctor only reads: it finds PATH entries that do not exist, repeat, are empty, relative or files, `JAVA_HOME`-style variables that point nowhere or at a folder that is not that tool, a variable that disagrees with the program that really runs, programs installed several times (which one wins and which are hidden) and Microsoft Store stubs standing in for Python. It never runs the programs it finds. Only user variables can be fixed, only the entries you tick, and a backup of the old values is saved first so the page can undo it; system-wide findings are reported, never changed. The features part shows WSL (with its distributions), Virtual Machine Platform, Hyper-V, Windows Sandbox and .NET 3.5 and turns them on or off as recipes: administrator rights, a restore point first and a restart when Windows asks. Turning WSL off leaves your distributions and Virtual Machine Platform alone.
- **Privacy**: a short, reviewed list of Windows privacy and noise settings for your own account: advertising ID, tailored tips and ads, suggested content in Start, Settings and the lock screen, most-used and recent items in Start, web results in Start search, the websites language list and feedback prompts. Each one shows its current state and the exact registry values it would write, and nothing is ticked by default. These are per-user (HKCU) values, so no administrator rights are needed. Instead of a restore point, which is coarser and needs administrator rights, WinForge saves the previous existence, type and data of every value before the first write (the newest 10 backups are kept in `%AppData%\WinForge\privacy-backups`) and puts it back exactly, including deleting a value that did not exist before; anything edited by someone else since is restored anyway and reported. Left out on purpose: removing built-in apps, disabling Defender, UAC or Windows Update, the telemetry level, any machine-wide (HKLM) policy, activity history and services (the Startup page covers those).
- **End of support**: the PC health page lists installed software (Python, Node.js, Java, .NET, PowerShell, Go, PHP, Ruby, MySQL, MariaDB, PostgreSQL and a few more) whose release line is past its vendor's end of support, or ends within 180 days, with the date and what to move to. The dates are a table bundled with each WinForge version (`catalogdata/eol.yml`, with its as-of date shown and a warning when it is over a year old). WinForge never sends your software list or versions anywhere, and it says nothing about security flaws that are not end of support.
- **Offline kit**: from a profile's More menu, *Create offline kit…* downloads each app's installer with `winget download` into a folder (for example a USB stick) and writes a `kit.json` with the SHA-256 of every file and the installer facts from the winget manifest. On a PC with no network or a slow one, *Install from an offline kit…* (Profiles page) opens the folder, checks every file against `kit.json` and the manifest's hash, lists the apps (nothing runs yet) and, after you confirm, installs the ticked ones through the same run window, silently. Only catalog apps and only what `kit.json` lists; a changed file, an unlisted file, a link or a path leaving the kit folder makes that app unusable and it is never run. Installers run from a private copy that is checked again, with the manifest's silent switches and never through a shell string. msi and exe installers are supported; Store apps, portable or zip packages, msix and installers with no known silent switches are listed as not included or as "cannot install offline". `kit.json` is not signed: compare the fingerprint shown when the kit is created with the one shown when it is opened.
- **Compare setups**: on the Profiles page, *Compare…* sets this PC against an exported profile file or a pasted share code, or two profile files against each other, and lists the apps only on one side, in both, with different versions (when both files pin versions) and unknown to this catalog. Comparing only reads: files are size-capped and validated, unknown apps and setup steps are reported and never run, and from the result you can install the missing apps through the usual plan, add the apps only on this PC to one of your profiles, or save the file as a profile. To compare this PC with a saved profile, use that profile's drift panel.
- **Diagnostic report and suggestions**: Settings has a *Diagnostics* section that shows exactly what a small report would contain and saves it only where you choose; WinForge never sends it, you attach it to a bug report yourself. It holds WinForge's version and build, the Windows version, edition and architecture, the language, administrator state, the winget version, the catalog size, the names, sizes and dates of WinForge's own files, the tail of its own log and counts from the last scans, with your user name and user folder removed; never your installed software list, paths outside WinForge's folder, environment variables, registry contents or profile contents. When a Catalog search finds nothing, *Not here? Suggest this app* opens your browser on a pre-filled GitHub issue; only the text you typed in the search box is included.
- **Assistant access (MCP)**: `winforge-mcp.exe`, shipped next to `WinForge.exe`, is a local MCP server over stdio (no port, no network) so an assistant such as Claude can ask this installation about the PC and, only if you allow it, act. Its default mode only looks; plans can be prepared in `--mode plan`; `--mode full` adds `winforge_apply_plan`, which runs a plan the assistant showed you, once, with the same run lock and administrator rules as the CLI. Everything a tool returns goes to the assistant's model, with your user name and folder removed. *Settings > Assistant (MCP)* shows the exact command to register it; the full tool list, the privacy notes and what is not covered are in [docs/mcp.md](docs/mcp.md).
- **Made to be scanned, not read**: a store-style catalog of icon cards (grid or list), profiles as cards with their apps' icons and a progress ring, quick-start tiles and a "popular" shelf on the home screen, a health score with one card per area, short plain-language descriptions in Spanish and English for ~100 popular apps and every built-in profile, "?" help bubbles, and a three-screen first-run guide.
- **Simple or advanced**: simple (the default) hides ids, versions, publishers' links, logs and script/winget exports; advanced shows them. Switch in the sidebar.

## App Hub

App Hub is a keyboard launcher for finding and opening installed apps and games. It is off by default. Enable it in Settings to start it at sign-in. Its default global shortcut is **Ctrl+Shift+Space**, which takes that combination away from VS Code and JetBrains IDEs while the Hub is running. You can change the shortcut in Settings.

## Desktop widgets

The **Widgets** page puts cards on the desktop, drawn by [Rainmeter](https://www.rainmeter.net/) and fed by WinForge:
GitHub, pull requests waiting for your review, your git projects, storage, self-hosted CI runners, Docker, AI
tools and a system monitor. Choose which are shown, their size, colour, title, position and content, then
**Save and apply**. A profile made from this PC carries the widget settings, and any profile of your own can
save, apply or drop them from its page. Exported profiles include the folder paths; share codes leave widgets out. GitHub, review and runner cards read through your own signed-in `gh` CLI, and the monitor reads
LibreHardwareMonitor's local web server. Claude Code activity counts session files by date and never opens them. Settings can be exported and imported; the file holds folder paths, never tokens. WinForge only
writes inside its own `WinForge` skins folder, and stays in the background from sign-in while a card is on.
The Docker and CI runners cards offer optional stop, start, one-time restart, and automatic restart controls.

## Trust model

| Thing | Where it lives | Can it run code? |
|---|---|---|
| Catalog apps | `catalogdata/apps/*.yml`, embedded in the binary | Only through winget, with the manifest's hashed installer |
| Recipes | `catalogdata/recipes/*.yml`, embedded | Yes - this is the only place scripts exist, reviewed in PRs |
| Profile files (yours or imported) | JSON, data only | **No.** They reference catalog ids and recipe ids; unknown ids are dropped, unknown fields rejected |
| Local recipes (yours) | YAML in `%APPDATA%\WinForge\recipes`, ids `local-*` | Only after you approve the SHA-256 of the exact file (`winforge-cli recipes approve`); one changed byte revokes it. A profile can name one but never carry it. See [ADR 0001](docs/adr/0001-local-recipes.md) |

`winforge-verify` checks every catalog entry against `microsoft/winget-pkgs`: the package exists, its **publisher matches the one the catalog expects** (catches hijacked or typosquatted ids), and every installer is HTTPS. It writes `catalog.lock.json` (version, publisher, installer hosts and hashes) so any change is a reviewable diff. CI runs it on every push and weekly. It reads winget-pkgs from one shallow, blobless, sparse git clone (`-source http` uses the GitHub API instead); lookups GitHub keeps rate limiting are reported as unverified and keep their previous lock entry instead of failing the run.

## Layout

```
catalogdata/     apps, profiles, recipes (YAML, embedded)
internal/
  catalog/       model, strict loader, validation, profile resolution
  system/        winget export, registry, PATH detection, elevation
  install/       plan (diff against the PC) and runner (winget + recipes)
  profile/       store, export/import, `winget import` export
  updater/       release lookup, semver compare, SHA-256-verified installer download
  updates/       the updates a person chose to ignore: never, one version, or for a while
  appconfig/     the few settings kept on disk, such as where profiles live
  drift/         what the PC looked like when a profile was applied, and what changed since
  envdoctor/     PATH and *_HOME checks, user-variable fixes with backup and undo
  winfeatures/   state of Windows optional features and of WSL
  privacy/       reversible per-user privacy settings, with exact backups
  eol/           end-of-support dates for installed software (data in catalogdata/eol.yml)
  offlinekit/    offline kits: create, verify and install from a folder
  compare/       compare this PC, profile files and share codes
  diag/          the diagnostic report and its scrubbing
  exitcode/      the exit codes every winforge-cli command shares
  cliout/        the --json envelope and global flags of winforge-cli
  mcpkit/        the contract between the MCP server and its tools
  mcpserver/     the MCP protocol, safety modes, plan store and redaction
  mcptools/      the MCP tools: sysapps (apps), pcread (PC state), actions (plans)
  planrun/       running an install plan and reporting each step (CLI and MCP share it)
  sched/         scheduled automatic updates: task, headless run, run log, toast
  history/       what WinForge installed, updated or rolled back, and the way back
  uninstall/     leftovers search and the matching rules that decide what is offered
  healthhistory/ health snapshots and the trends read from them
  battery/       laptop battery report parsing and its verdict
  services/      third-party services and their start mode
  tasks/         third-party scheduled tasks that start at sign-in or boot
  origstate/     the original state of what WinForge changed, so it can be restored
  localrecipes/  your own recipes, approved by the hash of the exact file
  startup/       what starts with Windows, and switching it on and off without deleting it
  storage/       cleanup categories, old project folders, virtual disks, biggest files and folders, duplicates, Recycle Bin
cmd/winforge-cli headless: scan | profiles | plan | apply | script | configure | export | check
cmd/winforge-mcp    local MCP server for assistants
cmd/winforge-verify  catalog verifier
app.go, main.go, frontend/   Wails desktop app (Go + React/TypeScript)
```

The desktop stack, CI and release pipeline follow [Templetry's desktop app](https://github.com/Templetry/desktop). If the pattern proves out, a `go/wails-desktop` form in the Templetry catalog would generate the same skeleton.

## Growing the catalog

Entries are generated from winget-pkgs manifests, so every fact (name, publisher, homepage, license, description) is the manifest's, not something typed from memory.

The gaming section (`gaming/emulators`, `gaming/mods`, `gaming/engines`, `gaming/launchers`) was built from `winget search --tag emulator|emulation|retro|mod` plus keyword searches; the list is `tools/catalog-lists/gaming.txt` and only apps that exist in winget-pkgs can be in it (RPCS3, Snes9x or Cheat Engine, for example, are not published there, so they are not here). Cards get a Spanish and English line from `catalogdata/taglines.yml`, which, unlike `featured.yml`, does not add the app to the popular shelf. The catalog shows a sub-category row under big categories such as Gaming and Development.

```bash
# 1. add "category|Winget.Id[|catalog-id[|Display name]]" lines to a file in tools/catalog-lists/
# 2. import: skips ids already in the catalog, unknown ids, pre-release channels (Beta/Nightly/...),
#    ids in tools/catalog-lists/deny.txt, and manifests without an https homepage or https installers
go run ./cmd/winforge-import -list tools/catalog-lists/general.txt -out catalogdata/apps/general-more.yml
# 3. regenerate detection rules for every app (see below) and the verification lock
go run ./cmd/winforge-import -detect
go run ./cmd/winforge-verify -lock catalog.lock.json
```

- **Open source** is derived from each app's `license` (`catalog.IsOpenSource`, conservative: proprietary, source-available and unknown are false) and drives the "Open source" filter and badge.
- **Detection**: winget only knows about apps it installed or could correlate. `-detect` writes `catalogdata/detect/detect.yml` from each package's *Apps & features* name, so an app installed by hand is still recognised. Rules are version-tolerant (`Git` matches "Git version 2.50" but not "Git LFS").
- **Denying**: put an id in `deny.txt` with a reason to keep it out for good (adware-style bundlers, end-of-life runtimes, unofficial builds).
- The importer waits out GitHub's API limit and remembers ids that do not exist (`tools/catalog-lists/.notfound`, git-ignored); export `GITHUB_TOKEN` for the 5000/hour budget.

Apps that are not in winget (Gradle, Maven) are deliberately absent rather than served from an unofficial source; projects use their wrappers.

## PC health

`winforge-cli health [updates]` or the *PC health* page run one read-only PowerShell scan (CIM/WMI queries, no installs, no network) and turn it into checks. Passing checks count too, so the page can say "16 of 17 checks fine"; a check that needs administrator rights and cannot be answered is *unknown*, never a failure.

- **Drivers**: Windows' own in-box drivers (version `10.0.x`, "(Standard ...)" makers, dates like 2006) are never called old. Devices with a problem code are named by hardware id and vendor (`ACPI\RTK5452` is Realtek), because Windows often gives them no name.
- **BIOS and firmware**: WinForge shows the version, date and age, and links to the maker's support page and a search for your exact board. It does not guess "the latest version": vendors publish it in incompatible ways, and a wrong answer on firmware is worse than none. Windows Update is queried for pending driver and firmware items (it never downloads or installs).
- **Privacy**: no serial numbers, user names or addresses are collected, so an exported Markdown report can be pasted into a forum.
- **Wording**: findings are keys plus parameters, worded in the interface language; a test checks every key the Go analyzer can emit has text in both languages.
- Run `go test -tags live -run Live -v ./internal/health` on a Windows PC to see the raw scan.
- **Repairs**: a finding that can be fixed by itself has a **Fix it for me** button, and the attention list has **Fix everything I can**. Repairs are recipes (`catalogdata/recipes/repairs.yml`) run through the same plan, progress, retry and "restart as administrator" as installs, then the PC is scanned again. They cover missing drivers (device rescan plus Windows Update drivers), pending driver and Windows updates (feature upgrades are left for you), Defender definitions and real-time protection (left alone when another antivirus is in charge), the firewall, and a DISM + SFC repair of Windows files under *Maintenance*. A System Restore point is made first when drivers or system files change. Never automatic: BIOS and firmware, anything Windows Update does not offer (those keep their vendor links), and restarts, which ask first and can be cancelled for 30 seconds. A test parses every repair script with PowerShell itself.

## Storage

The *Storage* page shows each drive's free space and has five tools. Nothing is removed without a confirmation that lists what will go.

- **Free up space** scans 25 fixed categories and cleans the ones you tick: your temporary files, Windows temporary files, the Recycle Bin, thumbnail caches, crash dumps, Windows Update and Delivery Optimization caches, the old `Windows.old`, the caches (never passwords, cookies or history) of Chrome, Edge, Firefox and Brave, graphics shader caches, the package caches of npm, pip, NuGet, Go, Gradle, Yarn, pnpm, Cargo and the Android tools, the Gradle distributions that projects downloaded, and Docker's build cache and unused images. Safe categories start ticked; *review* ones (shader caches, Gradle, pnpm, Cargo, Docker, `Windows.old`) do not, and say what they cost. The list lives in `internal/storage/storage.go`; nothing is discovered by scanning the disk.
- **Biggest things** lists the largest files and folders under a place you pick; you can show one in Explorer or move it to the Recycle Bin.
- **Biggest things** also has a *Map* tab: a space map (treemap) of the folders inside the folder you are looking at, where each block's area is its size. Click a block, or press Enter on it, to look inside; the arrow keys move between blocks, and the same numbers are available as a table.
- **Duplicate files** finds identical files (by size, then a hash of the first 64 KB, then the whole file) in the folders you choose. The oldest copy is kept by default and the interface cannot select every copy. Build output and dependency folders (`node_modules`, `build`, `.git`...) are skipped, and hard links are not duplicates.
- **Old project folders** finds the `node_modules`, Rust `target`, Maven `target`, .NET `bin`/`obj` and Gradle `build`/`.gradle` folders of projects you have not worked on for 30 to 365 days, in the folders you choose. A folder is only listed when a file of the project beside it proves what it is (`package.json`, `Cargo.toml`, `pom.xml`, a `.csproj`, `build.gradle`), and git activity counts as work. They are deleted for good, so nothing starts ticked, the question says so, and each folder is checked again at the moment it is deleted.
- **Virtual disks** lists the WSL and Docker Desktop disk images with their size and lets you show them in Explorer. It never offers to delete, move or compact them: compacting needs `wsl --shutdown`, which would end your open Linux sessions.
- **Optimize** runs, as recipes with the usual progress and retry: TRIM for SSDs, defragmentation for hard drives only, the DISM component cleanup, and turning hibernation off (which also turns Fast Startup off).

How it stays safe: a category empties only the folders in its fixed list, resolved from the user's environment and refused if one resolves to a drive root, the profile, Documents, Downloads or Windows itself (a `TEMP` pointing at your documents deletes nothing). Links and junctions are never followed, files modified in the last 24 hours in temp folders are kept, categories that need administrator rights are not attempted without them, and what a clean frees is what was really removed. Docker is only ever asked to prune its build cache and unused images, never containers or volumes. Moving to the Recycle Bin is only possible for files a scan listed to you in this session, and never for every copy of a duplicated file, even if the interface asked. Large scans run in parallel across folders, show live counters and can be cancelled.

## Plain-language text

Winget manifests are written in English for maintainers. For what people actually read: `catalogdata/featured.yml` gives ~100 popular apps a one-line description in each language (validated: known id, both languages, at most 60 characters; its order is the "Popular" shelf), and `frontend/src/lib/profileText.ts` does the same for every built-in profile (a test fails if a profile has none). Everything else falls back to the catalog's own text. Profiles you create keep your words.

## Icons

`go run ./cmd/winforge-icons` downloads each app's icon into `frontend/public/icons` (shipped inside the app, so the interface never contacts a vendor). Sources, in order: the GitHub owner avatar for GitHub-hosted projects, the winget manifest's own icon, the icons the homepage declares, then `/favicon.ico`. Content is identified by its bytes, SVGs with scripts are refused, and an icon that is byte-identical across three or more different brands (a host's default) is dropped, leaving the initials avatar. Icons are the projects' own marks, shown only to identify the app. **GitHub avatars are used only for organizations**: a personal account's avatar is a photo of a person, so projects owned by an individual show initials instead (`go run ./cmd/winforge-icons -github` re-applies the rule).

## When things go wrong

A failed step says what to do about it in plain words (needs administrator rights, another installer is running, the download failed, out of disk space...), decided from winget's exit code and the installer's own. **Retry what failed** runs only the steps that did not finish; when administrator rights are the cause, one button restarts WinForge elevated. What a run leaves undone is stored in `%AppData%\WinForge\pending.json`, so after a Windows restart, a crash or an elevated relaunch the app offers to continue where it stopped.

## Settings backup

The *Settings backup* page has two halves.

**Create a backup** puts into one zip any of: the list of catalog apps installed on this PC (as a WinForge profile), the configuration of ~30 apps, and folders you add yourself (documents, projects, saves; up to 2 GB). The settings come from a fixed list in `internal/settings/sets.go`: VS Code and its forks (with the extension list), JetBrains IDEs, Sublime, Vim/Neovim, Git, GitHub CLI, Windows Terminal, Alacritty, WezTerm, PowerShell, shell and Starship, SSH config, Docker Desktop, WSL, Cargo, Notepad++, PowerToys, Flow Launcher, AltSnap, AutoHotkey, ShareX, OBS scenes, VLC, mpv, winget, the oh-my-posh theme and your AI coding agents (Claude Code, Codex and the shared `.agents` skills: instructions, settings, skills, hooks and memory, never logins, sessions or history). Of each JetBrains IDE and Android Studio only the newest version is taken, without recent projects, local paths or the signed-in account. Only listed files are read; browser profiles, SSH keys, tokens, saved logins and stream keys are never on the list (a test enforces it). Every entry gets a SHA-256 in the manifest, and the file is read back and verified right after it is written.

**A full copy of this PC** adds, on top of the settings and folders you tick, what a rebuild needs: the installed catalog apps as a profile, your local recipes (never their approvals), WinForge's own settings, profiles and cards, and `inventory.json`, a list of other winget packages and programs, Steam games, user environment variables (the value of a secret-looking one is left out), Windows features, a fixed list of Windows preferences (theme, File Explorer, taskbar, clipboard history, mouse and keyboard; `internal/pccopy/preferences.go`), global npm packages, Go tools, Ollama models and the git repositories under a folder you choose. Before saving, WinForge says what it could not read, which repositories hold work that exists nowhere else and which files look like they hold a secret. The zip is not encrypted, and the content check is a warning, not a guarantee. Restoring the added parts is not in the app yet.

**Rebuild from a backup** opens a copy and walks through its steps. The copy is first copied to a private place and checked against its own checksums, and what you preview is what is applied. Nothing runs until you tick it and press *Apply ticked*; every step can be skipped. See *Restore a copy of this PC* below.

## Restore a copy of this PC

A *full copy* (Backup page, "Everything on this PC", or `winforge-cli backup --full`) is a zip with your catalog apps, other winget packages, local recipes, app settings, folders, WinForge's own settings, user variables, Windows features and preferences, npm/Go/Ollama tools and your repositories, plus a list of what could not be carried. **Rebuild from a backup** opens one on a new or reinstalled PC and goes through eleven steps, in this order:

1. **Apps**: catalog apps, through the usual install window.
2. **Other packages**: winget packages outside the catalog, unticked, with the recorded version.
3. **Local recipes**: each script is shown whole; it runs only after you press *Approve and add* (see ADR 0002). Approvals are never in a copy.
4. **App settings and folders**: files that run code (shell profiles, scripts) start unticked; replaced files are kept as `*.winforge-bak`; folders never overwrite anything.
5. **WinForge settings**: its own settings, profiles and widgets.
6. **Variables and PATH**: each PATH folder is its own choice, the registry type is kept, and the old value is saved so you can put it back by hand. Secrets are never copied.
7. **Windows features**: one `dism` call, administrator rights required.
8. **Windows preferences**: the fixed list, ticked where this PC differs; the old value is shown and saved, nothing is deleted, and changes show after you sign out. Windows may refuse one (such as the widgets button); it fails alone.
9. **Developer tools**: npm packages, Go tools and Ollama models (unticked, large).
10. **Repositories**: cloned again from their remotes into a folder you choose; a folder that exists is never touched.
11. **Left to do by hand**: secrets, sign-ins (browsers, SSH keys, Git hosts, cloud CLIs, game stores), programs nothing installs, and anything that failed. Nothing runs here.

What is **never copied**: passwords, tokens, SSH keys, browser profiles and logins, secret variable values, recipe approvals, and the work in a repository that has no remote or is not pushed (the copy only lists it). The copy is not encrypted, so keep it where only you can read it.

**Resuming**: the copy is first copied to a private place and checked against its own checksums, so what you preview is what is applied. Each result is saved before the next item starts, in a progress file tied to that exact copy. Close the app at any point, open the same copy again and finished items show as done. An item that was running when the app closed is not trusted: it is checked again, or shown as "result unknown". Whatever failed is listed in the last step.

Nothing in the wizard was tried on a real clean PC by the tests: they use fakes. `docs/restore-trial.md` describes the Windows Sandbox trial to do by hand.

## Games for your emulators

The *Games for emulators* page lists the emulators WinForge finds installed on this PC and, for each system they play, where to look for games: free and open-source games, homebrew, ROM hacks, fan translations and randomizers (`catalogdata/emulation.yml`). Every entry is a link to the project's own page, opened in your browser. **WinForge does not download or host games**, and a test refuses links to sites that share commercial games without permission. Hacks, translations and randomizers are patches with no game data, so the page says they need your own copy of the original.

**Installable games.** For the systems your emulators play, the page also lists free games that can be installed in one click (`catalogdata/games.yml`: the freeware adventures ScummVM publishes, Freedoom, Libbet, the public-domain Mystery House...). Only games whose authors allow free redistribution are listed, each with the SHA-256 of the exact file: a download that does not match is discarded, downloads are https-only from `downloads.scummvm.org` and `github.com`, and a zip cannot write outside the game's folder. Games go to `Documents\WinForge Games\<system>\<game>` (changeable), and each folder carries a receipt so only what WinForge installed is ever removed. WinForge then finds the emulator on disk (PATH, Program Files, WinGet packages) to start the game with **Play**, or tells ScummVM about it with `--add`; emulators whose command line is not known are not launched, and the page says where the game is. Hacks, translations and randomizers are not installed this way: they need your own copy of the original game.

The same page has a **patch tool**: choose your game and an IPS, UPS or BPS patch and WinForge writes `<game> (patched)` next to it. UPS and BPS carry the checksum of the game they were made for, so a wrong version is refused with a clear message; an old 512-byte SNES copier header is handled. The original is never changed and nothing existing is overwritten (`internal/patch`).

## Sharing and shortcuts

A profile can be copied as a **share code**: one line of text (`WF1.…`) to paste in a message, imported through *Profiles > Import from code*. `Ctrl+K` (or `/`) jumps to catalog search from anywhere. Apps can be uninstalled from their detail panel, after a confirmation.

## Develop

```bash
cd frontend && npm ci && cd ..
go test ./...                 # core logic
wails dev                     # app with hot reload (http://localhost:34115 for browser debugging)
wails build -nsis             # portable exe + installer
go run ./cmd/winforge-cli scan
```

Requires Go 1.26, Node 22 and the [Wails CLI](https://wails.io) v2.

`winforge-cli plan|apply|script|configure` take a catalog profile id, the id of a profile made in the app, or `--file profile.json`, so a profile can be applied on a PC where it was never saved. `winforge-cli backup <file.zip>` writes the app settings of a backup (the archive the Backup page restores), and with `--full [--repos <dir>]` a copy of this PC; `winforge-cli recipes` lists your own recipes (`%APPDATA%\WinForge\recipes`), shows their script and SHA-256, and approves or revokes an exact file; the CLI is a release asset (`WinForge-cli-<tag>-windows-amd64.exe`). A damaged settings or approvals file, or a profiles folder that is not available, is reported on stderr and the command goes on with the defaults.

`winforge-cli` is made for scripts. Every command accepts `--json` (stdout is one JSON document, human logs go to stderr), `--quiet`, `--no-color`, `--yes`/`--non-interactive` and `--timeout <duration>`, and nothing ever waits for input. Exit codes are the same everywhere: 0 ok, 1 finished with failures, 2 usage, 3 another run in progress, 4 winget missing, 5 data unreadable, 6 timeout, 7 administrator rights needed, 8 finished but a restart is needed. With `--yes`, `apply` refuses (exit 7) a plan that needs administrator rights when the shell is not elevated, instead of raising a UAC prompt. `--json` documents start with `schema`, `command`, `ok`, `exitCode` and `error`; fields are only ever added. `go run ./cmd/winforge-eol` refreshes the end-of-support table (`-check` compares without writing); the app never fetches it.

UI tests (`cd frontend && npm test`) drive the whole app against a mocked Go API: install flow, profiles, health, language parity, dialogs and focus handling. Dialogs share one modal stack (`useModal`), a boundary catches render crashes, and text on accent colors uses `--accent-ink` to keep contrast in both themes.

## Releases, installer and updates

- **CI** (`ci.yml`): frontend tests + build, gofmt, vet and Go tests on Windows; portable-logic tests on Linux; the catalog verifier (weekly too); and an **installer job** that builds the NSIS installer, installs it silently, starts the app, uninstalls silently and fails if anything is left behind.
- **Release** (`release.yml`): push a tag `vX.Y.Z` to publish. Tests gate the build; the tag is stamped into the binary and the installer; assets are `WinForge-<tag>-windows-installer.exe`, the portable `.exe` and `SHA256SUMS`. Tags with a suffix (`-rc1`) publish as pre-releases so they never reach the updater. Run the workflow by hand for a dry run that publishes nothing.
- **Updater** (in the app, Appearance > Updates): checks GitHub's latest release at startup (can be turned off) and offers **Update now**. It downloads the installer, **verifies it against the release's `SHA256SUMS`** (and that the URLs belong to this repository), then launches it and quits. Development builds are never offered updates.

## Roadmap

- Portable/zip installs with pinned hashes for tools missing from winget (Gradle, Maven, Android command-line tools).
- Per-app options in profiles (scope, install location) and version pinning UI.
- Upgrade view (`winget upgrade` for catalog apps) and drift detection against a profile.
- Signed releases; Scoop/winget publication of WinForge itself.
- Spanish UI.

## Appearance

The gear button sets language (automatic, Spanish, English), theme (system, dark, light), **design style** (classic, minimal, material, liquid glass, neumorphic, brutalist), accent colour and list density; choices persist per user. Catalog text (app names, descriptions, profile names) comes from the catalog and is not translated.

**Profiles folder.** Settings can keep the profiles in a folder you choose, for example one that OneDrive or Dropbox syncs between PCs. Moving offers to copy the profiles first and never overwrites a file already there; the old folder is left as it is. If the folder is not available at start (OneDrive not signed in), the default folder is used and a note says why; the choice is kept for when it comes back. Conflicted copies a sync client leaves behind do not show a profile twice, and deleting a profile removes them too.

**Command palette.** Ctrl+K (Cmd+K) opens a palette from any screen: type a page, an action (scan again, check updates, health scan, settings, simple or advanced mode), an app or a profile, move with the arrow keys and press Enter. Text that matches nothing else becomes a catalog search. It matches without accents and in any word order. `/` still jumps to the catalog search and can be switched off in Settings.

Design styles live in `frontend/src/styles.css`, each scoped to `:root[data-style=...]` so the classic look is untouched; a style changes shape, depth and surfaces, never layout. The default visual language is "steel and ember": slate surfaces and one warm accent that lights only what is done or chosen. Its recurring motif is the **tally strip**, one cell per app (or per step during an install), lit when installed; the home screen shows every catalog app as one tick on a ruler. Fonts (Bricolage Grotesque, IBM Plex Sans and Mono, latin subsets) are bundled, so the app works offline. The logo source is `frontend/src/logo.svg`; `build/appicon.png` and `build/windows/icon.ico` are rendered from it.
