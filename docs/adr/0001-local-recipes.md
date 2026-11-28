# 0001. Local recipes, approved by the hash of the exact file

- Status: accepted
- Date: 2026-11-29
- Area: trust model, profiles, `winforge-cli`

## Context

- Profiles are data only: they name catalog app ids and recipe ids and can never carry a script (README, *Trust model*).
- Recipes exist only inside the embedded catalog, reviewed in pull requests of a public repository.
- That leaves out the setup that is one person's own: their scheduled tasks, dashboard files, hotkeys and Start menu
  groups. They are code, so a profile cannot hold them, and they are not generic, so the catalog cannot hold them.
  A person who wants "one profile rebuilds my whole PC" has to run a separate script by hand next to WinForge.
- `winforge-cli` resolved profile ids against the built-in catalog only, so even the app part of such a profile could not
  be applied headlessly.

## Decision

- A person may keep **local recipes**: one YAML file per recipe, in the same format as a catalog recipe, in
  `%APPDATA%\WinForge\recipes`. Their ids start with `local-`; the catalog refuses that prefix, so a local recipe never
  shadows a vetted one.
- A local recipe **never runs on its own**. `winforge-cli recipes` lists them with the SHA-256 of the exact file;
  `recipes show <id>` prints the script; `recipes approve <id> <sha256>` records that hash in `approved.json`.
  The approval names the hash, not the file: changing one byte makes the recipe `changed` and it is left out again until it
  is read and approved again. A wrong or outdated hash is refused.
- Approved recipes join the catalog when a program starts (`winforge-cli`, the desktop app, `winforge-mcp`). Everything else
  about them is a catalog recipe: the same plan, run window, retry, `check`, `after` and admin handling.
- Profiles are unchanged: they only name ids. A profile from somebody else can name `local-x`, but it cannot bring `x`'s code,
  so it runs only if the owner of this PC approved a file with that id. Without the approval the recipe is dropped and the
  CLI says so.
- `winforge-cli plan|apply|script|configure` accept `--file <profile.json>` and the id of a profile made in the app, in
  addition to catalog profile ids (a catalog id always wins over a stored one).
- Recipes are also read from the `recipes` folder inside the profiles folder the person chose (for example one in Google
  Drive or OneDrive), so one synced folder can carry profile and recipes to every PC. **Approvals never sync**: they are
  kept in `%APPDATA%\WinForge\recipes\approved.json` on each PC, and an `approved.json` inside the synced folder is ignored.
  A folder that is writable by a sync service is therefore never trusted by itself. The same id in two folders makes both unusable.
- `winforge-cli` finds profiles in that chosen folder too, not only in the default one.
- A file must hold exactly one recipe, be a regular file (links are not followed), be at most 256 KB, and have a unique id
  among the files. A damaged `approved.json` is an error and approves nothing.

## Consequences

- Benefits: one profile can rebuild apps and the personal setup; the code that runs on a PC is code its owner read, pinned by
  hash; nothing about imported profiles or the catalog gets weaker.
- Costs: approval is per PC and per exact file, so editing a recipe means approving it again (deliberate). A recipe that only
  starts a script elsewhere (for example in a cloned repository) pins only the stub, not what the stub calls. A recipe that
  runs files from a synced folder should therefore carry the hash of those files and check it on a private copy before running
  (the windows-setup exporter does: it hashes the whole `setup` tree into every recipe).
- Not covered: the desktop app has no screen for approving yet (use the CLI); it reads approvals when it starts.
- Checked by: `internal/localrecipes` tests (no use before approval, stale after a change, bad hashes, bad files, duplicate
  ids, damaged `approved.json`), the catalog test that reserves the prefix, and `cmd/winforge-cli` tests (a plan never
  contains an unapproved or changed recipe).

## Alternatives considered

- **Recipes inside profile files.** Rejected: a shared profile would carry code, which the trust model forbids.
- **Approve by id only.** Rejected: an edited file would keep running without being read again.
- **A recipe type that downloads and runs a script from a URL.** Rejected: the code is not on the PC when it is approved,
  and the hash would have to cover bytes WinForge cannot see.
- **Putting personal recipes in the public catalog.** Rejected: they name one person's paths and tasks, and the catalog is
  reviewed as generic.
