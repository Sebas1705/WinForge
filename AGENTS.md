# AGENTS.md - WinForge

Windows app that installs apps and developer toolchains from a curated winget catalog, using profiles and vetted recipes.
Stack: Go (module `github.com/Sebas1705/WinForge`, go 1.26.5) + Wails v2.13.0 + React 19/TypeScript/Vite. Public repo, MIT.
Facts below come from `origin/main` (14d492e). A local checkout may be older: check `git status` and the branch first.

## Layout
- Root `*.go` (`app.go`, `main.go`, `*bind.go`): the Wails desktop app and its bindings.
- `cmd/`: `winforge-cli` (headless), `winforge-mcp` (MCP server), `winforge-verify`, `-import`, `-icons`, `-eol` (maintenance).
- `internal/`: logic, one package per concern. `catalogdata/`: embedded YAML (apps, profiles, recipes). `catalog.lock.json`: verifier output.
- `frontend/src/`: `views/`, `components/`, `lib/` (i18n in `i18n*.ts`), `test/`. `frontend/wailsjs/`: generated bindings, do not hand-edit.
- `build/windows/`: icon, manifest, NSIS installer. Docs: `README.md`, `docs/` (`adr/`, `mcp.md`), `SECURITY.md`.

## Build, lint, test (CI: Go 1.26, Node 22)
Not run while writing this file. `main.go` embeds `frontend/dist`, so build the frontend before any root Go command.
```bash
cd frontend && npm ci && npm test && npm run build && cd ..   # tests: vitest; build: tsc && vite build
test -z "$(gofmt -l .)"      # bash
go vet ./...
go build ./...
go test ./...
```
- Linux CI also runs `go vet ./internal/... ./cmd/...` and `go test ./internal/... ./cmd/winforge-mcp/... ./catalogdata/...`.
- App: `wails dev` (browser at http://localhost:34115), `wails build -nsis` (needs NSIS).
- Catalog changes: `go run ./cmd/winforge-verify -lock catalog.lock.json` (network; rewrites the lock file; review the diff).
- There is no separate frontend lint script.

## Conventions
- Code, comments, docs, commits and PRs in English. UI text must exist in both Spanish and English.
- Commit subjects are short imperative sentences; merged PRs carry `(#N)`. Use the configured git identity, with no `Co-Authored-By` or other trailers.
- LF line endings (`.gitattributes`). Add tests with each change.
- Trust model: profiles are data only, never scripts. Scripts exist only in `catalogdata/recipes/*.yml` (reviewed in PRs) and in
  user-approved local recipes (ids `local-*`, see `docs/adr/0001-local-recipes.md`). Do not weaken hash, publisher or path checks.
- Add catalog apps with `winforge-import` from `tools/catalog-lists/` (see README, "Growing the catalog"); do not type metadata from memory.
- An accepted ADR is never rewritten; add a new one that supersedes it.

## Do not
- Do not change this PC while testing. No `winforge-cli apply`, no running recipes, repairs, cleanup or uninstall flows, no
  running a built app or installer and clicking actions, no `winforge-mcp --mode full`, no `choco`/`winget`/NSIS installs.
  Use unit tests and the mocked frontend API. If a tool is missing, report it instead of installing it.
- Do not set `WINFORGE_LIVE=1` or use `-tags live` unless asked: those tests read the real PC.
- Do not create or push tags. Pushing `v*` runs `release.yml` and publishes a release that the in-app updater offers to users
  (a `-rc`/`-beta` suffix makes it a pre-release). Do not publish or edit releases.
- Do not push, open or merge PRs unless the owner asks. Never force-push `main`, never use `--no-verify`.
- Do not bump `productVersion` in `wails.json` by hand: the release workflow stamps it from the tag.
- Do not commit secrets, tokens or `.env` files. `GITHUB_TOKEN` is only an environment variable for catalog tools.
- Do not commit build output (`build/bin`, `frontend/dist`, `node_modules`, `*.exe`).

## Owner only
Merging PRs, tagging and releasing, GitHub repository settings, and any code signing (releases are currently unsigned).
