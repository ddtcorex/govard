# Govard

Go-based local development orchestrator for PHP and web projects (Magento, Laravel, Symfony, WordPress, etc.).

`CLAUDE.md` at the repo root is a symlink to `AGENTS.md`, so Claude Code follows the same rules as Codex CLI. Edit `AGENTS.md` only — never edit `CLAUDE.md` directly or replace the symlink with a copy.

## Quick Reference

| Command | Purpose |
|---------|---------|
| `make test` | Full test suite (lint + fmt + vet + tests) |
| `make build` | Build CLI for current platform |
| `make test-integration` | Integration tests (requires Docker) |

**Runtime:** Go 1.27.5+, Node.js 26 and pnpm (desktop frontend), Docker (for integration tests)

## Workflow: the 3-phase process is mandatory

Multi-step changes MUST follow the 3-phase process, in order: Brainstorm
(design kept under `docs/specs/` when this checkout is your workspace,
otherwise in the workspace you work from), Plan (`docs/plans/`, same rule),
then Execute with strict TDD. Neither artifact is ever committed here, since
both directories are gitignored; describe durable outcomes in the PR body
instead. When a multi-commit task completes, squash its per-task commits into
one commit before considering the work done.

## Repository Map

```
cmd/govard/main.go              # CLI entrypoint
cmd/govard-desktop/             # Desktop app (Wails v3)
desktop/frontend/               # Desktop frontend (Vite; legacy ES modules migrating to React + TypeScript islands)
internal/cmd/                   # Cobra commands
  bootstrap*.go                  # Bootstrap workflows
  config_*.go                    # Config management
  db*.go                         # Database commands
  deploy*.go                     # Deployment commands (deploy, plan/check, build, sandbox, rollback, unlock)
  doctor*.go                     # Diagnostics & fixes
  profile*.go                    # Profile detection/apply
  up*.go                         # Environment startup
internal/deploy/                 # Deployment engine (framework-neutral pipeline, recipes, SSH/rsync runners, sandbox)
internal/engine/                 # Core engine (framework-agnostic dispatch + registries)
  config*.go                     # Config structs, normalize, persist
  compose*.go                    # Docker compose generation
  blueprint*.go                  # Blueprint rendering
  profile*.go                    # Runtime profiles
  lockfile.go                    # Lock file management
  migrate.go                     # DDEV/Warden migration
  doctor*.go                     # Diagnostics
internal/frameworks/<name>/     # Per-framework definition, bootstrap, and blueprint assets
internal/blueprints/             # Shared blueprint templates (assets specific to one framework live in that framework's own package instead)
internal/conventions/            # Constants, conventions
internal/desktop/               # Desktop backend
internal/proxy/                 # Caddy/proxy TLS
internal/ui/                    # Terminal rendering
internal/updater/               # Self-update
internal/verify/                # 5-phase executable checklist — registry + runner + generate (govard verify)
docker/audit/                   # Lint image (glint) — Dockerfile + bin/glint + toolchains
internal/<pkg>/*_test.go        # Unit tests beside the package they exercise
internal/testutil/              # Shared test-only harness and helpers
tests/cli/                      # Cross-package CLI tests and repository guards
tests/integration/              # Integration test packages, shared harness, fixture projects
tests/testdata/                 # Framework snapshot fixtures
desktop/frontend/tests/         # Frontend Node tests (unit, preview, behaviour)
docs/                           # Documentation (VitePress)
```

## Build & Test

```bash
make test                       # lint + fmt-check + vet + all tests
make test-unit                  # unit tests only
make test-integration           # integration tests (requires Docker)
make build                      # build CLI for current platform

# Direct commands
go test $(go list ./... | grep -v '^govard/tests/integration')  # all unit tests
go test -tags integration ./tests/integration/...               # integration tests
go vet ./...                    # static analysis
gofmt -s -w .                   # format
```

