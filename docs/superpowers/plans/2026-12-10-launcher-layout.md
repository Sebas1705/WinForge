# Launcher Window Layout Settings Implementation Plan

> **For agentic workers:** implemented by Codex and reviewed by the planning session (superpowers:executing-plans).

**Goal:** five layout settings for the launcher window. **Spec:** `docs/superpowers/specs/2026-12-10-launcher-layout-design.md`
(its table is binding). **Global constraints:** UI text in es and en; defaults look exactly like today; no test reads the real PC.

## Review Focus

Old `config.json` without layout; out-of-range or unknown values; a size larger than the work area; changing the profiles
folder keeps the layout; saving the layout keeps the other hub settings.

### Task 1: Settings and window size
`appconfig.HubSettings.Layout` = `LayoutSettings{Window, Icons string; Columns int; HideNames, HideFooter bool}` (json
`window`, `icons`, `columns`, `hideNames`, `hideFooter`; zero value = defaults; `Window`/`Icons`: `""|small|medium|large`).
`func (LayoutSettings) Normalized() LayoutSettings`; `func WindowSize(string) (w, h int)`; `func FitSize(w, h, maxW, maxH int) (int, int)`.
Binding `HubSetLayout(LayoutSettings) error` (through `UpdateHub`); `HubSettings()` returns the layout. On each show the
window is resized (fitted to the cursor monitor's work area) before it is centred.
- [ ] Tests: old file loads; invalid values normalise; fit clamps; other hub fields survive. Commit.

### Task 2: Launcher and settings UI
`views/hub/Launcher.tsx` and `hub.css` apply icon size, columns (never a horizontal scroll), names off (name stays as `title`
and accessible name) and footer off. `views/LauncherSetup.tsx` gets a "Window" section that saves on change.
- [ ] Tests per setting in es and en, no axe violations. Commit.

### Task 3: Sharp large icons
`internal/hub/icons_windows.go` extracts 48 px; the icon cache file name changes so old 32 px files are not reused.
- [ ] Build on Windows and Linux vet. Commit.
