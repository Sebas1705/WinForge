# Copy of this PC: preferences, startup, Android and scheduled tasks

Status: draft, waiting for the owner's approval.
Extends [2026-12-10-pc-copy-design.md](2026-12-10-pc-copy-design.md).

## Intent

A copy and its restore still leave four things to redo by hand: a handful of Windows preferences, which programs start
with Windows, the Android SDK and its emulators, and the person's own scheduled tasks.

## Goals

- Each of the four is captured, previewed and restored item by item, like the rest of the copy.
- What is left out is named, at capture and at restore.

## Non-goals and anti-goals

- No registry export, no export of every task, no search for unknown settings.
- Not carried: night light (an opaque binary value), wallpaper, accent colour, power plan, hibernation, default apps.
- No emulator data, snapshots or SDK files, and no accepting of licences on the person's behalf.
- Anti-goal: restoring something that runs code without showing it.

## Approaches

| | What | For | Against |
| --- | --- | --- | --- |
| A. Closed lists (chosen) | WinForge knows exactly what it keeps of each thing | Predictable, portable, reviewable | What is not listed is not copied |
| B. Raw export | Registry keys and every task's XML | Little work, catches more | Carries junk and this-PC data; against the existing non-goals |
| C. Local recipes only | The person scripts each thing | Almost no new code | Kept by hand, helps nobody else |

## In the copy

New optional entries, listed in `Sums`. An older WinForge ignores them.

| Entry | Holds |
| --- | --- |
| `inventory.json` | new lists: `preferences`, `startup`, `android` |
| `tasks/*.xml` | one file per copied scheduled task |

## 1. Preferences

A fixed list in code; each entry names its `HKCU` key, value, type and allowed values.

| Preference | Key below `HKCU` | Values |
| --- | --- | --- |
| App theme, system theme, transparency | `...\CurrentVersion\Themes\Personalize` | `AppsUseLightTheme`, `SystemUsesLightTheme`, `EnableTransparency`: 0, 1 |
| Show file extensions, hidden files | `...\Explorer\Advanced` | `HideFileExt`: 0, 1; `Hidden`: 1, 2 |
| Taskbar alignment, widgets and task view buttons | `...\Explorer\Advanced` | `TaskbarAl`, `TaskbarDa`, `ShowTaskViewButton`: 0, 1 |
| File Explorer opens on | `...\Explorer\Advanced` | `LaunchTo`: 1, 2 |
| Taskbar search | `...\CurrentVersion\Search` | `SearchboxTaskbarMode`: 0 to 3 |
| Clipboard history | `Software\Microsoft\Clipboard` | `EnableClipboardHistory`: 0, 1 |
| Mouse | `Control Panel\Mouse` | `MouseSpeed`, `MouseThreshold1`, `MouseThreshold2`, `MouseSensitivity`: digit strings |
| Keyboard repeat | `Control Panel\Keyboard` | `KeyboardDelay`: 0 to 3; `KeyboardSpeed`: 0 to 31 |

- A value that is absent is not captured, and restore never deletes one.
- A captured value of the wrong type or out of range is rejected, not written.
- Ticked unless this PC already matches. The previous value is shown and kept in the restore state.
- Windows protects some values (`TaskbarDa` on recent builds). A refused write is reported as failed, not worked around.
- Changes show after signing out; the wizard says so and restarts nothing.

## 2. Programs that start with Windows

- Captured: origin, name and whether it is enabled, as the startup page lists them. No command lines.
- Restore only switches an entry that already exists here under the same origin and name. It never creates one.
- An entry that is not there yet stays listed as waiting for its program. One that needs administrator rights says so.

## 3. Android

- Captured: the ids of the installed SDK packages, and for each emulator its name, system image and a closed set of
  `config.ini` keys (device, memory, screen size and density, data partition size).
- Restore installs the chosen packages with the SDK's own manager, then creates each emulator that does not exist.
- Entries are blocked, with the reason, while there is no command-line tools package, no Java, or a licence the person has
  not accepted.
- Ids and emulator names are matched against a strict pattern. Arguments never pass through `cmd.exe` unquoted: package
  ids contain `;`.

## 4. Scheduled tasks

- Copied: tasks outside `\Microsoft\` that run as the signed-in user and whose author is empty or that same user. Every
  other task is named in the review as not copied.
- A task whose text looks like it holds a secret is named so that it can be left out, as for recipes.
- WinForge does not follow a task to its scripts. The review names the files the tasks run that are not otherwise in the
  copy, so that their folder can be added.
- Restore shows each task's command, triggers, run level and full XML. Nothing is ticked; each is approved on its own, by
  the hash of the text shown, as in [ADR 0002](../../adr/0002-restore-wizard-and-recipe-approval.md).
- The old user's name and SID are replaced by those of the signed-in user; no other text changes.
- Blocked while the program or script it runs is missing. A task with the same name is never overwritten. "Highest
  privileges" needs an elevated run and says so.
- Building this part adds an ADR: it is a new way for a copy to run code.

## Wizard order

`apps, packages, recipes, settings, winforge, env, features, preferences, tools, android, repos, tasks, startup, manual`.
Tasks and startup come late because they need the programs and folders to be there.

## Constraints

Those of the first design: preview before any write, every outcome saved before the next item, tools found in known
install folders, nothing secret in the copy on purpose, English and Spanish texts.

## Delivery

Four pull requests, each with capture and restore, useful alone: preferences, startup, Android, scheduled tasks.

## Testing

Fakes for the registry, the startup entries, the SDK tools and the task scheduler; no test writes the real ones. Hostile
entries (wrong types, out of range values, odd ids, XML that names another account) are tested. The restore is tried in
Windows Sandbox; Android emulators cannot run there and are reported as untried.

## Left to the builder

Package layout, screen layout within the current style, and the exact patterns, each covered by a test.