- Full-suite runs from a bare `golang` container need the host-toolchain binaries first (`apt-get install -y rsync openssh-client`, or run where they exist); rsync-gated tests fail without them -- environmental, not code.

### Local binary for development testing

`make build` writes `bin/govard`, stamped by `git describe` (e.g.
`v1.72.0-5-gfd88cb4`; a `-dirty` suffix means uncommitted changes). `bin/` is
gitignored, so the binary itself is never committed. To exercise a change
before it is released:

```bash
make build                                        # from the branch you changed
./bin/govard <command>                            # explicit path, never a bare `govard`
install -m0755 bin/govard ~/.local/bin/govard     # only to test PATH consumers (plugin, skills)
```

- Always call the built binary **by path**. A bare `govard` resolves through
  `PATH`, which can hold several copies (user install, `/usr/local/bin`, a stale
  shim directory); a probe that silently ran an older one has already produced a
  bogus result.
- `~/.local/bin` precedes `/usr/local/bin`, so a user-level copy shadows the
  installed CLI without sudo. Confirm what is actually in effect with
  `which -a govard && govard version`.
- **Delete the binary when the testing is done**:
  `rm -f ~/.local/bin/govard bin/govard`. A leftover outlives the branch it came
  from — the next session then reads a version that matches no commit, and a
  shadowing copy keeps answering for the installed CLI. Rebuilding takes
  seconds, so never keep one "just in case".

## Code Standards

- Run `gofmt` after Go edits
- Keep code ASCII unless file already requires Unicode
- Prefer small pure helpers for parsing/formatting
- Do not swallow errors for critical flows (network, file, process)
- Never log secrets, tokens, private keys, or DB passwords
- `internal/conventions/` holds only constants used by ≥2 packages (or genuinely cross-cutting ones — admin/path/permission/network defaults). A constant read by exactly one framework package (DB credential defaults, tool binary paths, etc.) belongs in that framework's own package (`internal/frameworks/<name>/`), not in `conventions` — verify with `grep -rl "conventions\.<Name>"` before adding a new framework-specific constant there.
- This isolation applies beyond constants: `internal/engine`/`internal/cmd` must not branch on hardcoded framework names (`cfg.Framework == "magento2"`) — expose the behavior as a framework-registered capability instead (see `internal/engine/framework_capabilities.go`, `RegisterFrameworkCapabilities`) and let `internal/frameworks/<name>/` opt in at registration. `grep -rn '"magento2"\|"mageos"' internal/engine internal/cmd` before adding a new special case.

## Testing Conventions

- Keep tests hermetic: no real projects, containers, or machine-specific state
- Use neutral fixtures (e.g., `sample-project`), never a project-specific name from a developer machine
- Prefer mocks over live network in unit tests
- Isolate state via `GOVARD_HOME_DIR` (use `TestMain` where appropriate)
- Gate external service tests with explicit env checks

### Per-test time budget

`make test-unit` and `make test-integration` run under `scripts/testbudget`,
which fails the build when **one test** exceeds its budget in
`tests/test-time-budget.yml` (`7s` unit with **no** allowances, `30s`
integration with measured overrides) — measured against `-race` timings, since `make test-unit`
runs the detector. The check reads the `Elapsed` field `go test -json`
already reports, so it adds no wall time, and every run prints its ten slowest
tests — the fastest way to see where the clock is actually going.

- **A missing allowance is a failing test, not a warning.** An override without a
  `reason` is rejected at load time, and an override whose test no longer runs is
  reported as stale. An unexplained or orphaned allowance is how an allowlist rots
  into a list of tests nobody examined.
