# Copy of this PC: one file that rebuilds it

Status: draft, waiting for the owner's approval.

## Intent

After reinstalling Windows, or on another PC, WinForge puts everything back from one file, and says plainly what it
cannot put back. Today the pieces exist but are apart: profiles (catalog apps, widgets), the settings backup (a closed
list of settings files, chosen folders), local recipes, and scripts outside WinForge for the rest.

## Goals

- One button makes the copy; one wizard restores it.
- Nothing is silently left out: both ends show what is covered, what is left to do by hand and why.
- Restoring can stop (restart, error, closed window) and carry on where it was.

## Non-goals and anti-goals

- No passwords, tokens, browser profiles or SSH keys. The wizard lists where to sign in again.
- No game files: games are listed so their store can reinstall them.
- No disk image, no registry dump, no scanning of the PC for unknown settings files.
- Anti-goal: a copy that looks complete and is not.
- Automatic weekly copies are a later step; the format must not stand in their way.

## Approaches

| | What | For | Against |
| --- | --- | --- | --- |
| A. One copy (chosen) | The settings backup also carries everything else; a wizard restores it | One file, reuses what exists | Only as fresh as the last time it was made |
| B. Automatic copy in a synced folder | A, renewed on a schedule | Survives a dead disk without remembering | Scheduling, failure notices, rotation |
| C. Complete the profile only | Recipes and outside apps in the profile | Smallest | Settings and environment stay manual |

The owner chose A, built so that B can be added.

## The file

The existing backup zip (`internal/settings`), same format number, with new optional entries listed in `Sums`. An older
WinForge restores what it knows and ignores the rest.

| Entry | Holds |
| --- | --- |
| `profile.json` (exists) | catalog apps, now also recipe ids and widget settings |
| `sets/`, `folders/` (exist) | settings files and chosen folders |
| `recipes/*.yml` | the person's local recipe files, never `approved.json` |
| `winforge/` | WinForge's own settings and the person's profiles |
| `inventory.json` | what is below |

`inventory.json`: winget packages that are not in the catalog; installed programs winget does not know (names only);
games per store (names and store ids); user environment variables; Windows optional features; global npm packages; Go
tools with their module versions; Ollama model names; git repositories under a chosen root (path, remote without
credentials, branch, and whether they hold work that exists nowhere else).

Rules for capture:

- A variable whose name or value looks like a secret keeps its name and loses its value.
- Recipes ticked by default: those in the person's latest PC profile and those whose `check` says they are in place. The
  person confirms the list.
- A source that cannot be read (tool missing, Ollama stopped) is reported, never dropped in silence.
- Repositories with uncommitted, stashed or unpushed work are named before the copy is saved. A repository with no
  remote can be added as a git bundle.
- Settings sets gain SoundSwitch and TranslucentTB, after checking their files hold no secret.
- The zip is not encrypted; the dialog says so.

## Restoring

A wizard, one step at a time, each with a preview, a tick per item, a result and "skip":

1. Apps from the catalog (the existing plan and run window).
2. Apps outside the catalog: winget source only, exact id, marked "not checked by the catalog", unticked until chosen
   (there is a button for all).
3. Local recipes: each script is shown and approved on this PC, as ADR 0001 requires. The app gains the approval screen
   it lacks. Then recipes run.
4. App settings and folders (the existing restore).
5. WinForge settings, profiles and widgets.
6. Environment: variables are added, `PATH` entries are merged and nothing is overwritten without being shown.
7. Windows features (one administrator prompt).
8. npm, Go and Ollama items.
9. Repositories, cloned under a chosen folder; never over an existing one.
10. What is left by hand: sign-ins, other programs, games, anything that failed.

Progress is kept in `%APPDATA%\WinForge\restore.json`, naming the file by its SHA-256. After step 1 the wizard re-reads
`PATH`, so new tools are found without signing out.

## Trust

A copy may come from someone else. Nothing in it runs without being shown. Names and ids that reach a command are
matched against a strict pattern and passed as arguments, never through a shell. Recipes need approval by hash. Paths
are kept inside their roots, as the settings restore already does. Repository remotes must be `https` or `ssh`.

## Delivery

1. Capture, with the coverage report. Useful alone: the data is safe even before the wizard exists.
2. The wizard.
3. Later: the scheduled copy (B).

## Testing

Collectors and restore steps take their commands and folders as inputs, so tests use fakes. Round trip: capture a fake
PC, restore into an empty fake one, compare. Hostile archives are tested and fuzzed. A real restore is tried in Windows
Sandbox before release; what the sandbox cannot do (drivers, features needing a restart, store apps) is reported as
untried.

## Left to the builder

Screen layout within the app's current style, package layout, and the exact patterns, each covered by a test.
