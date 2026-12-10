# Desktop Widgets, Stage 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans. Implemented by Codex, reviewed by the planning session.

**Goal:** Disks and Projects cards drawn and fed by WinForge, configured on a Widgets page, with import and export.

**Architecture:** a new `internal/widgets` package (settings, renderer, sources, collector, Rainmeter control). The
resident hub process runs the collector; the main window edits settings through bindings.

**Tech stack:** Go, Wails v2, React 19, vitest. **Spec:** `docs/superpowers/specs/2026-12-10-widgets-design.md`.

## Global Constraints

- No personal paths, repository names or tokens in code or fixtures. UI text in es and en.
- No test touches the real PC: no real Rainmeter, drives, repositories or `Documents` folder; inject them.
- WinForge writes only inside `<skins>\WinForge\` and never edits other skins or `Rainmeter.ini`.
- Commands run hidden, without a shell, with a timeout.

## Review Focus

A damaged or future-version `widgets.json`; a repository or volume name containing Rainmeter syntax (`[`, `#`, `%`, quotes,
newlines); non-ASCII names; Rainmeter missing, closed or portable; a configured folder or drive that no longer exists.

### Task 1: Settings
`internal/widgets/config.go`: `Config{Version int; Cards map[string]Card}`, `Card{On bool; X, Y int; Placed bool; Scale
float64; Accent, Title string; Rows int; Folders, Drives []string; OnlyChanged bool; WarnAt, CriticalAt int}`;
`Load(dir) (Config, error)`, `Save(dir, Config) error` (atomic), `Normalized()`. Defaults: off, scale 1.0 (0.7–2.0), rows 4
(1–12; list holds 20), warn 85, critical 95.
- [ ] Tests: missing file gives defaults; damaged file errors and is not overwritten; ranges clamp. Commit.

### Task 2: Renderer
`render.go`: `Sanitize(string, max int) string`; `Skin(card Card, id string, view View) []byte` (UTF-16 LE with BOM) and
`Data(view View) []byte`, with `View{Header string; Summary []Line; Items []Item}`, `Item{Title, Detail, Right, Color,
Open string}`. Mouse wheel scrolls through one generated Lua file; a click opens `Open` only if it is an existing local
folder or an `https` URL.
- [ ] Tests: golden skin; hostile names are inert; unsafe `Open` targets are dropped. Commit.

### Task 3: Sources and collector
`type Source interface{ Collect(ctx context.Context, c Card) (View, error) }`; `disks.go` (volume list behind an
interface, Windows implementation), `projects.go` (`git` behind a runner; folders one level deep; sort by last activity;
branch and changed count). `collector.go`: `Run(ctx)` writes data for enabled cards every 120 s, reloading settings each
cycle; one failing card shows the error on itself and does not stop the others.
- [ ] Tests with fakes, including a missing folder and a missing `git`. Commit.

### Task 4: Rainmeter control
`rainmeter.go`: `Find() (exe, skinsDir string, err error)`; `Apply(cfg Config) error` writes skins, then `!RefreshApp`,
`!ActivateConfig "WinForge\<Card>" "<Card>.ini"` or `!DeactivateConfig`, and `!Move` when `Placed`;
`ReadPositions(cfg *Config) error` reads `Rainmeter.ini` (UTF-16); `OtherSkinsLoaded() []string`.
- [ ] Tests with a fake runner and a temporary skins folder. Commit.

### Task 5: Bindings, background process and install
`widgetbind.go`: `WidgetsState()`, `WidgetsSave(Config)`, `WidgetsKeepPositions()`, `WidgetsExport()`,
`WidgetsPreviewImport()`, `WidgetsImport()` (native file dialogs; the previous file is kept as `widgets.previous.json`;
missing folders and drives are listed and skipped). `hubmain.go` runs the collector; the process stays at sign-in when the
launcher or any card is on, and registers the shortcut only when the launcher is enabled. `update.go` and `project.nsi`
keep working with that rule. Missing Rainmeter offers the existing winget install of `Rainmeter.Rainmeter`.
- [ ] Tests: autostart for the four on/off combinations; import validation. Commit.

### Task 6: Widgets page
`frontend/src/views/Widgets.tsx`, `lib/widgets.ts`, `lib/i18n.widgets.ts`, nav entry "Widgets": per card on/off, position,
scale, colour, title, rows, drives or folders (native folder picker), only-changed; Keep current positions; Export (warns
that it includes paths and names); Import with preview; notice when other skins are loaded.
- [ ] Tests in es and en, keyboard and axe. README section. Commit.

## Not verified by tests

The cards on screen, scaling, two monitors and wheel scrolling: check by hand with the owner.