- **Prefer making the test fast over raising its budget.** The suite is ~84%
  sub-10ms, so a slow test is almost always structural, and the causes found so
  far were all worth fixing rather than budgeting for:
  - a **unit test reaching a real container** — `UnregisterSearchDomain` /
    `UnregisterRabbitMQDomain` default to `docker exec govard-proxy-caddy curl`,
    so an env-restart test was shelling into whatever the developer happened to
    be running. Stub every dependency `SetEnvDependenciesForTest` accepts.
  - **sleeping out a production interval** — a watcher test waited the real
    2s `PollInterval`; `internal/desktop/test_helpers.go` now exposes
    `SetOperationWatcherPollIntervalForTest`.
  - **a clock seam that was not a sleep seam** — moving `Now` past a grace
    period still left the test paying every `time.Sleep` in between. Where a
    production loop waits, expose the wait itself (see `TunnelDependenciesForTest.Sleep`).
  - Rebuilding fixtures per test is a *smaller* lever than it looks:
    `seedGitRepo` forks nine `git` processes but costs only ~23ms, ~0.9s across
    the suite. Measure before refactoring 40 call sites for that.
- **Slower machines:** `GOVARD_TEST_TIME_SCALE=2` multiplies every budget without
  editing the file, so a slow CI runner does not turn the gate into noise.
- **The unit suite runs under the race detector.** `make test-unit` passes
  `-race`, which is what surfaced two long-standing data races in
  `internal/deploy/stream.go` that nothing had caught. The cost is roughly 20%
  (56–60s → 65–72s), because the suite is bound by `ps`/`git`/`docker`/sleeps
  rather than by CPU-bound Go code, so the detector has little to instrument.
  Integration is deliberately left alone: it drives the real binary out of
  process, where the detector would only cover the test harness.
  - The detector inflates the **slowest** tests, not just the total, so the
    budget is derived from `-race` timings. The same two tests peak near 2.9s raw
    and 4.4s under the detector; a ceiling derived from the raw numbers left 13%
    headroom over a `-race` run and flaked.
  - A measurement of `runtime.MemStats.TotalAlloc` is **meaningless** under
    `-race`: the shadow memory turns a 2 MiB allocation into ~146 MiB.
    `TestSandboxSeedStreamsTheDumpWithoutBufferingIt` skips itself via the `race`
    build tag for exactly that reason and asserts normally everywhere else. A new
    allocation-ceiling test needs the same guard, or a measurement the detector
    does not corrupt.
  - `RaceDetectorEnabled` in `internal/testutil/race_on.go` /
    `internal/testutil/race_off.go` is a build tag because Go exposes no runtime
    API for the detector.
- Tests in `internal/deploy` start with `t.Parallel()` or carry a
  `// serial: <reason>` doc line; `TestEveryDeployTestDeclaresParallelism` fails
  when a top-level test has neither. `t.Setenv` and `testutil.Chdir` (now
  `t.Chdir`) panic in a parallel test, so tests touching process-global state
  (environment, working directory, umask, or a `*ForTest` seam) stay serial with
  the reason named. Other packages stay serial until treated the same way:
  parallelising them is not a matter of sprinkling `t.Parallel()` into tests
  that share process-global state.

- CI's race build cache: `fast_tests` restores `go-race-<os>-<go>-<go.sum hash>-`
  by prefix and saves a key ending in the commit SHA only on a push to `master`.
  A pull request therefore never writes the cache; its first run after a long
  gap from `master`, or one touching many packages, recompiles more and is
  slower. `tests/cli/ci_pipeline_speed_test.go` pins the key and the save rule.

- A test that drives a capability-gated command **out of process** (the
  integration suite runs the real binary) cannot use the in-process stubs: force
  the requirement with `GOVARD_TEST_SATISFIED_CAPABILITIES=<caps>` instead of
  letting the host decide. The network dial is the probe no command shim can
  satisfy, which is why `self-update` tests need it; name only the capability the
  test actually needs, and note that an empty value disables the override.
### Test layout

This is the confirmed layout; put every new test where this table says, and do not
reintroduce a root `package tests` or a `tests/<domain>` unit package.

