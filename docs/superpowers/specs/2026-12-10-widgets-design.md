# Desktop widgets (Rainmeter) in WinForge

Status: approved by the owner. Date: 2026-12-10.

## Intent

The owner keeps a set of Rainmeter cards on the desktop, drawn and fed by loose scripts. They want one tool: configure the
cards from WinForge, and export and import that configuration.

## Goals

- Turn cards on and off, place and size them, and choose what each one shows, from a Widgets page.
- Export the whole widget configuration to one file and import it on another PC.
- Nobody's data in this public repository: everything personal lives in local settings.

## Non-goals

Designing new card types, other widget engines, editing third-party skins, syncing between PCs.

## Approaches

1. WinForge edits settings that the existing scripts read. Least work; two tools remain and import needs the scripts. Rejected.
2. **Chosen:** WinForge draws the cards and collects their data itself. Rainmeter only displays them.
3. Approach 2 plus a free card editor. Much larger; possible later.

## Parts

- **Settings** `widgets.json` in the profiles folder: version, and per card: on, position (monitor, x, y), scale, accent colour,
  title, row count and the options of its source.
- **Renderer** (Go): every card has the same shape, a header, summary lines and a scrollable list. One renderer writes the
  skin files into `Documents\Rainmeter\Skins\WinForge\`.
- **Sources** (Go), one per card, each writing its data file:

| Card | Source | Options |
| --- | --- | --- |
| Disks | local drives | which drives, warning thresholds |
| Projects | git repositories | folders to scan, order, only with changes |
| GitHub | `gh` | owners or repositories to include or exclude, open pull requests |
| Reviews | `gh` | owners to include or exclude |
| CI runners | `docker`, `gh` | container name filter, row click mode, automatic restart |
| Docker | `docker` | which summaries to show, row click mode, automatic restart |
| AI | Ollama, Claude transcript file dates | which of the two |
| System monitor | LibreHardwareMonitor local server | which sensors (last stage) |

- **Collector**: runs in the resident background process the launcher already uses, which then starts at sign-in when the
  launcher or any widget is on. Only enabled cards are collected.
- **Rainmeter control**: WinForge loads, unloads and moves cards with Rainmeter's command line. Cards stay draggable;
  "Keep current positions" reads them back.

## Import and export

Export writes the settings as one JSON file. It never holds tokens: GitHub access stays in `gh`. It does hold folder paths and
repository names, and the export dialog says so. Import validates the file, shows what will change, and keeps a copy of the
previous settings. Folders that do not exist on this PC are reported and skipped.

## Safety

Titles from GitHub and values from an imported file end up in skin files, where Rainmeter can run commands. They are stripped
of Rainmeter syntax. Default clicks open `https` links to the source's site, existing local folders, or Docker Desktop.

## Container controls

The Docker and CI runners cards can open their usual targets, stop a container, or restart it once. Open is the default.
A second click within four seconds confirms a container action. In either action mode, confirming a stopped row starts it.
Automatic restart is off by default. When enabled, WinForge retries exited, dead, or unhealthy containers up to three
times until they are seen running and healthy. The CI runners card applies its name filter. A container stopped from a
card stays on hold until it is started or restarted from a card, or WinForge exits.

On confirmation the skin writes only the selected mode, section, and row index to `action.txt` in its own folder.
WinForge consumes the request, checks the current settings, and resolves and validates the name against its last published
rows before calling Docker. Keeping the Docker command in WinForge prevents skin text and request files from supplying
arbitrary commands or container names.

## Existing cards

WinForge never edits skins it did not create. The Widgets page says when other skins are loaded, and the person turns them off
when they are happy with the new ones.

## Stages

Each stage is releasable.

1. Settings, renderer, Disks and Projects, Widgets page, Rainmeter control, import and export.
2. GitHub, Reviews, CI runners, Docker, AI.
3. System monitor.

## Missing pieces

Without Rainmeter the page offers to install it. A card whose tool (`gh`, `docker`, Ollama) is missing says so on the card.

## Verification

Go tests for settings, import validation, text stripping and the rendered files; sources tested with fake commands; frontend
tests in Spanish and English. By hand: the cards on screen with different scaling and two monitors.
