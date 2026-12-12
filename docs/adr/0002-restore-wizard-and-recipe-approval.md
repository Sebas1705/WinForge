# 0002. The restore wizard approves a recipe by the hash of the text it showed

- Status: accepted
- Date: 2026-12-12
- Area: trust model, restore, local recipes
- Supersedes: the consequence "the desktop app has no screen for approving yet" of [0001](0001-local-recipes.md)

## Context

- ADR 0001 lets a person keep local recipes and approve each exact file by its SHA-256, but only `winforge-cli recipes approve`
  could record an approval. The desktop app only read approvals when it started.
- A copy of a PC (`internal/pccopy`) carries the local recipes so a new PC can get them back, and the restore wizard
  (`internal/restore`) is where a person meets them again. Without an approval screen the wizard would either run unread code
  or send the person to the command line in the middle of a restore.

## Decision

- Step 3 of the restore wizard shows each local recipe's **whole script as text**. Only the button "Approve and add" writes it:
  the wizard writes the file into the recipes folder and records the SHA-256 of **the bytes it displayed**, taken from the verified
  copy, not from a file read again later. If the copy is swapped meanwhile, the private verified copy is still what is applied.
- Recipes are never ticked by default and never run from a tick: approving is a separate click per recipe. Approved recipes then
  run through the usual install window, which keeps plan, progress, retry and administrator handling.
- **Approvals still never travel with a copy.** `approved.json` is refused as an entry of a copy, on creation and on opening, and
  a recipe that already exists on this PC with other content is reported, not replaced.
- Everything else in the wizard follows the same rule: nothing code-bearing is ticked by default (shell profiles, scripts,
  PATH changes, models), values are validated by strict patterns before they reach a command, tools are found in known install
  folders and never through `PATH`, and every outcome is saved before the next item starts.

## Consequences

- Benefits: a new PC can regain personal setup without the command line, and the person reads what they approve.
- Costs: a person with many recipes clicks once per recipe (deliberate). Approval pins only the stub of a recipe that starts a
  script elsewhere, as in ADR 0001.
- Checked by: `internal/restore` tests (a recipe is written and approved only on the explicit call, a hostile script is shown as
  text, an `approved.json` entry is refused, a changed file is not approved), the front-end test that renders a script containing
  markup as text, and the round-trip, hostile-copy, fuzz and interruption tests.
- Not covered: running the wizard on a real clean PC. `docs/restore-trial.md` describes the Windows Sandbox trial, which is
  done by hand.

## Alternatives considered

- **Approve everything the copy carries in one click.** Rejected: it turns a copy someone edited into code that runs.
- **Keep approving from the CLI only.** Rejected: it breaks the wizard's single flow and was the gap ADR 0001 named.
- **Carry the approvals in the copy.** Rejected: a copy that can approve itself is the one thing the trust model forbids.