| Test or helper | Where it goes | Package |
| :--- | :--- | :--- |
| Unit test of one package | `internal/<pkg>/*_test.go`, beside the code | `<pkg>_test` by default; `<pkg>` when it needs unexported code and creates no import cycle |
| Test-only access to unexported code from `<pkg>_test` | `internal/<pkg>/export_test.go` | `<pkg>`, so it never ships |
| `*ForTest` wrapper in a production file | only when a test in another directory, or production code, calls it | - |
| Cross-package CLI black-box test, repository contract guard | `tests/cli/` | `clitests` |
| Test that runs the real binary against Docker | `tests/integration/<domain>/`, shared `tests/integration/harness` | `//go:build integration` |
| Entrypoint wiring (init-time registration) | `tests/prodwiring/`, `tests/proddesktopwiring/` | their own |
| Shared test helper, `TestMain` harness | `internal/testutil/` (each test package calls `testutil.Main`) | imported by `_test.go` files and `tests/` only |
| Fixtures | the package's own `testdata/`; shared ones in `tests/testdata/` and `tests/fixtures/`, integration projects in `tests/integration/testdata/` | - |
| Frontend tests | `desktop/frontend/tests/`, paths through `desktop/frontend/tests/support/paths.mjs` | - |

The guards that fail when a rule is broken:

- `TestNoProductionFileImportsTestutil`: a non-test file imports `internal/testutil`.
- `TestNoForTestWrapperServesOnlyItsOwnPackage` (`tests/cli/fortest_guard_test.go`): an exported `*ForTest` in a production file that only its own directory's tests call. Move it, byte for byte with its doc comment, into that package's `export_test.go`; delete it when its last caller goes.
- `TestEveryDeployTestDeclaresParallelism`: an `internal/deploy` test without `t.Parallel()` or a `// serial: <reason>` line.

Verifying a move: `go build ./...` does not compile tests, and `go vet ./...` skips the `integration` tag, so a wrapper still called from `tests/integration` only breaks under `go vet -tags integration ./tests/integration/...`. Run both vets.

- A framework's test functions for a given subject live in the owning package: framework behaviour under `internal/frameworks/<name>/<subject>_<framework>_test.go` and bootstrap behaviour under `internal/engine/bootstrap/<subject>_<framework>_test.go` (e.g. `bootstrap_dagster_test.go`, `table_prefix_prestashop_test.go`) — never inside a shared/grab-bag file alongside other frameworks' tests. A test that genuinely compares/depends on ≥2 specific frameworks (priority ordering, package aliasing) stays in the framework-generic `internal/frameworks/<subject>_test.go`, written table-driven with framework names only in test data/`t.Run` labels, never in the Go function name.

**Test pattern for internal packages:**
```go
// internal/<pkg>/thing.go          production: func buildThing(...) {...}
// internal/<pkg>/export_test.go    package <pkg>: func BuildThingForTest(...) { return buildThing(...) }
// internal/<pkg>/thing_test.go     package <pkg>_test: <pkg>.BuildThingForTest(...)
// A same-package thing_test.go calls buildThing directly and needs no wrapper.
```

**`package main` tools (e.g. `go:generate` helpers under `internal/**/gen/`):** this pattern cannot apply directly — Go does not allow importing a `package main` from another package (`go test` fails with "is a program, not an importable package"). Putting `_test.go` files alongside a `main.go` and testing unexported functions in-package is the wrong fix; it violates the beside-the-package test convention above and has already shipped once by mistake. Instead, extract the testable logic into a small importable library package (e.g. `internal/frameworks/gen/generator/`) with exported functions, leave `main.go` as a thin wrapper that just calls into it, and test the library package from its own package directory.

## CLI Commands

`internal/cmd/root.go` owns root registration.

When adding/modifying commands:
1. Define in `internal/cmd/<area>.go`
2. Register with `rootCmd.AddCommand(...)`
3. Ensure flags are explicit, help text is actionable
4. Return errors with context (`fmt.Errorf("operation: %w", err)`)
5. Declare the runtime requirement (see below)
6. Record the name in the command name contract (see below)
7. Add tests beside the owning package, or in `tests/cli` when the test drives several packages through the CLI
8. Update docs for user-visible changes

### Runtime requirements — the capability contract

Every runnable command declares what it needs, and the root `PersistentPreRunE`
gate turns a missing requirement into exit `3` with a `CAPABILITY_MISSING`
envelope **before** the command does any work.

- Declare it with `Annotations: {runtime.AnnotationRequires: "<caps>"}`, where
  `<caps>` is a comma-separated subset of `none`, `docker`, `ssh`, `rsync`,
  `cloudflared`, `net`. A runnable command that declares nothing defaults to
  `docker`; `TestEveryRunnableCommandDeclaresRequirements` fails until it states
  a requirement, and the fix is the annotation — never an allowlist entry.
- Resolution walks up the parents and the **nearest annotation wins**. A group
  that declares `none` (e.g. `audit`, so the container-free integrity check runs
  on a host without Docker) makes its whole subtree `none`: a container-backed
  child re-declares the requirement on its own group.
- Never probe or gate inside `RunE`. The gate owns the message, the hint, and
  the exit code; an ad-hoc check leaks a raw runtime error and breaks the
  contract. The sanctioned exceptions are the commands whose Docker requirement
  depends on a parsed flag, which a static per-command annotation cannot know:
  `govard audit run` (the `--checks` value, through `requireContainerRuntime`),
  `govard sync` (`--db` and `--full` move the database through the local
  container, `--plan` and a files or media sync do not) and
  `govard deploy build` (`--runner container`). Each probes `runtime.CapDocker`
  through the shared `requireDocker` helper in its own preparation path and
  returns the same `*runtime.MissingError` — exit code and hint stay identical
  to the gate's. Everywhere else the fix is an annotation, never a probe.
- `runtime.AlwaysRunnable` exempts `help`, `completion`, `doctor`,
  `capabilities`, and `version` **by top-level command**. Their subcommands ride
  along (a host with no container runtime must still print `completion bash`),
  while a nested command that merely shares the name — `desktop doctor` — is a
  different command and keeps its own declaration.
- Exit codes are frozen: `0` ok, `1` execution, `2` usage, `3`
  `CAPABILITY_MISSING`, `4` configuration. With `--error-json` the failure is an
  envelope on stdout and no hint may be printed to it.
- `scripts/core-contract.sh` proves the contract in the `core_sans_docker` CI
  job (no docker binary, no socket): a new requirement-free command or a new
  representative gate belongs there too.

**Which commands must be Docker-free.** The Docker-free surface is supported, not
incidental: a command whose work does not need a running container declares its
real requirement — `none`, or `ssh`/`rsync`/`cloudflared`/`net` — instead of
inheriting `docker`. The bar, by kind of work:

- host discovery and diagnostics: `capabilities`, `doctor`, `version`, `help`,
  `completion`, `desktop doctor`;
- project configuration, the registry, and local caches: `config get|set`,
  `config profile`, `blueprint cache *`, `init`, `custom list`, `project list`,
  `project open`, `domain list`, `vscode setup`;
- static analysis of the checkout: `audit run --checks integrity` plus the
  host-side audit lifecycle (`status`, `result`, `diff`, `cleanup`);
- direct host or network work: `remote *` (SSH; `remote list` and
  `remote audit stats|tail` read only local state and need nothing), `sync`
  (rsync; `--db` and `--full` also need `docker`, `--plan` does not), `deploy`
  (SSH + rsync, with `deploy plan` and `deploy build` requirement-free and
  `deploy check` / `releases` / `status` / `unlock` SSH-only; `sandbox *`
  is the one exception — it creates the container that plays the target, then
  talks to it over SSH),
  `tunnel start` (`cloudflared`; `tunnel stop` and `tunnel status` only read the
  PID record and need `none`), `trust`, `self-update`.

Container orchestration keeps `docker`: `env`, `svc`, `db`, `shell`, `tool`,
`test`, `frontend`, `logs`, `ps`, `status`, `bootstrap`, `debug`,
`extensions`, `snapshot`, `upgrade`, launching `desktop`, `audit toolchain`, and
the container-backed audit checks. A command that regresses out of the free set
is a bug, and `docs/reference/docker-free.md` is the enforced list.

### Command names are a contract

Users write scripts and hooks against command names, so a name merged to
`master` is permanent. `internal/engine/command-names.txt` lists every
published name, aliases and argument-dispatched ones (`db import`) included.
Docker Compose pass-through (`env exec`) and users' own `custom` commands are
not part of it.

- **Rename:** keep the old name as a cobra alias. For an argument-dispatched
  name, keep the old string in the same `case`.
- **Move to another group:** keep a hidden command at the old path that calls
  the new one.
- **Add:** choose a lowercase kebab-case name, then record it with
  `GOVARD_UPDATE_COMMAND_NAMES=1 go test ./internal/cmd -run TestNewCommandNamesAreRecorded`.
  This only adds lines.
- **Remove:** only with the owner's explicit approval. Delete the line in the
  same commit and call it a breaking change in the PR body. Never delete a line
  to make a test pass.
- A group that reads its subcommand from arguments must be listed in
  `dispatchGroups` in `internal/cmd/hook_events.go`, or its names go unchecked
  and fire no hook events.
- A published name is also a hook event name (`engine.ValidHookEvent`), and the
  file is embedded so that the desktop app accepts it too.

| Guard in `internal/cmd/command_names_test.go` | Fails when |
| :--- | :--- |
| `TestPublishedCommandNamesKeepWorking` | a published name or alias no longer resolves |
| `TestNewCommandNamesAreRecorded` | a new name is not in the list |
| `TestCommandNamesAreLowercaseKebab` | a name uses another style |
| `TestEveryCommandHasItsOwnHookEvent` | two commands map to one hook event, such as `a b` and `a-b` |
| `TestCommandNameRules` | the rules above stop catching a rename, move or removal |

## Blueprint Versioning

`internal/engine/render.go`'s `BlueprintVersion` const forces existing projects to re-render (`govard env up`) by invalidating a stored content hash.

- Editing files under `internal/blueprints/files/**` (shared base.yml, generic nginx templates) or any `internal/frameworks/<name>/blueprint/**` (a framework's own compose fragment, nginx template, etc. — embedded via that package's `embed.go` and grafted into the merged `blueprints.FS` at init time) already busts that hash automatically via content fingerprinting — **no bump needed**.
- Bump `BlueprintVersion` only when Go rendering logic changes (`render.go`, `config_normalize.go`, `framework_config.go`, `profile.go`, etc.) in a way that changes rendered output *without* changing blueprint file bytes — those changes aren't hash-detected.
- When bumped, note it in `CHANGELOG.md` under a "Blueprint Lifecycle" bullet (see prior entries for wording).

## Version Truth

The git tag (`vX.Y.Z`) is the single source of truth for the release
version. Never commit a version literal for it. Allowed version-like
committed values, each with an owner:

- `go.mod` toolchain line — read by CI (`go-version-file`), `install.sh`
  (`govard_go_floor`), docs ("see `go.mod`").
- Dockerfile base-image defaults (`ARG GO_IMAGE`, stack `FROM`s) —
  deliberate pins for reproducible builds; bump by hand when needed.
- GitHub Action major pins — watched by Dependabot; merge its PRs.
  A ref that is valid via API can still break GitHub's startup fetch
  (zero-job runs; seen with docker/* and goreleaser/* refs). Any NEW
  third-party ref in a tag-only workflow (release.yml) must first run
  green in a throwaway branch probe workflow before merging — PR CI
  never executes tag-only files, so green checks prove nothing there.
- Release-time stamp scripts (`build-macos-pkg.sh`, npm-publish job) —
  they read the tag, they are not bumped.

Docs use `<version>` placeholders pointing at the releases page.
Quarterly drift audit (any hit outside the list above is a bug):

`grep -rEn '[0-9]+\.[0-9]+\.[0-9]+' --include='*.go' --include='*.md' --include='*.yml' --include='*.json' . | grep -v node_modules | grep -v CHANGELOG.md`

## Release Checklist

`CHANGELOG.md` changes belong only to the release commit below — never add/edit `CHANGELOG.md` on a feature branch, even for a Blueprint Version bump; describe the change in the PR body instead.

Update version in:
1. `CHANGELOG.md` (add new version section)

That is the only file. Binaries and metadata take the version from the
git tag at build/release time (`var Version` defaults to `dev`,
desktop/npm metadata defaults to `0.0.0-dev` and is stamped by release
scripts) — never commit a version literal for the release itself.

**Verification:** `make test && make build && ./bin/govard version`

Before tagging, run the CI workflow manually on the release commit and wait for it to be green; Release runs no tests. `maestro-guard verify` runs the same steps as `.maestro/guard.json` and must pass on the commit.

## Desktop App Development

The desktop app runs on Wails v3, and the authoritative page is
`docs/workflows/desktop-app.md` (Vietnamese: `docs/vi/workflows/desktop-app.md`).
Read that before touching `desktop/` or `internal/desktop/`; it owns the dev
loop, the bindings workflow, and the platform floor.

The three things that bite most often:

- **The frontend is generated partly.** `desktop/frontend/bindings/**` comes from
  `make bindings` (Go services are the source of truth) and is committed;
  `make bindings-check` fails when it is stale, and CI runs it. The generator
  needs `-f "-tags desktop"`; without the tag it reports zero services and still
  exits 0.
- **The frontend must be built before any desktop binary.** `make frontend`
  writes `desktop/frontend/dist`, which the binary embeds. A build that skips it
  ships the previous UI, silently.
- **Linux needs GTK 4 and WebKitGTK 6.0** (`libgtk-4-dev`, `libwebkitgtk-6.0-dev`
  to build; `libgtk-4-1`, `libwebkitgtk-6.0-4` at runtime): Ubuntu 24.04+,
  Debian 13+. Ubuntu 22.04, Debian 12 and every non-Linux platform install the
  CLI only, and macOS ships no desktop app until the cgo build returns.

```bash
make frontend                      # Vite build into desktop/frontend/dist
go run ./cmd/govard desktop --dev  # Vite HMR on :5173 plus a Go rebuild
```

Everything the frontend calls goes through `desktop/frontend/services/bridge.js`
(a route table onto the generated bindings) and every event subscription through
`desktop/frontend/services/events.js`; two Go tests fail if another module
touches the runtime or the bindings, and a third fails if a route no longer
matches the generated bindings.

## Project-Specific Notes

- CI tracks `main`, `master`, `develop`; default is `master`
- `GOVARD_CI` switches the fast CI jobs: `off` skips them on push and non-fork pull requests, `fast` runs them (the default), `full` adds Integration Tests, Release Snapshot and frontend behaviour. Forks, Dependabot, nightly and manual runs always run at least `fast`. `.maestro/guard.json` holds the verification steps; `maestro-guard verify` records a pass keyed by the tree.
- Release tags: `vX.Y.Z`; beta releases use `vX.Y.Z-beta.N` (e.g. `v1.60.0-beta.1`), tagged directly from HEAD — skip the Release Checklist's version-bump/CHANGELOG steps for a beta cut. `.goreleaser.yml`'s `prerelease: auto` marks the resulting GitHub Release as a prerelease automatically, so it's excluded from `GET /releases/latest` and won't reach stable-channel users; opt in via `govard self-update --channel beta`.
- Integration tests require built binary (`bin/govard-test`) and Docker
- When uncertain, prefer compatibility over broad refactors

## Documentation

Update `README.md` for: installation, upgrade flow, command/flag changes, release consumption

Update `docs/*.md` for: command names/aliases/flags, config behavior, remote/sync/db workflows, framework support, desktop behavior. `docs/**/*.md` auto-syncs to the GitHub Wiki on every push to `master` (`.github/workflows/sync-wiki.yml`) — no separate wiki edit needed.

Deployment documentation lives in two pages, and a user-visible deploy change
belongs in **both**: `docs/workflows/deployment.md` is the engine reference (the
pipeline, build modes, publish strategies, rollback, the sandbox), while
`docs/workflows/deploy-case-studies.md` is the project-facing half — a worked
configuration per project shape (Luma, Hyvä, several themes and store views,
developer versus production mode, a symlinked versus a real webroot), the sandbox
command that rehearses it, and the messages a failed run produces. A new recipe
setting belongs in the case-studies reference table; a new flag or task belongs in
the engine page. Each has a `docs/vi/workflows/` counterpart and a sidebar entry in
`docs/.vitepress/config.ts`.

**Treat stale docs as incomplete work.**

The Docker-free command list in `docs/reference/docker-free.md` is checked
against the shipped binary by `tests/integration/deploy/docker_free_docs_test.go`: a
command added, removed, or re-gated fails CI until that page matches, and the
page must stay reachable (sidebar entry, link from README/installation/CLI
reference, VI counterpart).

## Git Workflow

- Always start a new feature branch for each work session — never commit directly to `master`/`develop`.
- Commit messages follow the workspace **Commit Message Format** (root `AGENTS.md` § Git Rules): Conventional Commits — `feat(govard): ...`, `fix(engine): ...` — English, imperative mood, subject ≤ 72 chars; one logical change per commit; never commit with red tests (`make test`).
- When development on a feature branch is complete (tests passing, ready for review), proactively create a GitHub issue with full details (problem/motivation, scope, what changed) and a GitHub PR with full details (summary, rationale, test plan) that links back to that issue (e.g. `Closes #<issue>` in the PR body) — don't wait to be asked.
- After every squash/force-push to an existing PR branch, re-read the PR description and linked issue (`gh pr view`, `gh issue view`) and update them if the shipped diff no longer matches — a squash easily leaves stale Summary/Validation bullets behind.
- When the base branch moves, rebase locally (`git fetch origin && git rebase origin/master`) and force-push your branch; do not use GitHub's Update branch button, which creates a merge commit whose tree has not passed local verification.

## Workflow Preferences

- Design records and plans stay out of git: `docs/specs/` and `docs/plans/` are gitignored. When this checkout is your workspace, write them there; when you work from a coordination workspace, write them there. Never `git add` them either way, and write nowhere else in this repository.
- When a task executed as a multi-commit implementation is complete, proactively squash all commits made for that task into a single commit before considering the work done. Don't leave the per-step/per-task commit history in place unless the user asks to keep it granular.

## Pre-Completion Checklist

1. Full `make test` passes (lint + fmt + vet + unit + integration) — not just `go test` on the changed package. A failure found here is presumed in scope for this branch until proven otherwise (e.g. also reproducible fresh on `master`) — don't dismiss it as "unrelated."
2. `gofmt -s -l .` shows no drift on changed files
3. Command help/flags still coherent
4. `README.md` and relevant `docs/*.md` updated for user-visible changes
5. `git status` reviewed for unintended file changes
- **Always request approval before merge or release:** never merge a PR/MR or publish a release (`git tag`/`pnpm publish`/`gh release`) without an explicit human approval — request review (`gh pr ready` / `gh pr request-review` / ask in chat) and wait for `APPROVED`.
