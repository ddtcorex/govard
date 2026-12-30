# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.85.0] - 2026-12-31

### Before you upgrade

- **Laravel media** syncs from `storage/app/public`. A project that keeps its
  media in `public/media` runs `govard config set media_path public/media`.
- **Hooks run for every command.** Any `govard` command run in a project
  directory now runs that project's hooks, so check a freshly cloned
  repository with `govard hooks list` first. A `pre_up.sh` left by an earlier
  `extensions init` starts running.
- **Hook lists add up.** A `hooks` list in a profile, local or `GOVARD_ENV`
  file adds to the earlier list instead of replacing it. Drop a named step with
  `disabled: true`.
- **`govard restart`** also runs the `pre_up` and `post_up` hooks.
- **PHP versions:** a project on an affected framework version that does not
  set `stack.php_version` moves to the new PHP on its next `env up` (see
  Changed).
- **Snapshots:** pulling or pushing a snapshot replaces one with the same name
  at the destination as a whole.
- **`govard sandbox down --volumes`** no longer removes the local environment's
  volumes. Use `govard env down -v` for that.
- **Desktop Tools tab:** PHP and Composer tools run inside the project
  container, so the environment has to be running.

### Added

- Every command has a `pre_` and a `post_` hook event. A script named after the
  event in `.govard/hooks/` or `~/.govard/hooks/` runs without being declared,
  and `govard hooks add` creates one (#783, #787).
- Hook steps can run inside a project container and take `service`, `user`,
  `optional` and `disabled`. `~/.govard/hooks.yml` holds hooks for every
  project, `govard hooks list` shows what will run, and `--skip-hooks` or
  `GOVARD_SKIP_HOOKS=1` skips them (#781).
- Custom commands also run at root level, as `govard <name>`, from any
  subdirectory of the project, with their description in help and shell
  completion. Built-in names always win (#785).
- `frontend.mode` and `frontend.theme_dirs` in `.govard.yml` choose the Magento
  frontend setup and its themes (#723).
- `media_path` sets the media directory of any framework for sync, bootstrap
  and snapshots (#766).
- Desktop: syncs are listed in Operations and can be cancelled, failed ones can
  be retried, and the status bar shows the running operation on every tab
  (#757, #759).

### Changed

- Govard builds with Go 1.27.5, which fixes four standard library
  vulnerabilities that Govard's code reaches (#735).
- Framework version profiles follow each framework's own requirements. Drupal
  12 and Drupal without a version use PHP 8.5; Laravel 9, Drupal 9 and
  WordPress 6.0 to 6.2 use PHP 8.1; older Shopware and CakePHP versions move to
  PHP 8.3 or 7.4; PrestaShop is set per version. Fresh installs pin the
  requested major version, and Laravel without a version installs 13 (#741).
- MariaDB, MySQL, Redis, Valkey, RabbitMQ and Varnish run from the official
  images. OpenSearch and Elasticsearch move to the latest patch of each minor
  version, and Magento on PHP 8.3 gets a current or a legacy image depending on
  its version (#737).
- The PHP images build GD with WebP support (except PHP 5.6) and check changed
  files on every request (#724).
- Luma `frontend start` deploys the LESS themes first, and frontend containers
  run as the host user (#723).
- Desktop: a new layout, readable contrast in both themes, a confirmation
  before Stop All and before an import, and masked secret values. The smallest
  window is 1200x640 (#755, #759).
- Desktop moves to Wails 3.2.0. On Linux the tray menu follows the projects,
  and a left click opens it (#751, #775).

### Fixed

- `govard sandbox down --volumes` deleted the local environment's volumes
  (#753).
- A snapshot pulled from or pushed to a remote restored no media while
  reporting success (#770).
- `govard env up` could wait minutes for the storefront instead of 20 seconds
  when name lookups were slow (#765).
- `govard env pull` renders the compose file first and fails when it lists no
  images (#737).
- `govard bootstrap` no longer waits for an `auth.json` prompt when it has no
  terminal, and a fresh Magento install is no longer blocked by Composer
  security advisories. The Varnish cache is cleared after the install
  (#737, #739).
- `post_deploy` receives `GOVARD_HOOK_STATUS`, hook output no longer breaks
  `deploy --json`, and a custom command exits with its script's own code
  (#779, #787).
- Deleting a project in Desktop also removes its deploy sandbox (#759).
- Desktop: a cancelled database dump no longer blocks or damages the next one,
  the Deploy tab and onboarding work again, queries use the client the database
  has, and operations record how they really ended (#745, #755, #757, #767).
- The Cloudsmith retention job keeps the newest stable version (#789).

### Blueprint Lifecycle

- Blueprint version bumped from 1.47 to 1.48; projects re-render on their next
  `govard env up` (#723).

### Documentation

- The framework reference describes version profiles and fresh installs (#743).

## [1.84.0] - 2026-12-18

### Added

- The documentation site publishes `/llms.txt`, `/llms-full.txt` and a
  Markdown version of each English page, linked from the page head (#716).

### Changed

- Govard builds with Go 1.27.4, and the desktop app moves from a Wails v3
  pre-release to Wails 3.1.0. The direct Go modules move to their latest stable
  releases (#680).
- `govard env up` runs its readiness probes concurrently and moves the release
  check off the critical path, and a container that exits once is retried for
  the full abort window before `env up` fails (#699, #703).
- `govard env down` no longer waits Docker's 10 s grace period on Varnish: the
  blueprints cap its stop grace period at 2 s (#695).
- The npm wrapper is published with Node 24, as npm trusted publishing
  requires (#718).

### Fixed

- `govard sync --delete` no longer deletes `.git/`, `.env`, `auth.json`, keys
  or the framework's protected paths on either endpoint. The framework paths
  are anchored to the project root, and an excluded path is also left out of
  the transfer, so a source `.env` is not pulled over the local one
  (#691, #704).
- `govard db import --drop` no longer resets the database before the import
  file, credentials and stream are known to work, and an import into a remote
  hands the credential over on stdin. Dumps staged by `--stream-db` that a
  killed process left behind are removed after 24 hours (#693, #702, #705).
- Two projects starting at the same time no longer lose each other's proxy
  route: Caddy config writes are guarded with `If-Match` and retried (#697,
  #705).
- `govard tunnel start` routes the tunnel host to the same upstream as the
  project's own domain (Varnish when the stack has it) instead of always the
  web container (#689, #705).
- `govard sandbox up --profile full` starts the database and cache on a
  project whose recipe declares no sandbox services (#707).
- Seven small audit findings, among them `store_domains` values that could
  break the generated nginx and Apache maps, unquoted arguments in
  `env logs --errors`, and `gateway allow-key` accepting `ssh-dss` keys (#701).
- The Cloudsmith retention job deletes on its monthly schedule instead of
  always running as a dry run (#681).

### Documentation

- Search and SEO fixes on the documentation site (#683, #685, #712, #714), and
  the benchmark numbers re-measured after the teardown fix (#709).

## [1.83.0] - 2026-11-12

### Added

- `govard try [framework]`: a throwaway trial that creates a Mage-OS project
  under `~/.govard/try`, runs the real bootstrap and `env up`, waits for the
  storefront, then removes everything unless `--keep` is given (#650).
- A reproducible benchmark harness (`bench`) with published numbers for Govard,
  DDEV and Warden measured in one window, and comparison pages for Warden and
  Lando (#653, #659, #664, #666).
- The integration suite now also runs nightly and on manual dispatch (#667),
  and the benchmark scripts are smoke-tested in CI (#665).

### Changed

- With `--error-json` (or a command's own `--json`), stdout carries only the
  document: every human-facing line (banners, progress, spinner verdicts,
  warnings) moves to stderr. A successful `govard doctor --error-json` now
  prints its report on stderr and leaves stdout empty; `govard version` still
  prints on stdout. Scripts that read the human report of these commands from
  stdout must read stderr or drop the flag (#673, #674, #675).
- Progress spinners animate only on an interactive terminal and write to stderr;
  elsewhere they print one plain `SUCCESS`, `WARNING` or `ERROR` line (#672).
- The Docker client moved from `github.com/docker/docker` to the
  `github.com/moby/moby` split modules (#660).

### Fixed

- `govard up`, `down`, `restart`, `ps` and `logs` now honor `--error-json` and
  `--verbose` instead of forwarding them to Docker Compose, which rejected them
  as unknown flags (#674).
- A failed Docker Compose run now reports Compose's own reason in the error and
  in the `--error-json` envelope instead of only `exit status 1`. A long line
  keeps its end, where the cause is, and the text form no longer prints the
  reason twice (#675, #677).
- `govard project delete` no longer writes its banners and progress to stdout
  (#673).
- `govard init --migrate-from ddev` reads layered DDEV configuration files, maps
  additional hostnames to extra domains, and keeps the profile default for
  anything the DDEV file does not state, instead of reading silence as "none"
  (#654).
- The desktop sync-status guard no longer probes Docker for every project on each
  dashboard build, cutting a warm dashboard load from about 560 ms of probing to
  tens of milliseconds (#669).
- A desktop tool rerun could lose its registration to a superseded watcher; the
  admission and the generation claim are now one step under one lock (#672).

### Documentation

- The `--error-json` stream contract and the lifecycle shortcut flag handling
  are documented in the CLI reference and the Docker-free page, in English and
  Vietnamese (#677). The `govard try` trial and DDEV import are documented
  (#657, #654).

## [1.82.0] - 2026-10-27

### Added

- Unified Govard admin credential `admin` / `AdminGovard123$` across the
  application admin of every framework and Portainer, defined once in
  `internal/conventions` (#644, #645).
- Bootstrap completion output now prints the admin-panel URL for frameworks
  with a stock admin route, and prints the shared login only when the
  framework reported that it actually wrote the credential (#644, #645).
- Magento 2 now distinguishes a successful clone admin creation from a cloned
  database that already owns the `admin` username, with a supported remedy
  for adding a second Govard administrator (#644, #645).
- Regression coverage pinning the Portainer bcrypt hash in `proxy.yml` to the
  shared credential constant, plus bootstrap reporting and banner coverage
  (#644, #645).
- English and Vietnamese “Application Admin” documentation, CLI flag notes,
  and README coverage (#644, #645).

### Changed

- Newly bootstrapped application environments use `AdminGovard123$` rather
  than the previous default application password. Existing project databases
  and existing Portainer installations retain their current passwords
  (#644, #645).
- `--no-admin` documentation now states that it only skips the admin user
  Govard creates during a Magento 2 or Mage-OS clone (#644, #645).

### Fixed

- `govard env up` now repairs the actual container `COMPOSER_HOME` directory
  and existing `.htaccess` ownership instead of repairing `/root/.composer`.
  This fixes Magento admin 500 errors from denied Composer-home writes
  (#646, #647).

## [1.81.0] - 2026-10-26

### Added

- Profiler preflight for `audit run --checks profiler`: an unwritable
  profiler config dir fails with a `permission` error code naming the
  directory, the owner uid and `govard doctor --fix` (#642).
- Doctor check `project.govard.ownership` plus a sudo-free repair:
  helper-container chown, write probe, mount read and HTTP post-checks
  with rollback to the recorded owners on any failure (#642).
- Root-run warning when govard runs as root on a user-owned project,
  pointing at `govard doctor --fix` (#642).
- `govard status` lists the current project first with its state,
  including when it is down (#642).
- Lint phase failure detail: `exit_code` and capped `stderr_tail` on
  every phase, with host-side reclassification of empty failed phases
  to `error` (#642).

### Changed

- The Xdebug gate now applies to the profiler container only, so
  `audit run --checks lint` runs with xdebug enabled and without
  `--allow-xdebug` (#642).
- Restart paths prepare Govard-owned bind sources before compose up,
  so a stale mount is no longer recreated root-owned by the daemon (#642).

### Fixed

- `doctor --fix` no longer deadlocks on interactive confirmations
  without a terminal; it declines with a warning instead (#642).

## [1.80.0] - 2026-10-20

### Added

- **Govard Desktop application** (Wails v3): operation center with canonical
  project IDs, history, retry and notifications (#626); data tab with guarded
  queries, dump/import and snapshots (#622); tool runner palette with presets,
  streaming runs and scrubbed history (#620); doctor and audit health UX
  (#624); deploy visibility with read-only views, rollback and sandbox
  rehearsal (#628); reliability batch with per-operation CLI timeouts,
  build-time icon font subset (3.83 MB → 239 KB), React error boundary,
  capped log buffers and a single in-flight operation registry (#602); trust
  fixes batch with sanitized output, progress and honest states (#618).
- **Update resilience**: stable version lookup for `install.sh` and
  `govard self-update` no longer uses the GitHub REST API, so shared-NAT and
  CI installs stop hitting the 60 req/h rate limit; the beta channel accepts
  an optional `GOVARD_GITHUB_TOKEN`/`GITHUB_TOKEN` and reports an exhausted
  quota with the reset time plus the `--version` escape hatch (#638).
- `vscode setup` ensures the Gangway extension with an import hint (#616).

### ⚠️ Behaviour Changes

- Desktop environment Start keeps `--force-recreate`; remote presets are
  gated while a sync runs for the project; dropped sync toggles are
  forwarded and the compress default is unified (#610, #612, #614).
- The operations log default path honors `GOVARD_HOME_DIR` (production is
  unchanged when it is unset) and reads from the tail, so listing remotes
  and starting a sync no longer pay for the full history (#638).

### Security

- Five open Dependabot alerts remediated: docs `vue`/`source-map-js`, a
  desktop `pnpm` override, and Go OpenTelemetry SDK bumps (#608).

### Fixed

- Desktop review hardening across four batches: degraded hero, sync guard
  and capability gates (#630); timeouts, guards and hygiene (#632);
  deferred minors (#634); race, reaper, secrets and hardening (#636).
- Onboarding skip repair and remotes gating alignment (#610); environment
  lifecycle action hardening (#614).

## [1.79.0] - 2026-10-08

### ⚠️ Behaviour Changes

- **`--no-pii` fails closed.** A request that cannot match any table (WordPress
  remote with an unreadable or dynamic prefix) is refused instead of producing a
  dump that still holds user data. A remote's prefix is never guessed from the
  local config. (#544)
- **`sync` pulls no longer follow symlinks out of the synced path.** The default is
  rsync `--safe-links`; the new `--resolve-symlinks` flag opts in to copying the
  target's content. (#547)
- **`snapshot restore` asks for confirmation**; pass `-y` in non-interactive
  sessions. (#558)
- **`deploy --db-backup` takes a plain dump** (`mariadb-dump`/`mysqldump`, or
  `wp db export`) with a private option file, and a target with no dump client is a
  configuration error (exit 4). Magento no longer uses `setup:backup`. (#549)
- **A failing remote deploy step exits 1** instead of leaking the remote status.
  (#550)

### Security

- `.govard/sandbox/`, `.govard/snapshots/` and the `doctor --pack` directory get a
  self-ignoring `.gitignore`, so `git add -A` no longer stages the sandbox private
  key or a database dump. A symlinked directory or `.gitignore` is refused and keys
  are created with `O_EXCL`.

### Fixed

- Remote `snapshot restore` now works for a database user with a password (the
  password export ran inside the pipeline and never reached the client) and on
  hosts that only ship the MariaDB client. (#594)
- A failed remote `snapshot create` no longer leaves a directory with an empty dump
  behind, and a failed re-create of an existing name keeps the earlier snapshot:
  the snapshot is assembled in a hidden partial directory and moved into place only
  when every step succeeded. (#595)
- Remote `snapshot create` writes `db` and `media` in `metadata.yml` from what it
  actually captured instead of always `true`, so a project without a media
  directory no longer claims a media archive.
- Audit lint findings carry a framework-owned id prefix (`LARAVEL-LINT-*`,
  `SYMFONY-LINT-*`, `WP-LINT-*`) instead of the Magento `M2-LINT-*` ids; Magento ids
  are unchanged, and nothing matches on ids, so no baseline or stored session breaks. (#587)
- Bootstrap: Shopware `.env` uses the resolvable mail host from the shared
  conventions, and Symfony `Configure` replaces an existing `DATABASE_URL` line
  instead of concatenating the new URL in front of the old value. (#585)
- `sync --plan` leaves out table exclusions that cannot match when the table prefix
  is unknown and says the privacy filter is unresolved; `bootstrap --plan` notes
  that the prefix is resolved at run time and a `--no-pii` run would be refused
  without it. (#583)
- `capabilities` reports one row per command path; service shortcuts registered
  under two parents are no longer listed twice. (#543)
- Remote snapshots: on a remote with a deploy layout `snapshot create -e` and
  `push` store under `<deploy path>/shared/.govard/snapshots` instead of inside
  the served release; other remotes keep the old location with a warning, and
  `list`, `restore`, `delete` and `pull` read both locations (`list` shows a
  `LOCATION` column). `db dump -e <remote> --file` says the file was `written on
  <remote>: <path>`. (#557)
- `open admin` on Laravel and Symfony prints a one-line notice that the framework
  has no stock admin route and which path was opened. (#559)
- `sandbox ssh -- <command>` runs the command without a forced tty (piped stdin
  works) and exits with the command's own status; a command without `--` is a
  usage error. Deploy steps still never leak remote exit codes. (#572)
- **`env up` removes containers of dropped services.** Switching a feature off
  (for example `stack.features.varnish: false`) left its container running until
  `env down`. A full-stack `env up` now passes `--remove-orphans` (scoped to the
  same compose project); use `--remove-orphans=false` to keep them. (#582)
- **Luma `frontend start` names the missing `local-themes.js`.** Stock Magento's
  Gruntfile loads `dev/tools/grunt/configs/local-themes.js` (a copy of
  `themes.js`); without it the sync container only reported unhealthy. The
  command now stops before starting and prints the copy command. (#573)

- **Clone bootstrap no longer copies the remote `.dep/` deploy record, and the docs now say that `govard verify --phase 2 --allow-remote-write` modifies the working tree.** The bootstrap rows rewrite local configuration (Magento 2 `app/etc/env.php`), reinstall `vendor/` and fix project permissions; verify does not restore them. (#581)
- **A clone bootstrap no longer leaves `pub/media/<dir>/<dir>/...` copies behind on Magento 2.** The clone wipes `vendor/` and reinstalls it, and the Magento composer installer copies `magento/sample-data-media` directories into the existing media directories; the bootstrap now removes only the nesting that appeared during that install. (#580)
- **Desktop `DeleteProject` removes the same verify, audit and project-mode lint-cache stores as `project delete`.** The store resolver now lives in `internal/projectstores` and both entry points register it. Lint cache namespaces of module and standalone audits are keyed by arbitrary module paths, cannot be attributed to a project, and are left in place. (#586)
- Sandbox: MariaDB 11 clients, seed retry after a partial failure, WordPress
  `siteurl`/`home` rewrite, php-fpm sees a new release after the symlink swap,
  `down --purge` removes every profile image. (#553, #554, #566, #575, #576)
- `open -e sandbox` resolves the synthetic remote; WordPress opens `/wp-admin`.
  (#559, #577)
- `db query -e` selects the database; `db top` validates and detects the SQL
  client; a failed dump leaves no stub; `sync --plan` no longer needs the remote.
  (#546, #555, #556, #568)
- `deploy --resume` honors `--from` and re-links shared entries; `deploy check`
  resolves composer credentials like the run; skipped steps say why. (#548, #551,
  #552, #571)
- `audit`: an unresolvable `--base` fails, the Xdebug gate hint is correct and
  warnings go to stderr, the profiler waits for nginx to switch workers. (#560,
  #561, #562)
- `bootstrap`: Symfony `MAILER_DSN` and `serverVersion` come from the stack, every
  WordPress plan form prints. (#563, #564)
- `project delete` removes everything a project left and never prompts without a
  TTY; `varnish ban --help`; a locked-config hint. (#565, #567, #569)

### Removed

- **Snap packaging is removed.** The Snap Store never approved the classic-confinement request, so the `snapcrafts` GoReleaser block, the Store login step in the release workflow, the snap CI step, and the `snap` install source (including its `snap refresh` upgrade hint and the read-only `--force` refusal) are gone. Install through Homebrew, npm, CloudSmith (apt, dnf, apk), Docker, or the install script.

### Added

- **`govard project list` shows a Status column and lists running projects first.** Status is `running`, `stopped`, or `unknown` when the container runtime cannot be reached; the listing still works without Docker and then keeps the registry order.
- `govard verify` covers the whole command surface on Magento 2, Laravel, Symfony
  and WordPress and skips rows that do not apply, with `--remote sandbox
  --allow-remote-write` as the end-to-end remote check. (#578)
- `govard vscode setup` keeps a gitignored `vendor/` searchable: it disables
  `search.useIgnoreFiles` and excludes each framework's generated and runtime
  directories from search, the watcher and the Intelephense index instead,
  preserving user entries and pruning stale ones that hide `vendor/`. (#599)

## [1.78.0] - 2026-10-04

### ⚠️ Behaviour Changes

- **`govard verify` refuses to run anything bare:** `govard verify` with no
  `--phase` and no `--allow-destructive` now exits up front instead of running
  phases 1-4 and failing at phase 5. Use `--phase 1`..`--phase 4` for a
  preflight. (#533)
- **Capability declarations were narrowed:** `tunnel stop`/`tunnel status`,
  `remote list` and `remote audit stats|tail` need nothing at all, and
  `sync --db|--full` now require a container runtime. The Docker-free list in
  `docs/reference/docker-free.md` is checked against the shipped binary, so it
  moves with them. (#533)
- **`deploy check` / `deploy status` exit codes:** a configuration error exits
  4, a usage error exits 2, and `deploy status --json` exits 1 when no remote
  answers — a health job reading that JSON now goes red instead of seeing a
  success. An unknown remote name is one configuration error everywhere
  (previously 2 from `deploy plan` and 1 from `deploy status`), while a remote
  that *is* configured and unreachable still exits 1. (#533, #534)
- **Magento 2.4.6 and 2.4.7 install with `--search-engine=opensearch`**, and
  `govard config auto` switches `catalog/search/engine` on an existing project
  (which then needs a reindex). `min_p_patch` is gone. (#533, #534)
- **A fresh Magento install pins `config.platform.php`** to the project PHP
  (Composer 2.2+), and `govard upgrade` refreshes that pin, overwriting an
  intentional one. (#533)

### ✨ New Features

- **The verify checklist covers the remote and non-Magento surface:** 60 static
  items across the five phases, plus the framework-declared ones composed in at
  run time, with the read-only half of the remote surface (`deploy plan`,
  `deploy status`, `deploy releases`, `remote list`) covered for the first time. Frameworks declare their own
  items in their own package and they are composed into the registry at run
  time — Magento 2 `P5-MAG-01`, Laravel `P3-LAR-01..03` + `P5-LAR-01`, Symfony
  `P3-SYM-01..03` + `P5-SYM-01`, WordPress `P3-WP-01..03` + `P5-WP-01` — so a
  Laravel or WordPress project runs real cache, setup, migration and post-deploy
  steps instead of 46 framework-agnostic items. Only commands the framework
  skeleton guarantees are declared, so no item is permanently red. (#465)
- **Every checklist item's invocation is pinned by evidence:** each item's argv
  is resolved against the real command tree in a test, so a title can no longer
  promise an invocation its body does not make (the defect behind the previous
  P4-05/P4-06/P4-07 greens). Eight items that named a nonexistent flag, a
  subcommand that is not runnable, a missing session id or the wrong module were
  fixed by that same test. (#465)
- **The verify runner enforces its own Guard taxonomy:** `REMOTE-PROBE`,
  `DESTRUCTIVE-LOCAL` and `REMOTE-WRITE` were documentation with no reader, and
  the two items that write through a remote carried no label. The runner now
  decides from the label, and a declared item must carry an id, title, tool and
  phase within 1..5 or the registry walk fails. (#465, #486)
- **A skipped checklist item says so:** an unmet `When` predicate used to drop
  the item from the report entirely, so the checklist silently shrank; a
  visible skip state now names the reason. A missing row is worse than a red —
  a red is evidence. (#465)
- **The sandbox keeps its database and its build:** the MariaDB data moves to a
  named volume (`<sandbox-container>-db`, and the container name carries a hash
  of the checkout path so two checkouts of one project never share data) so
  `sandbox down`/`up` no longer re-import the origin, `sandbox up --reseed`
  refreshes it deliberately, and `--purge` removes it by label. A volume stamped with another database
  series is refused before the image is built. `deploy build sandbox` caches
  the finished artifact under `.govard/sandbox/build-cache` (keyed by commit,
  lock hash, PHP series, build mode, runner, effective settings, hooks, recipe
  commands, builder tool versions and the binary itself; three most-recently-used
  entries kept, `--no-cache` forces a rebuild), and an unchanged artifact
  hard-links the previous release's static content instead of spending 30-40 s
  on `build:assets` (`deploy.sandbox_reuse_assets: false` turns it off). A
  real remote never reads or writes any of it. (#537, #539)
- **Sandbox server builds can reach a private Composer repository:** for the
  sandbox remote only, and only for a server-mode build, the project's
  `auth.json` (or the user's `~/.composer/auth.json`) is passed in
  `COMPOSER_AUTH` on the command's standard input — it reaches neither argv nor
  disk — and is removed as soon as the run returns. (#539)
- **`deploy build --runner container` can use the host's Node:** a recipe whose
  frontend step needs Node now runs that step on the host when the PHP container
  has none, preflighted before the first task and before the previous artifact
  is cleared. The refusal remains only when neither side has Node, and names
  both. (#534)
- **`govard verify` run artifacts are always written**, project-scoped
  (`GOVARD_HOME_DIR`) and owner-only (`0700`/`0600`), so two projects on one
  host no longer share a run directory. The always-zero `retries` key is gone
  and a fake run carries `fake: true`. (#465, #533)

### 🐛 Bug Fixes

- **Phase 5 could destroy a database and report success:** the gate only checked
  that a snapshot directory existed, so a snapshot whose dump had failed
  (`db:false` plus a valid but empty gzip) opened the gate — the volume was
  wiped, nothing was restored, and the run still exited 0. A snapshot now has
  to record a database *and* decompress to at least one byte. (#465)
- **`govard verify` could pass while running the wrong binary:** items ran
  whatever `govard` was first on `PATH` instead of the binary that was invoked;
  `GOVARD_VERIFY_BIN` (plus `--json`/`--error-json` exit codes and a scoped
  run store) makes the run self-describing. Exit is non-zero when a checklist
  item fails, and `--json` stdout stays a single parseable document in every
  refusal path. (#465, #466)
- **A bare `govard debug` never opened its shell:** PR #365 redefined
  `RunInContainer` as the detached one-shot variant and reclassified `govard sh`
  but not `internal/cmd/debug.go`, so the shell got an already-closed stdin and
  exited 0 in silence; the passthrough branch also joined `debug shell -c "php
  -v"` into three bare words. Both are fixed with the same
  `bash -c SCRIPT NAME ARGS...` shape the other wrappers use. (#501)
- **The write-protection gate on a protected remote was backwards:** the
  condition had been inverted in February, so every *read* caller was refused
  and the one write caller walked straight through — and the two subtests
  asserting it were inverted with it. The polarity now matches each command
  (`db query` and `db connect` are writes whatever the SQL says), and
  `db import --drop` no longer resets the *local* database before the gate is
  reached. (#466)
- **`tunnel stop` killed every `cloudflared` on the host:** it ran `pkill
  cloudflared` and `tunnel status` ran `pgrep cloudflared`, matching by name on
  a host that may be running anything else. `start` now records the pid *and the
  argv it launched* under `$GOVARD_HOME_DIR/tunnels/<project>.pid` and removes
  it in its existing defer; `stop` signals that one pid only after the process
  still carries the recorded argv, refuses a recycled pid rather than falling
  back to a name pattern, and treats ESRCH as "already ended" on both the
  SIGTERM and the SIGKILL arm so a base URL can no longer be left pointing at a
  tunnel that is not running. With no record, `stop` is a no-op that says so. (#533, #534)
- **A key could be copied to a remote nobody asked govard to write to:** the
  `ssh-copy-id` prompt overrode pterm's own safe default, so a single Enter on
  an auth failure wrote the key — reachable from read-only sites (`db dump`,
  `open`, `sync`, `remote exec`) where the key was copied *before* the
  write-protection error surfaced. The default is now No, a write-protected
  remote is refused before it is contacted at all, and the offer is gone from
  every read-only site. `remote test` keeps it; `remote copy-id` is the
  explicit request. (#467)
- **`deploy check` could not fail for the reason it exists:** the writability
  probe was `mkdir -p <deploy_path> && test -w <deploy_path>` — a
  self-satisfying probe that created a missing or mistyped path and then found
  it writable. It now walks up to the nearest existing parent on the machine
  that owns the path, so the same bytes serve a local target, an SSH target, a
  present path and an absent one. (#468)
- **`deploy check` skipped the checks it was built for:** it built the deploy
  preflight without binding the local checkout or the stream it reports on, so
  the `.gitmodules` refusal was skipped outright and the composer findings were
  appended to a notes slice nothing reads during a real deploy. A preflight that
  approves a checkout the deploy refuses is worse than no preflight, because it
  is trusted. (#533)
- **A resume could run the wrong build mode:** a bare `--resume` re-resolved
  `--build=auto` from flags the retry did not repeat, found no artifact
  directory and ran `build:vendors`/`build:compile` on the target over an
  artifact release. The mode is stamped on the release record when the release
  starts and a resume continues it; naming the other mode explicitly is a usage
  error. (#538)
- **A healthy sandbox release answered 502 at `deploy:verify`:** nginx's default
  header buffer rejected a storefront's many `Set-Cookie` and cache-tag
  headers ("upstream sent too big header"). The sandbox web tier now uses the
  dev stack's own values. (#538)
- **`remote add` on an existing name deleted everything it had no flag for:**
  the re-assigned block dropped `url`, the db fields, `paths`, the whole
  `deploy` block, an explicit `protected: true` and any capability restriction,
  while printing SUCCESS — so the documented way to rotate a key silently
  unlocked the remote. A re-add now merges only the flags actually passed
  (`--replace` keeps the old behaviour) and warns when it loosens a guard.
  `remote list` also gained AUTH and KEY columns naming where each key came
  from. (#469)
- **`bootstrap --plan` could not run where it is documented:** `--plan` skips
  init, so `loadFullConfig` failed with ".govard.yml not found" on the fresh
  install starting point. It now builds in memory the config `init` would write,
  prints it and writes nothing; an undeterminable framework is a usage error
  naming `--framework` and `govard init`. (#537)
- **Magento 2 restore/config repairs wrote a stale file back:** `app:config:import`
  rewrites the module list in its own order, so `config auto` dirtied a tracked
  `config.php` from a run that changed nothing; and the deploy-time restore
  compared a *sorted multiset* of lines, so a reorder of the `modules` array
  counted as unchanged and a stale module load order was written back after a
  composer update. The modules block must now match line for line. (#536, #537)
- **`govard upgrade` rewrote `composer.json` on every project:** it ran
  `composer config platform.php` even with no pin present, changing the platform
  check of a production install. The pin is refreshed only when one is already
  there; otherwise the file is left alone and the way to add one is printed.
  (#537)
- **Database passwords left the process list:** the processlist query, the
  Magento 1 base-URL manager and the `up` readiness probe passed `-p<password>`
  on `argv`; `sync --plan` and `open db` printed the password. All of them use
  `MYSQL_PWD` (or redaction) now, and remote dumps are written under `umask
  077`. (#530, #533)
- **The govulncheck gate was silently passing:** the scan step ended in
  `|| true`, so a loading error produced a report with no findings that the
  gate read as zero, and the SARIF was never uploaded, so code scanning had
  nothing to show either. The scan now exits 3 on an incomplete report, runs
  govulncheck v1.7.0 on a patched toolchain, and `go.mod`'s floor is the
  patched **1.25.14** (five workflows read it), so the release and CodeQL
  builds stop using an unpatched 1.25.0. (#465)

### 🔧 Maintenance

- **Two review sweeps closed the open tracker:** #533 and #534 worked through
  every open code or docs defect in the tracker as of 2026-09-30 plus the
  defects a follow-up review filed (#512–#529), each task with a failing test
  first and mutation checks for the safety properties; #537 closed the
  release-readiness findings from the v1.77.0..master review. (#533, #534, #537)
- **The shipped safety claims were made to match the code:** a whole-branch
  review found the batch's own defect class surviving in its final state —
  sentences asserting behaviour the code did not have, including the guard-fence
  rationale in the verify registry, the single place where a stale sentence can
  silently change what a guard label is asserted for. `tunnelArgvMatches` also
  matched another tool's `cloudflared tunnel run` invocation until it required
  every recorded token. (#533)
- **Per-test time budgets:** `make test-unit` and `make test-integration` run
  under `scripts/testbudget`, which fails the build when one test exceeds its
  budget in `tests/test-time-budget.yml` (7s unit, 30s integration), measured
  against the `-race` timings the suite already runs. Every run prints its ten
  slowest tests. Fixing the structural causes (tests reaching a real container,
  tests sleeping out a production interval) cut the unit suite 26% instead of
  raising the ceilings. (#532, #533)
- **CI:** the Snap Store rejected the classic-confinement request, so Snap
  publishing is *parked* rather than removed — it is skipped unless the
  repository variable `GOVARD_SNAP_ENABLED` is `"true"`, with the restore
  steps in the config and the install docs. Integration Tests and Release
  Snapshot run only when `GOVARD_CI_FULL` is `"true"` while one maintainer
  ships. (#536)
- **A pre-release review of v1.77.0..master found and fixed** the sandbox
  database dying with its container, the artifact-cache key ignoring an
  untracked `.govard.yml` or a development build's version, the manifest read
  truncated by the runner's 256 KiB capture limit (so static-content reuse
  never fired on a real project), `sandbox: true` on a real remote being able
  to reach the reuse and credential paths, and a server build digesting an empty
  manifest into a valid fingerprint. (#537, #539)
- **`golang.org/x/mod` is bumped to v0.40.0.** (#465)

## [1.77.0] - 2026-09-28

### ⚠️ Platform Requirements

- **Govard Desktop needs GTK 4 and WebKitGTK 6.0:** the desktop app now runs on Wails 3 and the deb depends on `libgtk-4-1` and `libwebkitgtk-6.0-4`, so it installs on Ubuntu 24.04+ and Debian 13+. Ubuntu 22.04, Debian 12 and every non-Linux platform install the CLI only. `govard self-update` checks for WebKitGTK 6.0 before it touches the desktop package: on a host without it the desktop is skipped with a warning and the CLI still updates, so an older working desktop is never removed. (#405, #414, #418)
- **The macOS package is CLI-only** until the native `.app` build returns; self-update skips the desktop there with a warning. (#405, #407)

### ✨ New Features

- **Govard Desktop on Wails 3:** services are bound directly and their JS bindings are generated and committed (`make bindings`, checked in CI by `make bindings-check`), the app has a system tray, and closing the window follows one rule: it hides only when "run in background" is on and a tray exists to bring it back, and an explicit Quit always exits. (#398, #401, #403, #405)
- **Desktop UI rebuilt on React islands:** the metrics footer, update prompt, logs tab, settings drawer, dashboard, project hero, sidebar list, remotes list and sync dialog, global services deck, card list and log pane, and the onboarding wizard each moved into a React island over one shared store, with the same look. The frontend builds with Vite, pnpm, Tailwind v4 and shadcn/ui. (#411, #420, #425, #427, #435, #438, #440, #442, #444, #446, #448)
- **Desktop preview and behaviour tests:** the UI runs in a plain browser against fixtures (`preview.html`), `GOVARD_PREVIEW_RECORD=1 govard desktop --dev` records real backend calls as fixtures, and `make test-frontend-behaviour` drives the real UI in headless Chrome over raw CDP, in CI on every PR. (#409, #420, #433)

### 🐛 Bug Fixes

- **The desktop sidebar no longer sticks on its loading skeleton:** a production build published the dashboard before the list island had registered how to leave its loading state, so the environment list stayed as placeholder rows after every launch. The loading state now lives in the shared store, and a failed start, stop or restart also clears it. (#457, #458)
- **One "Govard" in the dock:** the desktop app reports the GTK application id its launcher is installed under (`io.github.ddtcorex.govard`), so on Wayland the running window groups with the pinned launcher instead of showing a second icon, and every surface uses the name "Govard". (#453, #454)
- **Desktop fixes from the island migration:** project names are escaped in the delete dialog and in toasts; the onboarding bootstrap options toggle again; island teardown hands every registered API back so a later refresh cannot reach an unmounted island; the Linux tray is labelled "Govard" instead of "Wails"; and `govard desktop --dev` no longer leaves Vite running on port 5173 after it exits. (#414, #422, #430, #450, #452, #456)
- **`deploy:shared` links a shared directory the release already has:** `ln -sfn` used to create the link inside an existing directory and exit `0`, so a Magento release kept its own near-empty `pub/media` and every image returned 404 on a symlink target. The placeholder directory is replaced by the link, and `deploy:verify` now requires every existing shared directory to be a symlink that resolves. (#412, #413)
- **Sandbox rehearsals match the project:** `sandbox up` without `--php` uses the project's `stack.php_version` instead of the base image's PHP, and a seeded Magento sandbox has its `base_url` rewritten so the verify check no longer redirects to the origin domain. (#428, #431)
- **Sandbox seeding streams to the end:** a large `mariadb-dump` was cut off after the process exited, which surfaced as a timeout or a syntax error part way through the import. A streamed stdout now goes through a real pipe that is read to end of file. (#436)
- **Self-update upgrades `govard-desktop` with the CLI on Debian hosts:** the deb path used to install only the CLI package, leaving the desktop on an old version. Both packages are now checksummed and installed in one `dpkg -i`. (#418)

### 🔧 Maintenance

- The macOS release job no longer uploads a desktop archive it stopped producing, which would have failed the tag build; desktop-tagged Go code is vetted and linted in CI (`make lint-desktop`); the docs no longer describe Wails 2, Yarn or Node.js 20 for the desktop, and the docs site builds on Node 24. (#407, #414, #418)

## [1.76.5] - 2026-09-24

### 🐛 Bug Fixes

- **The Magento 2 cache flush reaches the entries the framework cannot:** `bin/magento cache:flush` cleans the 2.4.9 file cache through a tag index, so an entry whose index row is gone survived it while the command still exited `0`. The step now drops whatever is left under the served `var/cache` and `var/page_cache` after the framework's flush and reports the count. Entries are removed but the cache directories are kept, so their owner and mode survive the deploy: on a target where the deploy user and the web-server user share a group, a recreated directory would have been left unwritable by the web server. A directory the step cannot read or purge is named in a warning instead of failing the deploy. (#391, #395)
- **Self-update defers to snapd inside the govard snap:** a binary running from its snap reports the `snap` install source, `self-update` points at `sudo snap refresh govard`, and `--force` is refused up front because the snap is read-only. The update notice on `govard up` names the command that owns the install instead of always suggesting `govard self-update`. (#392, #395)

### 🔧 Maintenance

- Environment and company names left in comments and fixtures were replaced with neutral ones, and a duplicated entry in the Magento 2 ignored-tables list was dropped. (#394, #395)

## [1.76.4] - 2026-09-24

### 🐛 Bug Fixes

- **Verification proves the served release:** the HTTP check no longer follows redirects or accepts any status below 400 — a site that bounced every request to an installer page used to pass — and a redirecting `verify.url` is refused by `deploy:check` before the deploy starts, with `deploy.verify.follow_redirects: true` as the opt-in for a target that legitimately redirects (`verify.follow_redirects` is documented in the configuration reference). The recipe's own application checks (`setup:db:status`, `artisan`, `bin/console`, WordPress's `wp-load.php`) run in the served path, so an in-place target is checked against the application the web server actually serves. (#376, #382, #386)
- **Cache flushes and maintenance act on the served application:** `app:cache:flush` runs in the docroot rather than the release directory, and an in-place deploy always opens the maintenance window — a code-only deploy used to skip it and then reset the docroot while it served traffic. (#368, #372, #386)
- **Recovery is safe and complete:** `--from` past `deploy:release` without `--resume` is refused with the fix in the message instead of running with no release number; `--resume` continues a release that is live but unfinished instead of refusing it; a failed in-place rollback rewrites the previous release back rather than leaving the docroot half-written; and `rollback --with-db` verifies after the restore, not before it. (#370, #386)
- **A dropped connection is reported honestly:** exit 255 is the SSH transport's own code and cannot be told apart from a command that exits 255 by itself, so the recovery hint now says the step may still be running and names the command that fits the lock's actual state — the hint fired on the wrong path and printed the generic lock-held text. (#378, #384, #386)
- **Command words and quoting:** `php_bin`/`composer_bin` accept a multi-word wrapper (`php -d memory_limit=-1`, `docker exec app php`) and shell syntax in such a setting stays inert, and a leading `~/` is expanded again instead of being quoted into a literal filename. (#378, #386)
- **Database dumps stay private:** a `--db-backup` deploy writes its dump under `shared/backups/deploy/<n>/` with owner-only permissions (`0700` directories, `0600` file) and prunes it with the release, instead of leaving a full dump of customer data and admin hashes in `shared/var/backups` forever; the copy Magento needs in `var/backups` is removed on both the success and the failure path. Dumps left there by earlier versions are deliberately not deleted. (#374)
- **The sandbox seed streams:** seeding no longer reads the whole origin dump into memory (a 64 MiB dump allocated 193 MiB), the database password never reaches `argv`, and a failure names the step that broke rather than blaming the dump for the import. (#380, #386)
- **A symlink target says when it cannot see the release it published:** `deploy:check` warns when the target serves a symlink, its PHP keeps a bytecode cache and the project configures no `runtime_reload_command` — measured, the pool kept serving the previous release 153 seconds after the swap, through killing every FPM worker, so `deploy:verify` could pass against the release before the one it published. The hint for a lock another run holds now names that run and the two commands that recover it. (#388)

## [1.76.3] - 2026-09-22

### 🐛 Bug Fixes

- **Pipe-safe CLI wrappers:** one-shot commands (`redis`/`valkey`, `varnish ban`, `rabbitmqctl`, `govard tool`, `govard sh -c`) no longer attach `docker exec -i` or the caller's stdin, so a wrapper inside a `while read` loop can no longer drain the loop's piped input — scan loops silently returned nothing (or partial rows) while the same loop over a direct client returned full results. Human notices move from stdout to stderr, keeping data streams clean for pipes. (#365)

## [1.76.2] - 2026-09-21

### ✨ New Features

- **Clean persisted config:** `init`/`bootstrap` no longer writes the default `audit.lint.provider: govard` into `.govard.yml`, and old default-only blocks are collapsed on the next write. (#357)

### 🐛 Bug Fixes

- **Remote DB ignores stale `~/.my.cnf`:** every remote `mysql`/`mariadb` invocation passes `--no-defaults` first, so probed app-config credentials are the only ones in effect — a stale option-file password can no longer silently override `MYSQL_PWD` (1045 despite correct credentials). (#361)
- **Gateway e2e skips when the registry is unpullable:** the integration test skips instead of failing when `svc up` cannot pull images. (#359)

## [1.76.1] - 2026-09-21

### 🐛 Bug Fixes

- **One-shot Node runtime works for any host UID:** `govard tool npm/npx/yarn/pnpm/grunt` now sets `HOME=/tmp` and `NPM_CONFIG_CACHE=/tmp/.npm` inside the `node:xx-alpine` container, so hosts whose UID is not 1000 no longer fail with `EACCES mkdir /.npm`. (#354)

## [1.76.0] - 2026-09-19

### ✨ New Features

- **Sandbox as a synthetic remote:** `sandbox` is a top-level `govard sandbox` command resolved live from Docker state — no `remotes.sandbox` block is ever written, and `sandbox` works wherever a remote is accepted (`deploy --remote`, `db -e`, `remote exec`, `sync -e`). (#337)
- **Shared SSH gateway (Phase 1):** a persistent second-hop keypair and an sshd bastion on `127.0.0.1:2222` wired into the global proxy stack, with `gateway status/allow-key/revoke-key` and sandbox up/down registration at a stable address. (#339)
- **RabbitMQ management UI:** exposed on `project.test:15672` (loopback-only) for every project stack. (#341)

### 🐛 Bug Fixes

- **Remote DB hardening:** `env up` waits for database readiness, remote dumps propagate `mysqldump` failures instead of reporting SUCCESS on empty files, and credential probes try deploy-layout served paths (`public_html`, `current`). (#351)
- **Truthful help:** every command help page reviewed against source, docs and the live binary (212 pages) — real flag sets, required flags, remote semantics and prerequisites. (#349)
- **Pre-release review batch:** management UI bound to loopback, two-pass dumps chained with `&&` (remote and local), gateway-target pruning on `down` (including normalized usernames), dormant PHP/profile kept from container labels, duplicate sandbox row removed from `remote list` with a shadow warning, and Magento2/MageOS probes covering served candidates. (#351)

### 📚 Documentation

- **README slimmed** to pitch plus install plus usage with links to the docs site. (#345)
- **Sandbox presented as brand-new:** no deploy-subcommand history in the user docs; migration notes (naming, gateway, loopback, probe scope) in EN+VI twins. (#351)

## [1.75.0] - 2026-09-17

### ✨ New Features

- **Conditional migrate:** the gated tasks (`maintenance:enable`, `db:migrate`, …) run only when the migration probe (`setup:db:status`, exit 1/2) reports a drifted database; exit 0 skips the maintenance window entirely and the plan renders them as `conditional (probe at runtime)`. (#328)
- **Sandbox derived projects with seed-once at `up`:** `deploy sandbox up` renders the origin project's own blueprint and seeds the database, the media tree and the rewritten env file once from the running origin environment (`--no-seed` stays deliberately empty, `--recreate` reseeds). (#332)

### 🐛 Bug Fixes

- **Resume adopts the recorded migrate verdict** instead of re-probing: a recorded migrate is sticky (migrations are idempotent, re-running one is safe) while a recorded skip is never adopted, so an out-of-band database fix can no longer strand an open maintenance window by skipping `maintenance:disable`. (#330)

### 🧹 Chores

- **Deploy engine tidy:** dead symbols and write-only fields removed, duplicated helpers merged behind single owners (`shortRevision`, `BranchLabel`, `ValidateSourceSelector`), `releases`/`status`/`unlock` resolve read options without demanding a source selector, per-task errors surface in the deploy JSON, and records newer than the reader are refused with an upgrade hint. (#334)
- **Docs:** seed-once replaces hand-provisioning as the default sandbox story, `down --volumes` and the symlink docroot default are in every synopsis, and the sandbox naming matches what the engine builds. (#334)

## [1.74.0] - 2026-09-16

### ✨ New Features

- **Deploy topology defaults in the project `deploy:` block:** `repository`, `branch`, `publish` and `deploy_path` can now default once under `deploy:` instead of repeating on every remote, with remote-level values overriding the default and remote-level shorthands kept as-is. A value set in both places is a configuration error (exit 4) naming both locations. (`~` paths still pass through to the remote shell untouched.) (#323, #324)

## [1.73.0] - 2026-09-14

### ✨ New Features

- **A first-class deployment engine:** `govard deploy` runs a fixed pipeline (prepare → build → publish → verify → cleanup) whose neutral steps a framework *recipe* fills. It publishes by an atomic symlink swap or in place, opens the maintenance window only where it buys something, verifies the live revision, and can back up, roll back and unlock. `govard deploy plan` prints the resolved tree without connecting, and `deploy sandbox up` builds a container that plays the target over real ssh and rsync — a sandbox deploy is a production deploy pointed at one machine. (#300, #305, #306, #308, #310)
- **Artifact build mode:** `govard deploy build --output <dir>` produces an artifact a CI job uploads, and the deploy job then needs govard, ssh and rsync and nothing else. The steps a build machine cannot produce — Magento's static content, Symfony's `assets:install` — stay on the target, where a server build runs them too. (#300, #308)
- **Laravel, Symfony and WordPress recipes:** each ships the commands its application needs — Composer with the right flags, migrations that tolerate an empty migration history, framework caches rebuilt where the environment they bake in actually holds, Symfony's `auto-scripts` deliberately deferred to the target, WordPress's own `.maintenance` and drop-in written ahead of the clock so a long window does not expire, and a `wp-load.php` fallback for a target without wp-cli. (#312)
- **A machine-readable deploy plan:** `govard deploy plan --json` emits a `kind: "plan"` document — every step with its `implementation`, `command`, `run_on` and skip reason — and carries no timestamp, so a pipeline can diff two plans and a reviewer can see where a step runs, which the human tree does not print. (#318)
- **A Docker-free command contract:** every command declares the runtime it needs, so project configuration, `init`, `audit run --checks integrity`, `remote`, `sync`, `deploy`, `tunnel` and `self-update` work on a host without Docker, and a missing runtime is exit `3` with a `CAPABILITY_MISSING` envelope before any work starts. (#288, #291, #295, #298)

### 🐛 Bug Fixes

- **`--db-backup` is refused when the recipe provides no dump.** The flag was accepted and the step skipped in silence, so a deploy could migrate with no backup and no error; it is now exit 4, before the run starts, naming the recipe and the remedy. (#317)
- **An interrupted deploy stops the work, not only the shell:** the local step's process group is signalled, and over ssh the remote shell's own process group is signalled on a second, short-lived connection. (#305)
- **Audit:** sequence modules resolve against the installed vendor packages (#289), and the lint sandbox installs `ext-curl`, without which Magento's own platform check stopped a real rehearsal at `build:vendors` (#301).
- **Rehearsal fixes found against real projects:** a chosen sandbox PHP series, a web tier that keeps the client's port, and a teardown that waits for its own record before the test ends. (#303, #306, #308)

### 📚 Documentation

- **Deployment is documented as an engine plus worked cases:** the pipeline, build modes, publish strategies and sandbox on one page, a configuration per project shape on another, and the per-framework recipe tables in the framework reference. (#310, #316)

### 🔧 Release Pipeline

- **The Docker-free contract is executable:** `scripts/core-contract.sh` proves the requirement-free commands in a job with no docker binary, and each tag's install-e2e proves both install channels on fresh containers while pinning the tag under test. (#284, #288)

## [1.72.0] - 2026-09-10

### ✨ New Features

- **Snap + CloudSmith channels:** govard now ships as the `govard` snap (classic confinement, released to edge/beta/candidate/stable) and via CloudSmith APT/RPM/APK repos (`govard-deb`, `govard-rpm`, `govard-apk`), alongside the existing deb asset and npm/brew/GHCR channels. Eighteen `-beta.N` rehearsals hardened the pipeline before stable — Snap Store headless auth (keyring unlock + token scoping across step boundaries) and a monthly retention workflow keeping the last 5 versions per repo. (#261, #262–#281)
- **Shell completions in every artifact:** generated `completion/` scripts now ship inside the archives and deb/rpm/apk packages, covered by hermetic tests. (#248)
- **Windows channels deliberately dropped:** the Scoop bucket and WinGet publisher shipped in #250 were reverted — Govard is WSL2-only, so Windows users install inside WSL2 via `install.sh` or the APT repo instead of a native package that could never work. (#257)

### 🐛 Bug Fixes

- **WordPress fresh install actually installs:** the installer now defines `WP_INSTALLING` during bootstrap, without which WordPress silently skipped the installation step on fresh projects. (#258)

### 🔧 Release Pipeline

- **`install.sh` verifies checksums:** every download-then-use path checks sha256 against `checksums.txt` before `apt install` / extract, mirroring the npm postinstall gate. (#248)
- **install-e2e job:** each tag proves both install channels on fresh Ubuntu containers and asserts the reported version (pins the exact tag under test). (#248, #256)
- **Release snapshot on PR CI:** `goreleaser --snapshot` runs on every PR, catching pack/config issues (missing `--classic`, desktop deps) before a tag is burned. (#261)

## [1.71.2] - 2026-09-08

### 🔧 Release Pipeline

- **npm wrapper manifest:** adds the static `repository` pointer the Sigstore provenance check requires — v1.71.1 attested fine but the registry rejected the publish without it. No user-facing changes. (#244)

## [1.71.1] - 2026-09-08

### 🔧 Release Pipeline

- **npm publish attestation:** the `npm-publish` job gains the `id-token: write` permission its `--provenance` attestation requires — v1.71.0 shipped every channel except the npm wrapper, which this release completes. No user-facing changes. (#242)

## [1.71.0] - 2026-09-08

### ✨ New Features

- **Multi-channel distribution:** govard now ships everywhere users look — npm wrapper `@ddtcorex/govard` (thin installer resolving the matching binary), Homebrew tap `ddtcorex/tap/govard`, multi-arch GHCR image `ghcr.io/ddtcorex/govard`, and the `ddtcorex/setup-govard` GitHub Action for CI. `install.sh --source` gains a guard that reads the Go floor from `go.mod` and refuses PATH-shadowing installs. (#229, closes #228)
- **Git tag is the single source of truth:** releases bump nothing but the tag (+ this file). Go binaries default to `dev` with version injected at build time, desktop/npm metadata stamps from the tag in release scripts, docs use `<version>` placeholders, and the Go floor is read from `go.mod` — Dependabot keeps action majors moving. (#229)
- **Release pipeline hardened by beta rehearsals:** eight `-beta.N` rehearsals caught and fixed four real defects before stable — GHCR push auth, an unresolvable `login-action` ref, GoReleaser's local docker export, and cross-repo Homebrew tap push (now via dedicated PAT step). (#235, #236, #237, #238, #240, closes #234, #239)

## [1.70.3] - 2026-09-08

### 🐛 Bug Fixes

- **Proxy dnsmasq answers `*.test` locally:** the proxy `dnsmasq` command gains `--local=/test/` so `.test` is never forwarded upstream. Previously `-A` only synthesized A records while AAAA queries looped (container docker DNS → host resolved stub → back into the same dnsmasq) until timeout, stalling every dual-stack `*.test` lookup ~6s (`curl namelookup` 6.1s → 0.001s). `.test` is RFC 2606 reserved so never forwarding it is always safe. (#226, closes #225)

## [1.70.2] - 2026-09-04

### 🐛 Bug Fixes

- **`doctor --fix --dry-run` no longer deadlocks:** `confirmAction` now returns a non-interactive decline under `--dry-run` before reaching `pterm.DefaultInteractiveConfirm.Show`, which previously parked forever on `/dev/tty` (`fatal error: all goroutines are asleep - deadlock!`) when no TTY was present — piping stdin could never answer it. `pullRuntimeImages` gains the same missing dry-run short-circuit. Both prompts now print a `[dry-run] ...` message and exit cleanly instead of blocking. (#222, closes #219)
- **Config drift: `cache_version` and `services.search` now reconciled:** `CollectConfigDrift` / `SyncConfigDriftForTest` now detect and sync `stack.cache_version` drift and rename `stack.services.search` to the profile's search backend (e.g. `elasticsearch → opensearch`), matching the existing `search_version` handling — closes the secondary gap from #219 where a successful drift fix still left the profile partly un-converged. (#222)

## [1.70.1] - 2026-09-02

### 🐛 Bug Fixes

- **Audit stale phpstan cache:** `docker/audit/bin/glint` now heals a warm `phpstan` `resultCache` that references a deleted `var/deployer/releases/.../env.php` (`hash_file(): Failed to open stream` / `Could not read file`) by purging `VERSION_CACHE_DIR/phpstan` once and retrying, and `write_phpstan_config` emits `var/**/*` (recursive) instead of `var/*` so nested deployer releases never enter the cache. Contract tests `phpstan_stale_cache_is_healed` + `phpstan_excludes_var_deployer` (27 cases). Fixes warm-run `magelint: php 8.4 infrastructure failure` when a previously cached deployer release was later removed. (#217)

## [1.70.0] - 2026-09-01

### ✨ New Features

- **Verify real execution for 56 items:** `internal/verify/registry.go` now wires real `Run` for all `56` items (`P1 7` · `P2 14` · `P3 15` · `P4 12` · `P5 8`) via `execGovard` helper running `govard` from `ProjectRoot` (`cmd.Dir`, not `--project` flag), measuring duration, truncating excerpt to 500 chars and detecting JSON validity. `--plan` still short-circuits to `stub` via `runner` gate. (#215)

### 🐛 Bug Fixes

- **Verify hermetic test guard:** `internal/verify/exec.go` now short-circuits when `GOVARD_VERIFY_FAKE=1` or binary is a `*.test` artifact (`isTestBinary` via `os.Executable`/`os.Args[0]`), returning fake `Evidence{ExitCode:0}` instead of recursing into the test binary which hung `TestVerifyRunnerAllowDestructiveRequired` for 9m50s (pipeline `33431591555`). Tests set `GOVARD_VERIFY_FAKE=1` for phase 5/JSON runs; `make test` via host Go `~/go_dist/go/bin/go` 1.25.0 now PASS. (#215)

### ♻️ Refactor

- **Workspace mandatory rule:** `AGENTS.md` workspace root now documents host Go `~/go_dist/go/bin/go` (1.25.0) as canonical toolchain (not `docker run golang:1.25`) and `make test` as mandatory pre-push gate to avoid hermetic leaks and `/tmp` disk-quota false failures.

## [1.69.0] - 2026-08-31

### ✨ New Features

- **Executable QA Harness `govard verify`:** 5-phase registry (`56` items `P1 7` · `P2 14` · `P3 15` · `P4 12` · `P5 8`, Guard `READ-ONLY-REMOTE`/`DESTRUCTIVE-LOCAL`, `When isMagento2` → `46` for Laravel/Symfony/WordPress), runner with `P4-08` + `--allow-destructive` gates (`--plan` bypasses), writes `~/.govard/verify-runs/<ISO>-phaseN.json` (migrates `checklist-runs`), JSON schema frozen, Cobra `govard verify` (`--phase`, `--json`, `--plan`, `--allow-destructive`/`--yes`, `--lint-jobs`, `--timeout`, `--checks`, `--base`, `--remote`, `--project`) combines all phases into single JSON `phase: "all"` when `--json`, framework fallback via `DetectFramework`, docs in `docs/reference/cli-commands.md` (EN/VI) and `README`. Checklist markdown template removed — `govard verify` is the single source. (#213)

### ♻️ Refactor

- **Audit: remove magelint completely, use glint only:** `audit-magento` → `audit`, `govard-magelint` (`ghcr.io/ddtcorex/govard-magelint`) → `govard-glint` (`ghcr.io/ddtcorex/govard-glint`), `docker/audit/bin/magelint` kept as symlink for transition, `scripts/benchmark-magelint.sh` → `benchmark-glint.sh`, tests `audit_magelint_live_test.go` → `audit_glint_live_test.go`, docs and `govard-toolbox` synced. (#212)

## [1.68.0] - 2026-08-30

### ✨ New Features

- **Audit Lint Jobs Auto-Scaling & Diff Filtering:** `govard audit run --checks lint` now defaults `--lint-jobs min(nproc,4)` (4 on 12-core, clamped 2–8, was hardcoded 2) via `engine.AuditRunJobs()` — validated on `example-project` Brand 26 files `1878ms→1049ms` (-44% wall `5.6s→2.7s`, `phpcs 306→139`, `phpstan 1271→666`), Catalog warm stays `~1.6s`. `scope diff` now lints only changed files via `diff-files.txt` mounted as `GOVARD_LINT_DIFF_FILE` (`git diff --name-only --diff-filter=ACMRT <base>...HEAD` plus staged/unstaged vs `HEAD`, filtered to `php/phtml` under target, `vendor/generated/var/pub/media` excluded); empty diff of relevant files short-circuits as `passed` with `diff-empty` cache without launching the container (`3-5s` for 1 file vs `9m` full scan). Image `df1723a` (`af9271e`) rebuilt. Docs synced in `docs/reference/cli-commands.md` + `docs/workflows/audit.md` + `docs/vi/reference/cli-commands.md`.

## [1.67.0] - 2026-08-29

### ✨ New Features

- **Audit Image WPCS/Symfony Bundle:** `govard-magelint` Docker image now bundles `wp-coding-standards/wpcs` (`WordPress` standard) and `phpstan-symfony`/`phpstan-wordpress` alongside `magento/magento-coding-standard`, enabling native `WordPress`/`Symfony` lint without `PSR12` fallback (`CodingStandard WordPress/Symfony` via `govard audit run --checks lint --mode project`).
- **Config Drift Sync (`govard doctor --fix`):** `govard doctor` now detects drift `framework_version` (`2.4.6-p3→2.4.8-p4`), `stack.php_version` (`8.2→8.4`), `stack.db_version` (`10.6→11.4`), `stack.node_version` (`14→24`), `stack.search_version` (`7.10→3.0`) vs composer/profile; `govard doctor --fix` yq-updates `.govard.yml` (5 fields), `--dry-run` previews diff, `--commit` auto `git add && commit`. Includes `config_normalize`/`config_validate` drift helpers and `project.config.drift` check.

### 🐛 Bug Fixes

- **Audit Concurrency Queue:** `govard audit run` per-project lock (`~/.govard/audit/<projectId>/lock`) now queues (`waiting`) instead of `cancelled` for concurrent runs (fixes concurrent-run cancellation), plus `--scope diff --base auto` auto-detection (`git merge-base`/`gh pr view`) and `--allow-xdebug` guard.

## [1.66.0] - 2026-08-29

### ✨ New Features

- **Govard Lint for Laravel, Symfony and WordPress:** `govard audit run --checks lint --provider govard` now supports Laravel (`PSR12`, `laravel/pint`, PHP 8.1-8.4, `phpstan` level 5, `artisan` detection), Symfony (`Symfony` standard, `phpstan-symfony`, `bin/console` detection) and WordPress (`WordPress` standard, `wp-coding-standards/wpcs`, `phpstan-wordpress`, Bedrock `web/wp/wp-includes/version.php` support) in addition to Magento 2/Mage-OS. Lint runs via the Govard-owned `govard-lint` Docker image (multi-PHP 8.1-8.4) with `wp-coding-standards/wpcs`, `phpstan-symfony` and `phpstan-wordpress` bundled, `PSR12` fallback when native standard not yet bundled, `--mode project` only for these frameworks (`module`/`standalone` → helpful error `use --mode project`) and `COMPOSER_NO_BLOCKING`/`COMPOSER_NO_AUDIT` handling for `laravel/laravel:^11.0`/`^12.0` fresh installs.

### 🐛 Bug Fixes

- **8 Fresh-Install and DX Issues (185-192):** `govard shell -c` flag now exists (`Use: shell [-c <command>] [--]` with `--` passthrough), WordPress fresh install now waits for DB and runs `wp core install` via `wp-cli` fallback, `stack.php_version` bare major `6` → `6.x` latest minor (WordPress 6→8.3), `composer create-project` for Laravel 11/12 now pinned `^11.0`/`^12.0` with `--no-audit --no-blocking`, audit `provider govard` now resolves for Symfony/Laravel/WordPress via `AuditTargetResolver`, Magento 2 fresh-install docs and `audit lint` for all 4 frameworks (`docs/reference/frameworks.md` Audit Lint column + `docs/workflows/audit.md` per-framework examples).
- **Laravel Fresh-Install Advisory Blocking:** `COMPOSER_NO_BLOCKING=1` + `COMPOSER_NO_AUDIT=1` + `composer create-project --no-audit --no-blocking` prevents PKSA advisory blocking and `COMPOSER_NO_AUDIT` deprecation, golden snapshots and `bootstrap_laravel_test`/`bootstrap_fresh_install_test` updated.

## [1.65.0] - 2026-08-28

### ✨ New Features

- **Audit Reliability — Table Prefix & Adaptive Schema:** `ParseTablePrefix`/`InferTablePrefix`/`ResolveTablePrefix` (`app/etc/env.php` `db.table_prefix` + `SHOW TABLES LIKE '%url_rewrite'` inference, `<prefix>` placeholder) and `HasIsActive`/`IsActiveExists`/`HasIsActiveForTable` (`information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='<prefix>catalog_category_entity' AND COLUMN_NAME='is_active'`, `DATABASE()` not hard-coded `magento`) for Magento projects with optional `table_prefix` or missing `is_active` (fallback `level` only, verified on `example-project`). Supports host-first discovery `5s` `On DSH host curl --max-time 5 --connect-timeout 3 / Otherwise container curl` with `quick ≤15s deep ≤30s` and `Skipped: no 200 URL` fallback.

### 🛠 Improvements

- **Audit Speed Budget Preserved:** `AuditJobs min(nproc,4) clamp 2–4`, `LintIgnore pub/media 3.1G` (`quick` adds `vendor/dev/tests/lib/m2-hotfixes`), `maestro_perf_log_stats 2MiB bounded`, `trap single` — `example-project lint 127s→42s −85s 2.8→1.1MB`, `live 240s jobs2 warm` on `d326464`.

### 🐛 Bug Fixes

- Fixed `catalog_category_entity` `is_active` `1054 Unknown column` on installs with `level` only and bare `url_rewrite` table name on prefixed installs.

## [1.64.0] - 2026-08-25

### ✨ New Features

- **Govard-Native Magento Profiler:** `govard audit run --checks profiler --url https://shop.test/` captures a live Magento `csvfile` profile via a temporary FastCGI env (`MAGE_PROFILER=csvfile`) injected through the active web server (nginx/Apache/hybrid), guarded by a per-project `diagnostics` lease and restored automatically. Supports `--checks lint,profiler`, rerun-by-session with persisted profiler URL, and stores the CSV as `profiler/profile.csv` artifact. See `govard audit --help` and `docs/reference/cli-commands.md`.
- **Streaming Audit Progress & Colorized Findings:** `govard audit run` in `--format text` now streams Docker lint logs (phase start/end, cache state, magelint progress) as they happen by forwarding `StreamWriter` to both lint backends; `--format json` stays a single object on stdout for AI agents. TTY findings are colorized (cyan path, yellow rule, bold light-blue tool) and uncapped like `vendor/bin/phpcs`/`phpstan`; piped output stays plain and capped at 10.
- **Audit Media Guard:** analyzers now skip `pub/media` (user content) for speed; a name-only scan reports any `*.php|*.phtml|*.pht` found there as `M2-LINT-MEDIA` findings.

### 🛠 Improvements

- **Resilient Image Pulls:** `govard env up` and `govard env pull` now run `docker compose pull --ignore-buildable` and fall back per-image: a failed pull reuses a compatible local image when present, otherwise builds the Govard-managed image locally; third-party images without a local build still fail fast. Elasticsearch `search_version` minors now resolve to concrete upstream patches (e.g. `7.10 -> 7.10.1`, `8.11 -> 8.11.4`) and unknown minors fall back to `X.Y.0`.
- **Human-Readable Default Text Output:** `govard audit run|status|result|cleanup` without `--format json` now renders a compact text summary (status first, then scope/checks/errors/next steps) instead of raw struct dumps; failed/cancelled runs still render before exiting non-zero.

### 🐛 Bug Fixes

- `--mode` now validates against the full vocabulary (`auto`, `project`, `module_in_project`, `standalone`) and rejects typos like `--mode module` with `unknown audit target mode (valid modes: ...)` before target resolution; help text lists every mode via `types.AuditTargetModes()`.

### 📚 Documentation

- Consolidated `AGENTS.md` as the canonical agent instructions and mandated the superpowers workflow.
- Documented streaming `text` vs `json` behavior for AI agents and every `--mode` value in both English and Vietnamese references.

## [1.63.0] - 2026-08-20

### ✨ New Features

- **Govard-Native Magento Audit:** `govard audit run` lints Magento 2/Mage-OS projects, in-project `app/code`/`vendor` modules, and standalone modules against a Govard-owned, self-built multi-PHP (7.4, 8.0-8.5) Magelint image. Supports `--mode` (`auto`/`project`/`module_in_project`/`standalone`), `--php` version narrowing for standalone targets, `--lint-provider` for an explicit external CI gate (never an automatic fallback), reusable result caching, and exact rerun-by-session-id. See `govard audit --help` and `docs/reference/cli-commands.md`.
- `govard audit toolchain status|pull|build` manages the machine-wide lint image independently of any project.

### 🛠 Improvements

- WP-CLI installs are now version-aware, mirroring the Composer fast path: skips the download when the active `wp --version` already matches the version pinned for the detected WordPress major, actually enforces that pin instead of keeping a stale binary forever, and always confirms the active version rather than sometimes returning silently. Versioned phars now download from GitHub Releases (the wp-cli builds repository stopped publishing them); WordPress 7 is now covered by the version map.
- The Magelint image's CI build is now skipped when its embedded build context is unchanged since the last successful publish (a content-addressed cache tag plus a registry-side manifest copy) — cuts a routine release's image step from roughly an hour to seconds.

### 🐛 Bug Fixes

- `govard open db -e <env>` (and `db`, `snapshot`, `sync --db`) printed a misleading warning claiming credentials were read from a nonexistent `.env/env.php` path when a remote DB probe failed; it now names the configuration that was actually probed.
- `govard audit` compared the active PHP version profile-blindly: a project with a named profile overriding `stack.php_version` incorrectly reported a PHP mismatch.
- The Magelint image was missing the `gd` PHP extension required by every installable `magento/framework` release, failing standalone-mode Composer resolution across the whole PHP matrix.
- Composer downloads inside the Magelint image's `arm64` build (under QEMU emulation) now run serialized (`COMPOSER_MAX_PARALLEL_HTTP=1`) instead of the default 12-way parallel, fixing simultaneous SSL-handshake timeouts that had failed the multi-arch image publish.
- A lint backend's debug log file close error is now surfaced instead of silently discarded.

## [1.62.2] - 2026-08-12

### 🐛 Bug Fixes

- **`env up --profile default` Regression (v1.62.1):** The previous fix normalized the literal `"default"` flag value to `""` before checking whether an explicit `--profile` flag had been given at all, making an explicit `--profile default` indistinguishable from "no flag passed" and letting it fall through to the project registry's saved profile (e.g. resurrecting `upgrade` instead of resolving to the default). `--profile default` now returns the empty/no-profile sentinel immediately, overriding the registry as intended.

## [1.62.1] - 2026-08-12

### 🐛 Bug Fixes

- **`env up --profile default` Matched `config profile switch default`:** `ResolveEffectiveProfile`, the shared resolution point behind every `--profile`-aware command (`env up`, `db`, `frontend`, `init`, `observability`, `doctor fix`), passed the literal `"default"` flag value straight through instead of normalizing it to the empty/no-profile sentinel like `config profile switch` already did. This made `--profile default` stand up a separate, `-default`-suffixed compose file, containers, and volumes instead of reusing the real default environment.
- **Composer Version Re-Downloads on Every `env up`:** `ensureSpecificComposerVersion` only had a fast path for the literal versions `1`, `2`, `2.2`; any explicit patch/minor version (e.g. `2.9` resolving to `2.9.8`) re-downloaded `composer.phar` from getcomposer.org on every `govard env up`, even when the container already had that exact version installed. It now checks the container's active `composer --version` first.

## [1.62.0] - 2026-08-12

### ✨ New Features

- **On-Demand Magento Frontend Runtime:** `govard env up` now starts application infrastructure only for Magento 2/Mage-OS projects; frontend tooling starts explicitly with `govard frontend start`. Hyva projects get the theme-owned `browser-sync` plus Tailwind watchers; Luma projects get `grunt watch` with LiveReload exposed through Caddy. Both auto-inject their client script into real page loads via a dedicated HTML-injection proxy. `govard frontend stop`/`govard frontend logs` manage the frontend runtime independently of the application stack.
- **Versioned dnsmasq Image:** The dnsmasq proxy image now publishes a real version tag (parameterized by `ALPINE_VERSION`), matching every other bake target, instead of only floating `:latest`.

### 🛠 Improvements

- **Persistent Redis/Valkey and RabbitMQ Data:** Added explicit named volumes for redis/valkey and RabbitMQ, matching the existing db-data/search-data pattern, so `govard env down` + `env up` no longer silently wipes cache/queue data via orphaned anonymous volumes.
- Pinned Caddy, Mailpit, Portainer, and dnsmasq in the shared proxy stack to specific versions instead of `:latest`, so re-pulls stop leaving dangling images behind.
- `make test`/`make build` no longer regenerate `desktop/frontend/assets/styles.css` as a side effect; run `make build-frontend` explicitly after editing `styles-src.css`.

### 🐛 Bug Fixes

- **Dependabot Alert GHSA-fxqj-rqcc-2cmp:** Bumped the pinned postcss version (via yarn `resolutions`) to 8.5.26, the first release with a complete fix for the `sourceMappingURL` arbitrary `.map` file read.

### 📚 Documentation

- Added an `AGENTS.md` symlink to `CLAUDE.md` so Codex CLI picks up the same project conventions as Claude Code.

## [1.61.0] - 2026-08-10

### ✨ New Features

- **Dagster Framework Support:** Govard now detects Dagster projects and provides a dedicated Docker Compose blueprint with Dagster webserver, daemon, user-code, and PostgreSQL services. `govard bootstrap` supports cloning an existing Dagster project and `govard bootstrap --fresh` scaffolds a new project using the official Dagster CLI.

### 🔄 Refactors

- Further isolated framework-specific conventions and tests, keeping each framework's ownership boundaries explicit.

### 🐛 Bug Fixes

- **Release Changelog Range:** GoReleaser now resolves the previous stable tag before generating release notes, so prerelease tags do not truncate the stable release changelog.

### 📚 Documentation

- Documented the framework-isolation conventions used by the registry and its tests.

## [1.60.0] - 2026-08-06

### ✨ New Features

- **Django Framework Support:** Govard now fully supports Django projects: its own runtime config (configurable Python version, no PHP container), `manage.py`-based detection, a compose blueprint (Python web service + PostgreSQL), and a clone-only bootstrap (`pip install` + `manage.py migrate`). `govard db dump/import/connect/query` gained full PostgreSQL support alongside the existing MySQL/MariaDB path, generically derived from each framework's configured DB engine rather than hardcoded. Fresh installs scaffold via `django-admin startproject` inside a disposable container and patch the generated `settings.py`'s `DATABASES`/`ALLOWED_HOSTS`/`CSRF_TRUSTED_ORIGINS` against Govard's domain.
- **Mage-OS Support:** Added Mage-OS as a fully supported framework, reusing Magento 2's Docker image, blueprint, and Varnish stack, with its own DB credentials, `govard bootstrap --fresh`, and `govard upgrade` support.
- **CLI-Only Installs on Ubuntu 20.04:** Linux release packaging now splits into independent CLI and Desktop Debian packages. The installer automatically falls back to CLI-only when WebKitGTK 4.1 isn't available (e.g. Ubuntu 20.04), and a new `--cli-only` flag lets users opt into that path explicitly.
- **Beta Update Channel:** `govard self-update --channel beta` (persisted in `~/.govard/update-channel.json`) and a matching Stable/Beta toggle in Govard Desktop Settings let users opt into beta releases; both surfaces share the same channel state. `govard version` now prints the active channel when it isn't stable.

### 🔄 Refactors

- **Framework Registry Consolidation:** All 14 registered frameworks (Magento 1/2, OpenMage, Mage-OS, Laravel, Symfony, Drupal, WordPress, Shopware, CakePHP, PrestaShop, Next.js, Emdash, Django) are now self-contained: each owns its config, manifest, bootstrap, and (where applicable) fresh-install logic inside its own `internal/frameworks/<name>/` package instead of scattered central maps and switches in `internal/engine`/`internal/cmd`. Magento's two families (Magento 2/Mage-OS, Magento 1/OpenMage) share behavior through parent/child inheritance so family-wide changes no longer need duplicating per fork. Framework registration is now generated (`internal/frameworks/gen`) rather than hand-maintained, with a CI drift check. No intended behavior change; verified through the full golden-snapshot suite and real end-to-end `govard bootstrap --fresh` runs against Docker for every framework.
- Consolidated the CLI's and Desktop's duplicated "fetch GitHub latest release + compare versions" logic into `internal/updater`.

### 🐛 Bug Fixes

- **`sync --db` Hang on a Stopped Local Container:** `govard sync --db` could hang indefinitely against a stopped/missing local database container instead of failing fast; it now guards against this the same way `db import --stream-db` and `db dump/import -f` already did.
- **`sync --db` Silently Dropping Real Rows:** The sandbox-comment sanitizer regex matched any dump line containing both "999999" and "sandbox" anywhere, not just the intended `mysqlbinlog` artifact comment - since `mysqldump --extended-insert` packs many rows per line, real rows containing an ID like 999999 alongside a "sandbox" setting (e.g. a PayPal/Braintree config value) were silently dropped from the imported data. The pattern is now anchored to the actual comment delimiters.
- **`sync --db` Fails Late Instead of Fast:** A failed remote-credential probe used to silently fall back to generic default DB credentials and let the sync pipeline run anyway, surfacing a confusing error deep inside the transfer instead of the real cause up front.
- **`sync` Path Handling:** Forgetting `-p/--path` now warns explicitly instead of silently syncing the entire project root; a bare trailing positional argument is used as the path when `--path` wasn't set; and directory detection no longer misclassifies real destination directories that don't already exist locally (e.g. a new theme folder) as files.
- **Root-Owned Files on the Host (Django/Next.js):** Django and Next.js containers run as `root` for package installs, which could leave `__pycache__`/`.next` build cache root-owned on the host bind mount. Next.js's build cache is now isolated in a named volume; Django's container chowns the project directory back to the bind mount's real owner after install and defensively on every start.
- **PHP Entrypoint Aborting on a Failed `chown`:** On Docker Desktop for Mac, a `chown` refusal for a UID-mismatched path (e.g. nested `.git` from a Composer VCS package) used to abort the whole entrypoint under `set -e`, leaving `php-fpm` unreachable and `env up` timing out. The chown is now guarded so a failure just logs a warning.
- **Bind-Mount Ownership:** Bind-mounted project files are no longer chowned outside of startup, and bind-mount filtering is scoped correctly to that phase.
- **Volume-Empty Check Flakiness:** An uncached `alpine:latest` image's pull progress on stderr could get merged into stdout and break the numeric parsing used to detect an empty volume; only real stdout is parsed now.
- **macOS Self-Update 404:** `govard self-update` on macOS 404'd when detecting an installed `govard-desktop` binary, because GoReleaser never cross-built a Darwin `govard-desktop` archive for it. The release workflow now publishes that archive (and its checksum) alongside the `.pkg`.
- **Active Profile Reset by Unrelated Commands:** Commands that don't take `--profile` (`sync`, `lock generate/check`, `bootstrap`, `remote`, `tunnel`, `db` without `--profile`) used to feed an empty profile back into the project registry, silently wiping the profile `env up` would otherwise pick up.
- **Self-Update Staleness:** Removed a one-hour cache on the resolved latest-release tag for `govard self-update`, since it only risked installing a stale tag with no meaningful benefit for an explicit, infrequent command.
- Resolved open CodeQL code-scanning alerts (unchecked `Close()` errors, a zip-slip sanitizer pattern, overflow-prone capacity arithmetic) and pending Dependabot dependency vulnerabilities (`golang.org/x/crypto`, `golang.org/x/net`, `google.golang.org/grpc`, OpenTelemetry, `postcss`, `vite`/`esbuild`, `picomatch`).
- The installer's fallback `sudo apt-get update` now announces itself before running, consistent with every other `sudo` call in the install script.

### 📚 Documentation

- Rewrote `docs/developer/adding-a-framework.md` (and its Vietnamese mirror) to describe the framework registry's current architecture rather than its migration history, and to cover the parent/child inheritance mechanism used by the Magento families.

## [1.59.0] - 2026-07-21

### ✨ New Features

- **VSCode Integration:** Added a `govard vscode` command group (`php`, `composer`, `phpstan`, `phpcs`, `php-cs-fixer`, `phpunit`) that runs PHP tooling inside the project's container for editor use, resolving the project by walking up from the current directory rather than requiring an exact match like `govard tool`. Added `govard vscode setup [--global]` to auto-generate/merge the VSCode settings needed to point Intelephense, PHPStan, PHP CS Fixer, PHPCS, PHPUnit, and Xdebug at the container instead of the host: project scope writes `.vscode/settings.json` (PHP version, PHPStan path mapping, PHPCS coding standard auto-detected from `composer.json`, PHPUnit path mapping) and `.vscode/launch.json` (a ready-made "Listen for Xdebug" configuration); `--global` instead wires VSCode's user settings once for every project via small wrapper scripts under `~/.govard/bin`. Before wiring any setting group, `setup` checks whether the corresponding VSCode extension is actually installed (via its `extensions.json` manifest) and, if not, offers to install it via `code --install-extension` (`--yes` installs everything missing without asking). If a project has no `phpstan.neon`/`.dist` of its own, `setup` falls back to a `--level=0` default via `phpstan.options` in `.vscode/settings.json` instead of writing a git-tracked `phpstan.neon` at the project root — removed again automatically once the project gains its own config, so the project's real rules always win.
- **Magento 2 PHP Images Pinned to Alpine 3.19:** libxml2 >= 2.12 (shipped in Alpine 3.20+) enforces XSD Unique Particle Attribution strictly, which makes Magento 2's own `module-elasticsearch/etc/esconfig.xsd` fail schema validation and abort `indexer:reindex` in developer mode. Added a dedicated `php-magento2-base` Docker Bake target (PHP 8.1-8.4) that pins the upstream base image to `-alpine3.19` (verified to validate that schema cleanly) and used it as the base for the `php-magento2` image; every other framework's PHP image keeps tracking the regular, actively-patched floating Alpine tag.

### 🐛 Bug Fixes

- **Redundant Composer Install Corrupting Restored `vendor/`:** During Magento 2 bootstrap, a `composer install` failure (e.g. private-repo auth error) triggers a fallback that rsyncs `vendor/` from a remote. The subsequent `govard config auto` step then unconditionally re-ran `composer install` anyway, hitting the same failure again and potentially corrupting the just-restored `vendor/`, breaking the rest of bootstrap. Added a stateless check (`engine.VendorSatisfiesComposerLock`, comparing `composer.lock` against `vendor/composer/installed.json` for both Composer 1.x and 2.x formats) that skips the redundant install whenever `vendor/` already satisfies the lock, and now backs up `vendor/`/`composer.lock` before a risky install so a failure can't leave the project without a working `vendor/` at all.

## [1.58.0] - 2026-07-20

### ✨ New Features

- **PrestaShop Support:** Govard now auto-detects PrestaShop projects (via `config/defines.inc.php`) and applies framework-specific runtime defaults (PHP 8.1, MariaDB 10.11, no forced cache/search/queue). Adds a dedicated nginx blueprint template handling PrestaShop's friendly-URL product/category image rewrites, plus Docker Compose service wiring. `govard bootstrap` supports detecting and cloning/configuring an existing PrestaShop install (no fresh-install pipeline yet): it patches or fabricates `app/config/parameters.php` (reusing the remote's real encryption secrets and table prefix when available rather than generating fresh ones against a cloned database), points the shop's domain, SSL, and mail relay at the local govard environment, and syncs remote DB credentials automatically. `govard tool prestashop [command]` runs the PrestaShop CLI (Symfony console) inside the PHP container.

## [1.57.1] - 2026-07-17

### 🐛 Bug Fixes

- **`db sync` / `db import --stream-db` Progress Bar Accuracy:** The progress bar previously jumped to 100% as soon as bytes were streamed into mysql's stdin, even though mysql could keep committing for tens of minutes afterwards with no feedback. It also force-padded the counter to the pre-sync size estimate, which could show a false 100% next to a smaller real byte count, or silently freeze mid-transfer if the estimate undershot reality. The bar now tracks real bytes transferred independently of the estimate, caps the displayed percentage at 99% until the import process actually exits successfully, and stays alive through the finalize/commit phase (polling the target database's growing size) instead of being replaced by a disconnected spinner.

## [1.57.0] - 2026-07-17

### ✨ New Features

- **Custom Nginx/Apache Config Extension Point:** Added `.govard/nginx/custom/*.conf` and `.govard/apache/custom/*.conf` as new project extension directories. Files placed there are mounted read-only into the web server container and included directly inside the rendered `server {}` block (nginx) or `<VirtualHost>` block (Apache), so extra directives no longer require replacing Govard's entire generated nginx/Apache config. Both directories are fingerprinted alongside `.govard/docker-compose.override.yml`, so the next `env up` auto-re-renders when their contents change.

## [1.56.0] - 2026-07-15

### ✨ New Features

- **RabbitMQ CLI Shortcut:** Added `govard rabbitmq` (aliased under `govard env rabbitmq`), mirroring the existing `redis`/`varnish` command shape: `status` and `queues` run against `rabbitmqctl` inside the container, `cli` passes through arbitrary `rabbitmqctl` commands, and standard Docker Compose maintenance commands (`ps`, `logs`, `stop`, `start`, etc.) are supported.
- **Automatic Magento 2 AMQP Configuration:** `govard config auto` now configures Magento 2's AMQP connection (`setup:config:set --amqp-*`) automatically when `stack.services.queue: rabbitmq` is set, the same way it already auto-configures Redis cache/session backends.

### 🐛 Bug Fixes

- **RabbitMQ Guest-User Loopback Restriction:** RabbitMQ refuses `guest`/`guest` AMQP logins from anywhere but loopback by default. Since the PHP container reaches `rabbitmq` over the `govard-net` Docker network (not loopback), this previously meant any AMQP connection attempt failed with `ACCESS_REFUSED`. Fixed by mounting a `rabbitmq.conf` with `loopback_users.guest = false`, staged the same way as the existing Varnish VCL.

## [1.55.1] - 2026-07-15

### 🐛 Bug Fixes

- **Xdebug Crashes on PHP 8.1-8.4:** `docker/php/debug/Dockerfile` now installs Xdebug `3.4.5` for PHP 8.1-8.4 instead of `3.5.3`. The 3.5.x line has a crash bug in its rewritten debugger.c: a real debug client connection combined with internal-function-call breakpoint checks (e.g. exception breakpoints) segfaults in `zend_get_executed_lineno()`. PHP 8.5 has no 3.4.x release, so it stays on `3.5.3` and remains exposed until Xdebug ships a fix.

### 📚 Documentation

- Overhauled SEO for the docs site (govard.ddtcorex.com): unique title/description frontmatter on all EN/VI pages, an auto-generated sitemap.xml covering every resolved route, canonical/hreflang links between EN/VI page pairs, and Open Graph/Twitter Card/JSON-LD tags with an on-brand social preview image.

## [1.55.0] - 2026-07-15

### ✨ New Features

- **Custom Xdebug Version:** Added `stack.xdebug_version` to `.govard.yml`, letting projects override the PECL Xdebug version installed in the `php-debug` service instead of Govard's recommended default. Setting it forces a local image build (the version is baked into the image), since the override doesn't match any published `-debug` tag.

### 🐛 Bug Fixes

- **Xdebug Segfaults on Alpine:** Added a `ulimits.stack` override (8MB) to the `php-debug` service. Alpine/musl's default ~80KB thread stack, combined with Xdebug's native stack usage per call and `xdebug.start_with_request=yes`, could overflow and segfault on ordinary recursive PHP calls instead of raising a normal PHP error.
- **PHP 8.x Xdebug Compatibility:** `docker/php/debug/Dockerfile` now pins Xdebug to `3.5.3` for all PHP 8.x builds (previously installed whatever `pecl install xdebug` resolved to as "latest," which was not reproducible and could resolve to a build untested against a newer PHP release).

### 🔧 Maintenance

- **Blueprint Lifecycle:** Incremented internal `BlueprintVersion` to **1.46**, triggering automatic environment re-renders so existing `php-debug` services pick up the new stack ulimit.

### 📚 Documentation

- Documented `stack.xdebug_version` in the configuration reference (English and Vietnamese).
- Documented when to bump `BlueprintVersion` in `CLAUDE.md`.

## [1.54.7] - 2026-07-13

### ✨ New Features

- **Framework-Agnostic Container Skip Flag:** Renamed `bootstrap`'s `--skip-up` flag to `--no-up` for consistency with the other `--no-*` scope flags (`--no-db`, `--no-media`, `--no-composer`, `--no-admin`, etc). `--skip-up` is no longer accepted.

### 📚 Documentation

- Documented `--no-up` in the CLI commands reference (English and Vietnamese).

## [1.54.6] - 2026-07-09

### ✨ New Features

- **Elasticsearch/OpenSearch Host Access:** Projects with `stack.services.search` set to `elasticsearch` or `opensearch` are now automatically reachable from the host at `http://<project-domain>:9200`. Reuses the same Caddy Host-header routing that already serves each project's HTTPS domain, so no extra configuration or per-project port is needed.

### 📚 Documentation

- Documented the new `:9200` host-access behavior and the one-time `govard env up` re-render required for pre-existing projects (`docs/reference/configuration.md`, `docs/workflows/ssl-and-domains.md`).

## [1.54.5] - 2026-07-07

### 🛠 Improvements

- **Multi-Arch Docker Images:** `make images`/`make push` now build through a Buildx Bake wrapper that provisions a multi-platform builder and targets `linux/amd64,linux/arm64` on macOS hosts, fixing Govard image builds on Apple Silicon.
- **Local Image Architecture Fallback:** `govard doctor --fix`, `govard env images pull`, and `govard up` now detect locally cached Govard images built for the wrong architecture (e.g. an amd64 image on a Darwin/arm64 host) and rebuild them locally instead of failing at container start.

### 🐛 Bug Fixes

- **PHP Entrypoint UID Remap:** Fixed the PHP container entrypoint to re-enter as root before remapping the `www-data` UID/GID, preventing sudo failures once the original `www-data` UID no longer resolves.
- **Project Path Resolution:** Compose file paths and project registry lookups now resolve symlinks before comparison, preventing duplicate or mismatched project entries when a project path is accessed via a symlinked directory.

### 🔧 Maintenance

- **Dependabot Removal:** Removed the unused Dependabot configuration file.

## [1.54.4] - 2026-06-24

### 🐛 Bug Fixes

- **macOS Source Builds:** Fixed macOS source desktop builds by explicitly linking the `UniformTypeIdentifiers` framework.

### 🔧 Maintenance

- **Dead Code Removal:** Removed unused types and functions in desktop preferences (`ReadDesktopSettings`) and remote sync helpers (`SyncInput`).
- **Tests Cleanup:** Removed skipped integration tests for database snapshots that required running Docker containers.

## [1.54.3] - 2026-06-16

### 🛠 Improvements

- **Composer Compatibility:** Removed redundant project-level audit bypass configuration. Global composer config already handles this setting, and project-level config may fail when mounted as read-only.

## [1.54.2] - 2026-06-15

### 🛠 Improvements

- **Profile Shift Detection:** Improved detection logic to treat empty configuration values as "use profile default" rather than triggering a false shift. This prevents unnecessary reconfiguration when partial or default configs are used.
- **Base Version Comparison:** Profile shift now compares base versions (ignoring patch suffixes like `-p9` vs `-p10`), preventing false positives between Magento security patches.

### 🐛 Bug Fixes

- **Non-Interactive Mode:** Fixed issue where `ConfigureMagento` was called unnecessarily in non-interactive mode even when no profile shift was detected.

### 🔧 Maintenance

- **Dead Code Removal:** Removed the `patchMagentoElasticsearchSchemaForLibxml` function that was never called in production.
- **Enhanced Test Coverage:** Added tests for empty value handling in profile shift detection.

## [1.54.1] - 2026-06-04

### ✨ New Features

- **Magento Tuning Prompt:** Added interactive prompt asking user before running Magento auto-configuration during `env up`. Users can now choose whether to run tuning or skip it.
- **Profile Switch Warning:** Added warning message after profile switch to remind users to restart the environment.

### 🛠 Improvements

- **Simplified Profile Switch:** Profile switch now only switches the profile without auto-starting the environment. Users run `govard env up` manually after switching.
- **Framework-Agnostic Tuning Flag:** Renamed `--skip-magento-tuning` to `--no-tuning` to be framework-agnostic.
- **Profile Shift Detection:** Fixed false profile shift detection when config file doesn't have a `profile:` field. Now uses registry's Profile instead.

### 🐛 Bug Fixes

- **Missing Warning on Default Profile Switch:** Fixed issue where warning was not shown when switching from default (empty) profile to a named profile.

### 📚 Documentation

- Updated CLI commands documentation with `--no-tuning` flag.
- Updated Vietnamese CLI commands documentation.

## [1.54.0] - 2026-06-03

### ✨ New Features

- **Global Services Section:** Added comprehensive documentation for built-in services (Mailpit, PHPMyAdmin, Portainer) with CLI shortcuts (`govard open mail`, `govard open db`, `govard open portainer`).
- **WordPress Support:** Added WordPress compatibility checks and WP-CLI installation during bootstrap.
- **Vietnamese Documentation:** Complete Vietnamese translations for getting started, reference guides, workflows, and FAQ sections.
- **Enhanced Profile Display:** Profile information is now shown in `profile` and `status` commands with improved formatting and feedback.
- **Previous Profile Handling:** Profile switching now tracks and handles previous profile state for better environment transitions.

### 🛠 Improvements

- **Profile Switch Feedback:** Improved feedback when switching to the default profile.
- **Lock File Update:** Deferred lock file updates to allow proper profile shift detection.
- **Documentation Sync:** Updated workflow documentation and wiki sync automation.

### 🐛 Bug Fixes

- **Profile Shift Detection:** Fixed issue where profile shift was not detected due to premature lock file updates.

### 📚 Documentation

- Added Global Services documentation section to README.md.
- Complete Vietnamese documentation across 10+ files.
- Updated CLI commands reference with Global Services section.
- Enhanced workflow documentation for remotes, sync, SSL, and desktop app.

## [1.53.1] - 2026-06-02

### ✨ New Features

- **Profile Switch Command:** `govard config profile switch <name>` to switch between environment profiles. Profiles are persisted per-project in `~/.govard/projects.json`.
- **Profile Clear Command:** `govard config profile clear` to reset to default profile.
- **Profile Display:** Shows active profile when running `env up/start/restart`.

### 🔄 Refactors

- **Profile Resolution:** Profile priority: `--profile` flag > project registry (last-used) > empty (default).
- **Subprocess Output:** Profile switch now runs `govard env up` as subprocess to show full startup output.

### 🐛 Bug Fixes

- **Duplicate Success Message:** Fixed duplicate success message when profile switch starts environment.
- **Profile Tuning Prompts:** Fixed profile tuning prompts not showing proper output.

### 📚 Documentation

- Updated CLI commands documentation with profile switch/clear commands.
- Updated configuration reference with profile commands.
- Updated design spec.

## [1.53.0] - 2026-06-01

### ✨ New Features

- **Custom Projects Without PHP:** Added ability to create custom framework projects without requiring a PHP container. Users can now select "none" as the PHP version during init, allowing for stacks that don't need PHP (e.g., pure Node.js projects).

### 🔄 Refactors

- **Database Configuration:** Replaced `DBType` with `Services.DB` in the configuration structure to streamline database service management. Updated all internal functions, methods, and tests to use the new `Services.DB` field.
- **CLAUDE.md Creation:** Created a comprehensive project documentation file (CLAUDE.md) to replace AGENTS.md, providing clear instructions for AI coding agents working in the govard codebase.

## [1.52.0] - 2026-05-29

### ✨ New Features

- **GitHub Actions CI/CD:** Added GitHub Actions workflow for deploying documentation to Cloudflare Pages.
- **Comprehensive Documentation:** Added complete documentation for frameworks, remote management, SSL, and Govard Desktop app.
- **Next.js Fallback:** Added fallback to yarn when npx/npm is missing for Next.js bootstrap.

### 🐛 Bug Fixes

- **Wiki Sync:** Fixed kebab-case filename preservation for correct GitHub Wiki URL matching.
- **Header Styling:** Multiple header styling improvements for desktop and mobile.
- **PHP-FPM:** Fixed Symfony environment by running php-fpm as remapped user.
- **Shopware:** Resolved directory permissions and correct domain mapping.
- **Container Security:** Fixed file permission errors for custom host UIDs.
- **Sitemap:** Updated change frequencies from quarterly to yearly.

### 🛠 Improvements

- **CI/CD:** Updated Cloudflare Pages deployment to use npx instead of wrangler-action.
- **Bootstrap:** Added best-effort CLI error ignoring and console output silencing.

## [1.51.1] - 2026-05-18

### ✨ New Features

- **Database Table Prefix Support:** Added comprehensive support for custom database table prefixes in Magento 1, Magento 2, and OpenMage environments, including a robust `SafeTablePrefix` helper function and a safe fallback to `demo_`.
- **Symfony Bootstrap Automation:** Implemented conditional execution of Doctrine commands (database creation and migrations) based on `composer.json` dependency detection, ensuring smoother onboarding for Symfony projects.

### 🛠 Improvements

- **Testing Infrastructure:** Added detailed unit and integration tests covering database table prefix handling, Symfony bootstrap conditional detection, database credentials, remote metadata, and migration synchronization.

## [1.51.0] - 2026-05-15

### ✨ New Features

- **Elasticsearch Support:** Added Elasticsearch support to framework configuration and incremented internal blueprint version for automated environment updates.
- **Profile Shift Detection:** Implemented proactive profile shift detection with user confirmation and integrated infrastructure cleanup to prevent container corruption during environment transitions.

### 🛠 Improvements

- **Profile Management:** Refactored engine apply logic to remove default profile assignments, ensuring more predictable environment identity.
- **Compose Orchestration:** Integrated project profiles into compose file path resolution for improved isolation.
- **Magento Lifecycle:** Hardened the Magento composer installation process and improved package dependency management with automated relaxation and composer compatibility checks.

### 📦 Dependencies

- Updated all Go packages and pinned dependencies to their latest versions.

## [1.50.0] - 2026-05-13

### ✨ New Features

- **Service Defaults:** Updated default infrastructure versions across all blueprints:
  - **PHP:** Bumped to **8.5**
  - **Valkey:** Bumped to **9.0** (replacing Redis defaults)
  - **Varnish:** Bumped to **8.0**
  - **RabbitMQ:** Bumped to **4.2**
  - **OpenSearch:** Bumped to **3.0**
- **Composer Security:** Replaced the generic `/root/.composer` volume mount with granular mapping of `auth.json` and `config.json` from the host. This prevents configuration leakage and ensures better isolation between the host and container environments.

### 🛠 Improvements

- **Remote Resolution:** Simplified remote environment resolution logic. Removed rigid auto-aliasing for custom remote names, providing more predictable behavior and better support for non-standard environment labels.

## [1.49.6] - 2026-05-04

### 🛠 Improvements

- **Search Engines:** Increased `indices.query.bool.max_clause_count` to **10240** in Govard blueprints for both Elasticsearch and OpenSearch services to prevent `too_many_nested_clauses` errors during complex search operations.
- **Blueprint Lifecycle:** Incremented internal `BlueprintVersion` to **1.41**, triggering automatic environment re-renders to ensure existing environments receive the updated search engine settings.

## [1.49.5] - 2026-04-22

### 🛠 Improvements

- **Diagnostics Engine:** Enhanced `govard doctor` and environment validation logic.
- SSH Agent: Now treats an "empty" agent (connected but no identities) as a healthy state, preventing unnecessary warnings.
- Multi-language Support: Refactored SSH agent responsiveness checks to use exit codes instead of English string matching, ensuring compatibility with non-English locales.
- Validation Bypass: Implemented a short-circuit for "advisory" profile sync warnings in `custom` and `generic` projects to avoid obstructive recommendations for non-standard frameworks.

## [1.49.4] - 2026-04-22

### ✨ New Features

- **Node.js Integration:** Implemented a robust "Hybrid" Node.js versioning strategy for all PHP containers.
- Pre-baked standard Node.js, NPM, Yarn, Grunt, and Gulp into the base PHP images for instant availability.
- Added dynamic Node.js version switching in `entrypoint.sh` that automatically downloads and installs the exact version specified in `.govard.yml` if it differs from the image default.
- Added `NODE_VERSION` environment variable propagation to all PHP services.

### 🛠 Improvements

- **Blueprint Lifecycle:** Incremented internal `BlueprintVersion` to **1.40**, triggering automatic environment re-renders to apply new Node.js environment variables.
- **Image Optimization:** Cleaned up redundant Node.js installation logic in `php-magento1` and `php-magento2` images as they now inherit from the centralized base image.

### 🐛 Bug Fixes

- **Environment:** Fixed missing Node.js/NPM environment in PHP containers for projects using the `custom` framework or non-Magento stacks.

## [1.49.3] - 2026-04-20

### 🐛 Bug Fixes

- **Magento Auto-Configuration:** Fixed an issue where `govard config auto` would return silently without performing any actions if no profile or PHP version shift was detected. The command now correctly forces a re-configuration of the environment as intended by the user.
- **Database Robustness:** Refactored the proactive search host fix SQL logic to safely handle empty databases or databases with custom table prefixes using MySQL `IF()` condition guards, preventing failures during initial project bootstrap or environment reset.

### 🚀 Improvements

- **CLI Orchestration:** Enhanced the internal subcommand runner to automatically propagate the current environment profile (`--profile`) to all nested CLI invocations, ensuring consistent behavior across complex, multi-profile development setups.

## [1.49.2] - 2026-04-17

### ✨ New Features

- **Magento Operations:** Added `magento_operation` to the framework manifest table list for improved synchronization control.
- **Environment Lifecycle:** Implemented automatic Magento cache cleanup and dependency synchronization triggered by PHP version or profile shifts.

### 🔄 Refactors

- **Database Credentials:** Centralized database credential management and introduced support for custom database configurations via remote settings.
- **Magento Shift Logic:** Optimized Magento profile shift detection and refined associated cleanup workflows.
- **Code Hygiene:** Standardized internal engine formatting and improved error handling across core test suites.

### 🧪 Testing

- **Integration Tests:** Standardized integration test tagging with `integration` build tags for `magento_shift` and `volume_check` suites.

## [1.49.1] - 2026-04-15

### 🐛 Bug Fixes

- **Remote Synchronization:** Injected `RSYNC_OLD_ARGS=1` environment variable to ensure backward compatibility with `rsync` versions >= 3.2.4 by disabling the strict `--protect-args` default behavior, resolving path quoting failures during file and media sync operations.

## [1.49.0] - 2026-04-15

### ✨ New Features

- **Apache Configuration:** Added `index.php` rewrite rules and explicit `PATH_INFO` support for legacy Magento 1 environments.
- **Magento 1 Support:** Improved environment bootstrap logic and path resolution for legacy framework versions.
- **Configuration Registry:** Externalized framework configuration into a centralized JSON manifest and migrated synchronization logic to a high-performance engine-based provider.
- **Composer Management:** Implemented profile-aware raw configuration loading and dynamic Composer patch version resolution for improved stack accuracy.

### 🛠 Improvements

- **Environment Infrastructure:** Incremented internal `BlueprintVersion` to **1.39**, triggering automatic re-renders for improved Apache compatibility.
- **Security & Permissions:** Standardized file and directory permissions using a new bootstrap security package and implemented defense-in-depth shell injection protection for all database queries.

### 🔄 Refactors

- **Core Conventions:** Consolidated all hardcoded project naming, binary conventions, file permissions, and path constants into a new centralized `conventions` package.
- **Dynamic Paths:** Replaced static path definitions with dynamic `WorkDir` and `HomeWWWData` variables across the engine and Docker configurations for improved portability.

## [1.48.2] - 2026-04-14

### ✨ New Features

- **Apache Configuration:** Added shared Apache handling for legacy `index.php/` path patterns, including explicit `PATH_INFO` support so Magento 1 environments can use "pretty" URLs without dropping route segments or triggering 403 errors.

### 🛠 Improvements

- **Blueprint Lifecycle:** Incremented internal `BlueprintVersion` to **1.39**, triggering automatic environment re-renders to ensure existing Apache environments receive the new rewrite rules.

## [1.48.1] - 2026-04-11

### ✨ New Features

- **Profile Registry:** Implemented a new JSON-based profile registry (`profiles.json`) for dynamic framework and Magento version resolution, replacing hardcoded logic with a flexible, externalized configuration for improved technical accuracy.

### 🛠 Improvements

- **Framework Compatibility:** Unified and refined technical profiles for Laravel, Symfony, WordPress, and Drupal to ensure consistent local development environments across all supported stacks.
- **Legacy Support:** Optimized metadata mapping for legacy framework versions to maintain backward compatibility while transitioning to the new registry system.

## [1.48.0] - 2026-04-10

### ✨ New Features

- **Inter-Project Connectivity:** Implemented opt-in cross-project networking via a new `linked_projects` field in `.govard.yml`. Projects that declare dependencies are selectively restarted to join the network of a newly started service, replacing the disruptive global container restart approach.

### 🛠 Improvements

- **Volume Naming:** Standardized all Docker volume names to use hyphens (`-`) instead of underscores (`_`), aligning with the existing `-data` pattern used across core blueprints.
- **phpMyAdmin:** Pinned the phpMyAdmin service image to `5.2.2` for improved build reproducibility and stability.

### 🔄 Refactors

- **Testing Infrastructure:** Removed the real-environment integration test suite and all associated Makefile targets to reduce coupling to live Docker environments and streamline CI.

## [1.47.2] - 2026-04-10

### ✨ New Features

- **Runtime Host Sync:** Implement cross-project runtime host synchronization and inject Govard Root CA into PHP containers for seamless SSL connectivity between projects.

### 🔄 Refactors

- **Testing Infrastructure:** Refactored blueprint rendering tests to use `engine.RenderBlueprint` and centralized home directory management for improved test isolation and stability.

## [1.47.1] - 2026-04-10

### 🔄 Refactors

- **Core Engine:** Consolidated Magento engine logic, removed unused frontend modules, and pruned legacy test helpers for improved maintainability.

## [1.47.0] - 2026-04-09

### ✨ New Features

- **Migration Orchestration:** Added automated database volume migration support for Warden and DDEV during `govard init` via new `db clone-volume` command.
- **Smart Magento Config:** Detect and force-override "locked" Magento core config keys (`base_url`, `cookie_domain`, `offloader_header`) in `app/etc/env.php` to match local environment.
- **Interactive SSH Auth:** Proactive SSH public key detection and automated deployment when authentication fails during remote operations.

### 🛠 Improvements

- **Volume Hygiene:** Pre-create Docker volumes with official Compose labels to prevent warnings and improve environment stability.
- **Doctor Fix Fallback:** `govard doctor --fix` now supports local image building if pulling a runtime image fails.

## [1.46.1] - 2026-04-09

### 🐛 Bug Fixes

- **Magento Docker Images:** Resolved persistent build failures and runtime errors in Magento 1 and 2 environments. Implemented a robust, version-aware dependency installation strategy that uses a pinned stable legacy version (**v1.101.1**) for Magento 1 to ensure full compatibility with PHP 5.6/7.0.
- **PHP Dockerfiles:** Fixed global `npm` installation permission issues by enforcing the `--unsafe-perm` flag across all PHP-based Docker images.
- **Build Stability:** Optimized memory management during container image builds by disabling Zend allocation and using specific PHP configuration flags to prevent segmentation faults during heavy dependency resolution.

## [1.46.0] - 2026-04-09

### ✨ New Features

- **Bootstrap Interruption:** Added skippable subcommand execution during the `bootstrap` process. Users can now skip non-critical tasks (like large database imports or initial file syncs) by pressing **Ctrl+C** without terminating the entire command.
- **Granular Media Sync:** Introduced granular media synchronization modes (`minimal`, `none`, `all`). This allows for more precise control over asset transfers during bootstrap and sync operations, significantly reducing onboarding time for media-heavy projects.

### 🛠 Improvements

- **Sync Optimization:** Consolidated and standardized synchronization exclusion logic across Magento, WordPress, and Laravel. Implemented a robust set of wildcard patterns for cache, temporary, and junk files to improve sync performance and reduce network overhead.
- **Sync UX:** Replaced tactical `pterm` spinners with high-visibility standard info and success logs in the `sync` command to prevent terminal output collisions and provide a more stable progress overview.
- **Installer Robustness:** Enhanced the unified installer with improved binary conflict detection and more descriptive feedback during dependency verification.

### 🔄 Refactors

- **Media Sync Strategy:** Transitioned the media synchronization logic from a simple boolean flag to a granular, string-based mode system across all core command families and the Desktop backend bridge.
- **Magento Sync Logic:** Removed the legacy "catalog media" sync mode in favor of the new granular `minimal` mode, simplifying the synchronization workflow for Magento developers.

### 🐛 Bug Fixes

- **PHP Dockerfiles:** Added the `--unsafe-perm` flag to global `npm install` commands in PHP Dockerfiles to resolve permission issues when building images as non-root users.
- **Composer Performance:** Disabled Zend memory allocation for Composer operations in PHP Dockerfiles to prevent memory-related crashes during heavy dependency resolution.
- **Docker Bake:** Formally registered `php-magento1` and `php-magento1-debug` targets in `docker-bake.hcl` for improved build observability and lifecycle management.

## [1.45.1] - 2026-04-08

### 🐛 Bug Fixes

- **PHP Image Build:** Fixed `icu-data-full` package resolution by using a dynamic `apk search` instead of a hardcoded conditional. This ensures compatibility across all Alpine-based PHP images where the package name may vary.

## [1.45.0] - 2026-04-08

### ✨ New Features

- **Magento 2:** Implemented automated **LiveReload** support for Magento 2 via port mapping and `env.php` injection, enabling real-time frontend updates during development.
- **Magento 1 / OpenMage:** Added `magerun` alias support and enabled dedicated runtime images for legacy Magento 1 and OpenMage projects.
- **Apache:** Increased `LimitRequestLine` and `LimitRequestFieldSize` to **16384** in standard Apache blueprints to support large session headers common in complex ecommerce environments.
- **Varnish:** Added a service readiness check with transient crash tolerance and updated ACL configuration for improved startup reliability.

### 🛠 Improvements

- **Environment Lifecycle:** Incremented internal `BlueprintVersion` to **1.35**, triggering automatic environment re-renders to apply the latest Apache and Varnish infrastructure optimizations.
- **Composer:** Updated the default Composer version to the latest stable release for all new project initializations.

### 🐛 Bug Fixes

- **Varnish:** Enhanced service startup behavior to prevent false-negative readiness failures when using custom ACL configurations.

## [1.44.5] - 2026-04-07

### ✨ New Features

- **Diagnostics:** Set `GOVARD_ASSUME_YES=true` environment variable when the `-y` / `--yes` flag is enabled during `init`, ensuring consistent non-interactive behavior for internal diagnostic checks.

### 🐛 Bug Fixes

- **Environment:** Use architecture-aware Mailpit download URLs in the installer to prevent rate limiting and ensure compatibility across different CPU architectures.
- **Diagnostics:** Safely ignore the return value of `os.Setenv` during initialization to prevent unnecessary execution failures in environments with restricted environment variable access.

## [1.44.4] - 2026-04-06

### 🚀 New Features

- **Performance:** Optimized Composer version management by pre-baking common binaries (`1`, `2`, `2.2`) into the PHP image, significantly reducing environment startup time for standard projects.
- **Composer:** Implemented an intelligent, verified fallback download mechanism for arbitrary point releases (e.g., `2.7.2`) specified in `stack.composer_version`.

### 🛠 Improvements

- **Blueprint Lifecycle:** Incremented internal `BlueprintVersion` to `1.28`, triggering automatic environment re-renders to ensure all projects receive the latest configuration optimizations and infrastructure fixes.
- **CI/CD:** Hardened the integration test suite by enforcing non-interactive mode (`-y`) for all `govard init` calls, preventing pipeline hangs in non-TTY environments.

### 🐛 Bug Fixes

- **Environment:** Resolved a blueprint rendering issue where empty `volumes` mappings caused Docker Compose schema validation failures.

## [1.44.3] - 2026-04-06

### 🛠 Improvements

- **Diagnostics:** Improved database version preservation logic. `doctor --fix` now respects user-defined DB versions even when they don't match framework defaults, preventing unintended overwrites and data corruption.
- **Diagnostics:** Added `GOVARD_ASSUME_YES=true` environment variable to auto-confirm `doctor --fix` changes, improving support for automation and CI/CD pipelines.
- **Diagnostics:** `govard doctor` now displays warnings for database version mismatches against recommendations while avoiding automated upgrades for explicit user-defined configurations.

### 🐛 Bug Fixes

- **Environment:** Fixed logic separation between version checks and profile synchronization in the `doctor` command.
- **Testing:** Updated integration tests to be compatible with the new "Clean Config" behavior.

## [1.44.2] - 2026-04-06

### 🔄 Refactors

- **Configuration:** Implemented "Clean Config" persistence. Redundant default values (PHP, Node, DB versions, and capabilities) are now omitted from `.govard.yml` to streamline configuration and improve portability.

### 🛠 Improvements

- **Diagnostics:** Upgraded `doctor --fix` with **multi-pass execution loops**. Related cascades (e.g., changing a profile resulting in missing Docker images) are now resolved comprehensively in a single command run.
- **Diagnostics:** Enhanced PHP version preservation logic. `doctor --fix` now respects manual PHP configurations when a specific framework version profile is not found.
- **UI/UX:** Removed incorrect "out of sync" warnings in `doctor` when using manual version overrides on default frameworks.

## [1.44.1] - 2026-04-06

### 🐛 Bug Fixes

- **Environment:** Fail fast when PHP container exits during startup verification to avoid redundant checks.
- **PHP Runtime:** Avoid self-remap failures for users with UID 1001 by adjusting the permission handler.

## [1.44.0] - 2026-04-06

### ✨ New Features

- **Documentation:** Migrated documentation from `/docs` to `/wiki` and added automated wiki synchronization workflow.

### 🛠 Improvements

- **Environment:** Enhanced proxy verification by ensuring the PHP runtime is fully ready before execution.

## [1.43.0] - 2026-04-04

### ✨ New Features

- **Frameworks:** Added full support for the **Emdash** framework, including runtime configuration, bootstrap patching, and dynamic container execution targets.

### 🔄 Refactors

- **Bootstrap Engine:** Implemented **staged project initialization** to support frameworks that require empty directories during the initial bootstrap phase.
- **Environment Core:** Modularized the environment startup logic with **dependency injection** and added project identity uniqueness validation for improved stability.

## [1.42.2] - 2026-04-03

### 🐛 Bug Fixes

- **Warden Migration:** Fixed configuration noise where the `capabilities` field was incorrectly included as an empty object (`capabilities: {}`) in `.govard.yml`. It is now omitted unless explicitly configured.
- **Remote Policy:** Improved nil-safety in the capability engine to prevent potential pointer dereferences when `capabilities` is unset.
- **Integration Tests:** Corrected struct-to-pointer mismatches in multiple test suites related to remote configuration refactoring.


## [1.42.1] - 2026-04-03

### ✨ New Features

- **Remotes:** Added interactive SSH port configuration to the `remote add` command, ensuring users are prompted for non-standard ports during environment onboarding.
- **CLI:** Reordered `remote add` interactive prompts to follow a more logical connection flow: `host` -> `user` -> `port` -> `path`.

## [1.42.0] - 2026-04-03

### ✨ New Features

- **Configuration Audit:** Introduced the `project.config.audit` diagnostic check to proactively identify legacy configuration patterns and provide automated migration guidance.

### 🛠 Improvements

- **Standardized Configuration:** Transitioned to a service-centric configuration model where all infrastructure components (Database, Cache, Search, Queue) are defined within the `stack.services` block.
- **Automated Legacy Migration:** Enhanced `doctor --fix` to automatically and safely migrate legacy `.govard.yml` files, mapping old `db_type` and feature flags to the new standardized model.
- **Optimized Configuration Layout:** Standardized the logical field ordering in `.govard.yml`, prioritizing `web_root` and web server versions at the top of the file for better clarity.
- **Refined Doctor UX:** Improved interactive diagnostic feedback; skipping optional fixes is now reported as `INFO` (Skipped) instead of `ERROR`, resulting in a cleaner and more accurate health summary.

### 🧹 Cleanup

- **Codebase:** Removed all legacy backward-compatibility mapping logic for old configuration keys, ensuring a clean and modern engine architecture.

## [1.41.0] - 2026-04-03

### ✨ New Features

- **Performance:** Parallelized domain resolution checks during environment startup with configurable timeouts (3s default), significantly reducing wait times for projects with multiple domains.
- **Engine:** Introduced `ComposerVersion` field in runtime profiles with intelligent auto-detection logic to ensure the correct Composer version is always available in the PHP container.
- **Diagnostics:** Improved `govard doctor --fix` with automatic project profile synchronization and repository directory health repairs.
- **Auto-Tune:** Introduced non-interactive initialization via `govard init --yes` and `govard bootstrap --yes` for seamless environment containerization.
- **UX:** Integrated interactive remote environment prompting during bootstrap when no staging/dev remotes are configured.

### 🛠 Improvements

- **Search Engines:** Normalized search engine image tagging strategy (Major.Minor) and implemented dynamic build version resolution for Elasticsearch and OpenSearch in `docker-bake.hcl`.
- **UI/UX:** Replaced the legacy `deps` command with proactive synchronization warnings during bootstrap and automated `doctor` repairs for a more streamlined developer experience.

### 🔄 Refactors

- **CLI:** Removed the redundant `deps` command and consolidated dependency management logic into the `doctor` and `bootstrap` workflows.
- **Core:** Refactored domain verification to use concurrent workers for faster local resolution checks.

## [1.40.4] - 2026-04-02

### ✨ New Features

- **Installer:** Added automatic `cloudflared` detection and installation support in `install.sh`. It now automatically downloads and installs the latest `.deb` package on Linux and uses Homebrew on macOS.

### 🛠 Improvements

- **Installer:** Interactive prompts in `install.sh` now default to "Yes" (`Y/n`), allowing users to proceed by simply pressing Enter.
- **Installer:** Streamlined the installation process by removing redundant SSL trust calls, as they are already handled by the service initialization.

## [1.40.3] - 2026-04-01

### ✨ New Features

- **Database:** Implemented human-readable progress tracking (MB/GB) for database import and synchronization operations.
- **Bootstrap:** Added a silent command execution helper (`runGovardSubcommandSilent`) to suppress verbose terminal output during idempotent setup steps like admin user creation.
- **Tunnel:** Added explicit documentation and CLI help notes regarding the `cloudflared` binary installation requirement.

### 🛠 Improvements

- **Synchronization:** Refactored shell quoting logic into the engine package and improved `rsync` error handling with proactive permission fix suggestions for Magento 2.

## [1.40.2] - 2026-04-01

### ✨ New Features

- **Configuration:** Implemented framework-specific default `chown_dir_list`. These defaults are now implied and omitted from `.govard.yml` unless explicitly overridden by the user, leading to cleaner configuration files.

## [1.40.1] - 2026-04-01

### ✨ New Features

- **Diagnostics:** Added a new `host.govard.registry` doctor check to automatically detect and repair project registry directory corruption.

### 🛠 Improvements

- **Project Registry:** Refactored `ProjectRegistryPath` to use the centralized `GovardHomeDir` helper for consistent environment resolution.

### 🐛 Bug Fixes

- **phpMyAdmin:** Supported both hyphenated (`-`) and underscored (`_`) container naming patterns for automated configuration.
- **phpMyAdmin:** Improved internal database hostname resolution in the generated PHP configuration.

## [1.40.0] - 2026-04-01

### ✨ New Features

- **Snapshots:** Added remote database and media snapshot support with bidirectional transfers, remote listing, and production safety guards.

### 🛠 Improvements

- **Performance:** Optimized domain verification by replacing per-domain checks with a bulk API call to the proxy, reducing latency.

### 🐛 Bug Fixes
- **Desktop:** Resolved startup failures on Ubuntu 24.04 by persisting AppArmor user namespace restrictions via `sysctl`.

## [1.39.0] - 2026-03-31

### ✨ New Features
- **Tunnel:** Added framework-agnostic HostHeader support to Cloudflare tunnels via Caddy proxy aliases.
- **Portainer:** Added pre-configured admin password and improved snapshot creation logging.
- **Project Management:** Added support for listing and safely deleting orphaned Docker projects.

### 🛠 Improvements
- **Testing:** Consolidated all quality checks and tests under a single `make test` command.

### 🐛 Bug Fixes
- **Tooling:** Added follow-redirects and insecure flag to `n98-magerun` download command.

## [1.38.0] - 2026-03-31

### Added
- Multi-framework support for `govard upgrade` (Magento, Laravel, Symfony, WordPress).

### Changed
- Bumped Wails from 2.11.0 to 2.12.0.
- Improved Desktop UI contrast and vertical alignment for buttons.

### Fixed
- Fixed Mailpit email delivery configuration (added mandatory `-t` flag).
- Fixed CHANGELOG.md formatting issues from previous release.

## [1.37.3] - 2026-03-31

### 🐛 Bug Fixes

- **Mailpit Communication**: Added the mandatory `-t` flag to `sendmail_path` in the standard PHP configuration. This resolves an `InvalidArgumentException` in Symfony Mailer (used by Magento, Shopware, Laravel, etc.) and ensures reliable email delivery to Mailpit.

## [1.37.2] - 2026-03-30

### 🛠 Improvements

- **Release Automation**: Significantly improved the automated changelog generation in `.goreleaser.yml` to eliminate redundant bullet points and improve commit categorization.
- **Improved Grouping**: Commits using the `refactor:` prefix are now correctly grouped under the **Improvements** section.
- **Documentation Visibility**: Re-enabled the **Documentation** section in release notes by refining the global exclusion filters.
- **Changelog Hygiene**: Cleaned up the `chore:` exclusion list to only target release-specific commits.

## [1.37.1] - 2026-03-30

### 🐛 Bug Fixes

- **Nested Vendor Sync**: Resolved a bug where a nested `vendor/vendor` directory was created when fallback synchronization was triggered during project bootstrap.
- **Improved Directory Detection**: Significantly enhanced the `sync` command's directory detection logic to correctly handle `--path` arguments even if trailing slashes are omitted.

### 🔄 Refactors

- **Testing Infrastructure**: Exported internal bootstrap and synchronization types to facilitate robust unit testing across project packages.

## [1.37.0] - 2026-03-30

### ✨ New Features

- **Automated Upgrade Pipelines**: Introduced dedicated upgrade workflows for Magento, WordPress, Laravel, and Symfony, enabling seamless version transitions within the environment.
- **Project Sync Status Tracking**: Implemented persistent tracking for synchronization status, providing better visibility into out-of-date remote data.
- **Improved Project Resolution**: Refactored internal project path resolution logic to handle complex symlinked and non-standard directory structures more reliably.
- **Composer Cache Configuration**: Added the `COMPOSER_CACHE_DIR` environment variable to all base configurations, ensuring optimized dependency persistence across container rebuilds.

### 🛠 Improvements

- **Blueprint Lifecycle**: Incremented internal `BlueprintVersion` to 1.27, triggering automatic environment re-renders to ensure all projects receive the latest configuration optimizations.

## [1.36.0] - 2026-03-29

### ✨ New Features

- **Desktop Auto-Update Notifications**: Implemented a comprehensive notification system for the desktop application to alert users when a new version is available.
- **Project Deletion**: Added the ability to delete projects directly from the Desktop UI with safety confirmation and backend cleanup.
- **Visual Sync Progress**: Introduced a dedicated UI module for remote synchronization with real-time progress bars and a live terminal console.
- **OS Terminal Support**: Integrated support for launching native OS terminals for service shells and remote operations.
- **Git Branch Visibility**: The dashboard now displays the active Git branch for each project in the environment details.
- **Desktop Doctor**: Added a `doctor` command to the Desktop app for automated troubleshooting and health checks.

### 🛠 Improvements

- **Project Selection Flow**: Refined the onboarding and project selection experience for better clarity and speed.
- **Sync Log Throttling**: Implemented event throttling for synchronization logs to improve UI responsiveness during high-volume data transfers.
- **Installer Compatibility**: Enhanced the system installer to support a wider range of Linux distributions and environment configurations.
- **Production Lock ID**: Switched the Desktop application's single-instance lock to a stable production identifier.

### 🔄 Refactors

- **Remote Configuration Management**: Implemented a new `RemoteConfigMap` type for deterministic YAML marshaling and priority-based sorting of remote environments.
- **UI Style Consolidation**: Removed redundant Tailwind CSS base styles and reset configurations, shifting to a more flexible and lightweight vanilla CSS architecture.
- **Project Name Normalization**: Standardized internal project naming conventions to ensure consistency across CLI and Desktop modules.

## [1.35.0] - 2026-03-28

### ✨ New Features

- **Real-time Desktop Logs**: Re-engineered the desktop log streaming engine to support carriage returns (`\r`). This enables real-time progress bar animations and spinner updates in the Desktop UI, providing immediate visual feedback for long-running synchronization tasks.
- **Enhanced Database Probing**: Extended the remote environment probe to support `MYSQL_` prefixed environment variables in `.env` files. This improves compatibility with Symfony, ensuring seamless database credentials resolution.

### 🛠 Improvements

- **Optimized Environment Actions**: The Desktop dashboard now automatically includes `--force-recreate` and `--remove-orphans` flags for all "Start" and "Restart" actions, ensuring a clean and predictable environment state.
- **Streamlined Sync Workflow**: Defaulted all automated "Pull" and "Sync" actions to use the `--yes` flag to bypass interactive prompts in background tasks. Removed the redundant "Assume Yes" option from the UI modals for a cleaner experience.

## [1.34.1] - 2026-03-28

### 🐛 Bug Fixes

- **Desktop Auto-Restart**: Fixed an issue where the desktop application failed to restart seamlessly after an update on Linux due to the `SingleInstanceLock`. The app now correctly yields the lock and relaunches via `gtk-launch` to preserve dock integration.
- **Update UI Alignment**: Fixed the flex alignment of the "Installing..." button in the desktop settings pane.

## [1.34.0] - 2026-03-28

### ✨ New Features

- **Store Domain Management**: Enhanced the `domain list` command with sorted tables and clear distinction between primary and extra domains for multi-store Magento environments.
- **Improved Onboarding UX**: Added explicit framework version selection (e.g., Magento 2.4.7, Laravel 11) to the project onboarding flow, ensuring the stack is correctly tuned from the start.

### 🛠 Improvements

- **Desktop Stability**: Implemented automatic panic recovery for desktop bridge proxies, preventing the application from crashing due to unexpected backend errors.
- **Image Fallback Engineering**: Refactored the local image fallback logic into the core engine, improving the reliability of environment startups in offline or air-gapped scenarios.

### 🔄 Refactors

- **Unified Synchronization Options**: Consolidated the legacy `sanitize` and `excludeLogs` options into a single, high-performance `--no-noise` flag for both CLI and Desktop sync operations. This simplifies the interface while providing more robust data protection and smaller transfer sizes.


## [1.33.0] - 2026-03-27

### ✨ New Features

- **Smart Data Synchronization**: Introduced the `--no-noise` flag for `bootstrap` and `sync` commands. It automatically excludes ephemeral data (caches, logs, sessions, and media thumbnails) for Magento, Laravel, and WordPress, drastically reducing transfer volume.
- **Centralized Credential Management**: Transitioned to using the global `~/.composer/auth.json` on the host, eliminating project-level `auth.json` files and stopping automatic `.gitignore` modifications for better security and hygiene.
- **Advanced Debugging**: Integrated Xdebug routing for Apache environments and added Varnish bypass logic for active debug sessions.

### 🛠 Improvements

- **Database Stream Compression**: Implemented automatic `gzip` streaming for all remote database transfers. This reduces network bandwidth usage by 80-90% during synchronization projects.
- **High-Performance SQL Sanitization**: Refactored the SQL sanitization engine using fast-path string matching, significantly reducing CPU overhead and memory usage during database imports.
- **SSH Transfer Tuning**: Standardized on the `aes128-ctr` cipher for remote operations and disabled redundant SSH-level compression to maximize throughput on high-speed networks.
- **Intelligent Progress Tracking**: Enhanced database import progress bars to distinguish between compressed file sizes and logical database volume for more accurate ETAs.

### 🐛 Bug Fixes

- **Stream Integrity**: Resolved edge cases involving data corruption during piped database dumps by ensuring atomic stream handling and proper gzip detection.

## [1.32.0] - 2026-03-27

### ✨ New Features

- **Automated Remote Selection**: `bootstrap` and `sync` commands now automatically prioritize `staging` then `dev` environments if not specified.
- **Blueprint Inspection**: New `blueprint` command for enhanced environment fingerprinting and template review.
- **Lock UX Enhancements**: Added `lock diff` command and `--update-lock` flag to `env up` for easier dependency tracking.
- **Compose Hygiene**: Introduced background cleanup for stale Docker Compose files and a new `env cleanup` command to manage directory saturation.

### 🛠 Improvements

- **Intelligent Update Notifier**: Refined update checks to suppress redundant warnings for development and pre-release builds.
- **Doctor Diagnostics**: Enhanced `govard doctor` with new checks for Docker Compose storage health.

### 🐛 Bug Fixes

- **CLI Stability**: Resolved various minor edge cases in command execution and internal configuration layering.

## [1.31.0] - 2026-03-27

### ✨ New Features

- **Comprehensive Web Server Support**: Introduced new Nginx and Apache templates with improved asset management and framework bootstrapping.
- **OpenMage Support**: Added dedicated support for the OpenMage framework and adjusted Magento 1 media paths.
- **Magento Cron Support**: Added `cronie` and `crond` to the PHP container for automated cron task execution.

### 🛠 Improvements

- **Nginx Backend Resolution**: Standardized PHP backend resolution and enhanced Varnish support across all web server modes.
- **Dashboard UI Refinement**: Modernized the desktop dashboard environment list using CSS Grid and optimized color contrast for status indicators.
- **HTTPS & TLS Enhancements**: Improved HTTPS detection for Magento 1 and added configurable TLS policies for local development domains.

### 🐛 Bug Fixes

- **Header Cleanup**: Removed redundant `X-Forwarded-Proto` directives for cleaner protocol detection.
- **Test Stability**: Enhanced integration test coverage and adjusted assertions for blueprint content verification.

## [1.30.0] - 2026-03-26

### ✨ New Features

- **Command Aliases**: Introduced command aliases and shortcuts for improved CLI usability, allowing users to run `up`, `down`, `ps`, and `logs` as top-level shortcuts.
- **Enhanced Service Management**: Added new flags and Portainer integration to the `svc` command for better observability of global services.

### 🛠 Improvements

- **DB Command Refactor**: Refactored `db` command flags for consistency. The `--no-pii` shorthand is now `-P`, and `--sanitize` is introduced as a `-S` alias.
- **Improved Help Output**: Enhanced help output by dynamically filtering compose flags and adding Govard-specific options.
- **Documentation Restructuring**: Restructured and consolidated documentation into broader topics for better navigation and clarity.
- **Framework Detection & Config**: Simplified framework detection logic and added profile-based config loading for more flexible environment setups.

## [1.29.0] - 2026-03-25

### ✨ New Features

- **Interactivity Control**: Introduced the `-y, --yes` flag for `bootstrap` and `sync` commands. In non-interactive environments (CI/CD), these commands now require the `--yes` flag to proceed, preventing unexpected hangs.
- **Improved Headers**: Redesigned all CLI headers with a bold, blue-boxed style and standardized vertical margins for better focus and readability.
- **Elasticsearch Alias**: Added the `opensearch` hostname alias to the `elasticsearch` service in blueprints to ensure backward compatibility for projects expecting the OpenSearch hostname.

### 🛠 Improvements

- **Bootstrap Flow**: Reordered the bootstrap execution flow to display the full synchronization plan review *before* starting environment containers, giving users a clear overview of the intended operations.
- **Sync Plan Visibility**: The synchronization plan review now explicitly lists endpoints, scopes (files, media, db), risk assessment, and detailed rsync/shell steps.
- **Sync Progress UI**: Integrated a new live-scrolling 10-line window for `rsync` progress during file and media synchronization, providing better real-time feedback without overwhelming the terminal.
- **Single File Sync**: Improved `--path` handling in `sync` to correctly distinguish between single files and directories, ensuring precise `rsync` behavior.
- **Non-Interactive Self-Update**: The `self-update` command now intelligently skips heavy system dependency checks when running in CI/non-interactive mode.

### 🐛 Bug Fixes

- **Integration Test Stability**: Resolved multiple test hangs in CI by enforcing the `--yes` flag and disabling terminal color (`NO_COLOR=1`) for consistent assertion matching.
- **Varnish CI Path Fix**: Corrected Varnish VCL path references in integration tests to align with the decentralized engine storage architecture.
- **Rsync Path Sanitization**: Correctly handles trailing slashes in sync operations to prevent duplicated subdirectories when syncing specific paths.

## [1.28.1] - 2026-03-24

### Fixed

- **SSH Key Mounting**: Fixed an issue where SSH keys from the host were missing in the container when a safe SSH configuration copy was being used.
- **Architectural Update**: Incremented internal blueprint version to ensure all project environments automatically receive the SSH mounting fix during the next `env up`.

## [1.28.0] - 2026-03-24

### Added

- **CLI Flag `--force-recreate`**: Added to `govard env up` and `govard svc up` commands, allowing users to force container recreation.
- **Apache Hybrid Mode Improvements**: Configured essential Apache modules (`mod_alias`, `mod_remoteip`, `mod_expires`, etc.) and added `X-Backend-Server: apache` header for easier debugging of hybrid environments.

### Improved

- **Global Nginx Proxy Support**: Updated all Nginx framework templates to include `fastcgi_param HTTPS 'on';`, ensuring correct HTTPS detection for all project types when running behind Govard's reverse proxy.
- **Service Management**: `govard svc up` now correctly parses additional arguments and always runs in detached mode (`-d`).
- **Magento 1 Bootstrap**: `RunMagento1SetConfigSQL` now sets `web/secure/offloader_header` to `X-Forwarded-Proto`, ensuring Magento 1 trusts the forwarded protocol header from Govard's proxy — a prerequisite for correct HTTPS detection.

## [1.27.0] - 2026-03-24

### Added

- **phpMyAdmin Database Access**: Database containers are now connected to the `govard-proxy` network, enabling phpMyAdmin (`pma.govard.test`) to directly reach all running project databases without additional configuration.
- **Magento 1 HTTPS Fix**: The `magento1.conf` Nginx template now includes `fastcgi_param HTTPS 'on';` so Magento 1 correctly identifies HTTPS requests behind Govard's Caddy reverse proxy, eliminating infinite redirect loops.
- **Composer Version Config**: Added `composer_version` field to `.govard.yml` stack config, allowing projects to pin a specific Composer version (e.g. `2.2`, `2`, `latest`).

### Improved

- **Auto Composer Downgrade**: Govard automatically selects Composer 2.2 LTS for projects running PHP < 7.2.5 when `composer_version` is not explicitly set, preventing plugin-blocking errors on legacy stacks.
- **DB Import Validation**: Improved `db import` command to correctly validate flag combinations (`--drop`, `--local`) and restrict incompatible options (`--no-noise`, `--no-pii`).

### Fixed

- **Self-Update CI Safety**: Avoided system dependency checks in non-interactive/CI environments to prevent test hangs and improve `TestSelfUpdateAutoConfirmViaEnv` reliability.

## [1.26.0] - 2026-03-24

### Added

- **Enhanced Magento 1 Support**: Dedicated bootstrap logic for Magento 1 / OpenMage with automated `local.xml` generation, admin user creation, and base URL configuration. Added support for `--no-noise` and `--no-pii` flags in Magento 1 database dumps.
- **Improved Mailpit Persistence**: Added a dedicated `mail_data` volume to the global Mailpit service and configured the `mail` network alias for reliable internal mail routing.

### Changed

- **Blueprint Architecture Standardizing**: Refactored blueprints to centralize shared service definitions (Redis, Varnish, RabbitMQ, etc.) into unified includes for better consistency.
- **Blueprint Version Update**: Updated internal blueprints to version 2 (V2 architecture) with optimized networking.

### Improved

- **Caddy Stability**: Enabled `--resume` flag for the global Caddy proxy, ensuring routes persist across container or host restarts.
- **Self-update Robustness**: Improved dependency installation checks and error handling in the `self-update` command.

### Fixed

- **Network Isolation**: Fully isolated PHP and Database networks from the global `govard-proxy` to resolve hostname conflicts and improve security.
- **Mail Connectivity**: Fixed mail routing issues by using `host-gateway` for the `mail` alias in all project environments.

## [1.25.0] - 2026-03-23

### Added

- **Optimized Self-Update**: The `govard self-update` command now includes automated system dependency checks (Linux-specific), post-update global service refreshes, and SSL trust verification, ensuring a consistent state after upgrades.
- **Debian Package Priority**: On Ubuntu/Debian, `self-update` now prioritizes using `.deb` packages for better dependency management and parity with the installation script.

### Fixed

- **Mail Server Connectivity**: Resolved an issue where PHP containers were isolated from the global Mailpit service, causing mail sending failures in projects like Magento 2.
- **Database Networking**: Added `govard-proxy` network to database services in blueprints for consistent phpMyAdmin access.
- **Magento 1 Credentials**: Restored the default database password in Magento 1 blueprints.

## [1.24.0] - 2026-03-23

### Added

- **Global HTTP Redirect**: Implemented a global 308 Permanent Redirect from port 80 to 443 in the Caddy proxy. All `.test` and `.govard.test` domains (including Mailpit and phpMyAdmin) now force HTTPS by default.
- **Zero-Config Installer**:
    - Automatic detection and installation of `libnss3-tools` (certutil) and `libwebkit2gtk-4.1-0` on Linux.
    - Post-installation hooks: Automatically starts global services (`svc up`) and configures SSL trust (`doctor trust`) for a "Green Lock" experience immediately after install.
    - Pipe compatibility: Optimized `install.sh` for `curl | bash` execution with `/dev/tty` redirection for interactive prompts.
- **WordPress Remote Support**: Added dedicated SSH-based database credential probing and site URL auto-correction for WordPress projects.
- **Framework Detection**: Added WordPress to the default list of auto-detected frameworks.

### Improved

- **Bootstrap Hygiene**: The `bootstrap` command now defaults to `--remove-orphans`, ensuring a clean environment state without requiring manual flags.
- **Package Integrity**: Elevated `libwebkit2gtk-4.1-0` and `libnss3-tools` to mandatory dependencies in the `.deb` package for seamless offline installation.
- **phpMyAdmin Reliability**: Switched to permanent directory-based mounting for the project registry, resolving "stale data" issues in phpMyAdmin.
- **Remote Shell Robustness**: Improved remote command execution with `bash -l` login shell invocation and `sh` fallback.
- **Database Tooling**: Added Gzip compression for `db dump` output and removed environment restrictions for the `--local` flag.

### Fixed

- **Installer Path Resolution**: Fixed a `BASH_SOURCE` edge case in `install.sh` when executing via pipes.
- **PHPMyAdmin Visibility**: Resolved inode-related search failures in phpMyAdmin by using more stable Docker volume configurations.

## [1.23.0] - 2026-03-23

### Added

- **Independent Monitoring Flags**: Separated `--no-noise` (`-N`) and `--no-pii` (`-S`) flags. They are now independent and can be used individually or together to fine-tune database synchronization and dumps.
- **Canonical Remote Name Display**: The CLI now consistently resolves and displays the canonical remote name (from `remotes` config) in all output messages, even when using aliases or environment names.

### Improved

- **Bootstrap & Sync Visibility**: Added clear, immediate `INFO` messages at the start of `bootstrap` and `sync` operations to provide instant feedback on the source, destination, and scope of the action.
- **Remote DB Dump Feedback**: Database dump operations now explicitly include the target remote file path in the success message for better traceability.

### Fixed

- **Remote Path Expansion**: Fixed an issue where paths starting with `~/` were not expanded on remote servers due to shell quoting. Introduced a `quoteRemotePath` helper to safely handle home-relative paths.
- **PHPMyAdmin Visibility**: Resolved a race condition where `pma.govard.test` would not show project databases after a fresh `bootstrap` or `env up`. Implemented an explicit active project refresh in the verification stage.
- **Remote Identity Resolution**: Refactored `ensureRemoteKnown` to consistently resolve and return the confirmed remote name across all CLI commands.

## [1.22.1] - 2026-03-21

### Added

- **Local Image Build Fallback**: Govard now automatically attempts to build missing Docker images from embedded blueprints if pulling fails.
- **Dependency-Aware Image Building**: Implemented a resolution algorithm for local image builds that correctly handles parent-child image dependencies.

### Changed

- **Command Refactoring**: Centralized Docker Compose execution logic in the `engine` package for better maintainability and consistency.
- **Standardized CLI Signature**: Unified `RunE` signatures and context handling across various command implementations.
- **Bootstrap Stability**: Improved Magento bootstrap reliability by clearing generated code and simplifying autoloader generation.
- **Log Management**: Refined log tailing and follow logic in `env logs` commands for more predictable behavior.

### Fixed

- **Composer Workflow**: Removed the `-o` (optimize) flag from `composer dump-autoload` in development flows to align with development best practices and resolve test failures.
- **Documentation Paths**: Corrected documentation links and existence checks in test suites.

## [1.22.0] - 2026-03-20

### Added

- **Snapshot Compression**: Database snapshots are now automatically compressed using Gzip, reducing disk usage by 70-90%.
- **Enhanced Tunnel Management**:
  - Added `tunnel stop` and `tunnel status` commands.
  - Automatic base URL update/revert for all frameworks when a tunnel starts or stops.
- **Database Operations**:
  - New `db top` command for real-time database process monitoring.
  - Real-time progress bar for database imports (`db import`, `bootstrap`) and `sync` operations.
- **Project Testing Integration**:
  - New `test` command with subcommands for `phpunit`, `phpstan`, `mftf`, and `integration` tests.
  - Standardized container execution and user resolution across all test types.
- **Log Service Filtering**: `govard env logs` now supports an optional `<service>` argument to stream logs from a specific service only.
- **Capability Scopes**: Added `cache` capability for remote environments to explicitly allow/deny Redis operations.

### Changed

- **Redis Command Refactoring**: Migrated `redis` command to a structured subcommand pattern: `redis cli`, `redis flush`, and `redis info`.
  - Added support for both Redis and Valkey providers.
  - Added remote execution support for Redis commands via SSH.
- **Debug Command Refactoring**: Migrated `debug` command to a structured subcommand pattern: `debug on`, `debug off`, `debug status`, and `debug shell` (inspired by Warden).

### Fixed

- **Proxy Networking**: Remedied an issue where framework-specific compose overrides (such as `magento2/services.yml`) accidentally detached the `web` service from the `govard-proxy` network, resulting in 502 Bad Gateway errors.
- **Undefined References**: Fixed multiple lint errors and unreachable code in `bootstrap`, `debug`, and `open` commands by exporting and unifying container execution helpers.

## [1.21.1] - 2026-03-20

### Fixed

- **Visual Assets**: Updated the desktop application icon to use the new branding logo in the Linux package.

## [1.21.0] - 2026-03-20

### Added

- **Sync Data Obfuscation Flags**: Implemented `--no-noise` (`-N`) and `--no-pii` (`-S`) flags for `govard sync` and `govard bootstrap`.
  - `--no-noise`: Excludes ephemeral/noise tables (cron schedules, caches, sessions, logs) from `mysqldump`.
  - `--no-pii`: Excludes sensitive/PII tables (customers, orders, passwords, etc.) and implies `--no-noise`.
  - Supports framework-specific table lists: Magento 2, Laravel, and WordPress.
- **Sync Shortcut Flags**: Added `-s` / `-d` as short aliases for `--source` / `--destination` in `govard sync`.
- **Smart Remote Name Resolution**: `--source`, `--destination` (sync) and `--environment` (bootstrap) now resolve remote name aliases automatically (e.g. `-s dev` → matches a remote named `development`, or any remote whose name normalizes to `dev`).
- **SSH Agent Diagnostics**: `govard doctor` now checks SSH agent connectivity and reports the number of loaded keys with remediation guidance.
- **Secure SSH Config Mounting**: SSH config files with overly broad permissions are now copied to a safe temporary file with restricted permissions (`0600`) before mounting into containers, preventing SSH warnings in remote operations.
- **Magento Search Auto-fix**: Bootstrap now automatically configures the search engine host and port (`es`, `opensearch`) from container labels, and unblocks read-only Elasticsearch/OpenSearch indices to prevent post-install search failures.

### Changed

- **Sync Endpoint Display**: Removed redundant "environment" field from remote/sync endpoint summaries. Environment context is now derived from the remote name itself.
- **Bootstrap Examples Updated**: Updated `-e` flag description in help text to clarify it accepts remote name aliases.

### Fixed

- **GoReleaser Changelog Grouping**: Refined changelog group configuration in `.goreleaser.yml` for cleaner release notes.

## [1.20.0] - 2026-03-19


### Added

- **Enhanced Database Dump Flags**: Replaced `--exclude-sensitive-data` with `--no-noise` (`-N`) and `--no-pii` (`-S`) flags for `govard db dump`.
  - `--no-noise`: Excludes ephemeral tables (cron, cache, session, logs, etc.).
  - `--no-pii`: Excludes PII/sensitive tables (customers, orders, etc.) and implies `--no-noise`.
- **Locale Auto-detection**: Implemented automatic locale detection for `govard deploy` in Magento 2 projects when the `--locales` flag is omitted.
- **Magento 1 / OpenMage Improvements**:
  - Secure bootstrap with randomly generated 32-hex crypt keys in `local.xml`.
  - Automated post-clone setup (base URL configuration and admin user creation).
  - Remote database credential probing from `local.xml` via SSH.
- **Desktop Application Enhancements**:
  - New theme support with **Dark Mode**.
  - Added "Run in Background" preference and standard Quit functionality.
  - Refactored service action buttons to be icon-only with detailed tooltips.
- **Comprehensive Documentation**: Added dedicated documentation files for all supported frameworks (Laravel, Symfony, Drupal, WordPress, Shopware, CakePHP, Next.js).
- **SVG Logo**: Updated project logo to a modern SVG format.

### Changed

- **Go Version Upgrade**: Updated project Go requirement to **1.25.0**.
- **Linter Evolution**: Upgraded `golangci-lint` to **v2.11.3** and modernized configuration.
- **Refined Documentation**: Major updates to `README.md` and CLI command references.

### Improved

- **Database Reliability**: Enhanced local DB operations with larger max packet size and foreign key check safeguards.
- **Remote Stability**: Improved SSH connection handling and remote probe accuracy.

### Fixed

- **Elasticsearch Safety**: Fixed "read-only" index block issues during post-install operations.
- **Code Quality**: Fixed various linter warnings and improved code structure across the bootstrap engine.

## [1.19.0] - 2026-03-04

### Added

- **Environment Pull**: Introduced `govard env pull` command to pull Docker images for the current environment.

### Changed

- **Database Proxy**: Refactored `open db` and generic database access to support a shared containerized proxy, improving connectivity and client-url resolution.

### Testing

- **Desktop & Integration**: Added comprehensive integration tests for environment compose flows, database client URL resolution, and PMA proxy configurations.
- **Frontend**: Expanded unit tests for dashboard actions and global services modules.

## [1.18.0] - 2026-03-04

### Fixed

- **Updater**: Unified desktop and self-update binary handling and hardened permissions.
- **Update Targets**: Refined desktop update target resolution to prefer sibling binaries and support explicit environment overrides.

## [1.17.0] - 2026-03-04

### Added

- **Service Start/Restart Flow**: Reworked global service start/restart flow to include proxy readiness, route registration, and enhanced UI feedback with message summarization.

### Improved

- **UI Feedback**: Improved user feedback during service lifecycle operations with summarized messages and real-time status updates.
- **Service Stability**: Enhanced reliability of service startup by ensuring proxy readiness before route registration.

### Testing

- **Backend Tests**: Added comprehensive integration tests for desktop global services and service startup logic.
- **Frontend Tests**: Added core tests for global services frontend module.
- **Mocking**: Introduced additional test helpers for mocking backend services in tests.

## [1.16.1] - 2026-03-04

### Added

- **Update Formatting**: Unified update message formatting across the desktop app.

### Improved

- **Notifier UX**: Synchronized update notifier visibility with the settings drawer to avoid UI overlapping.

### Fixed

- **Redundant Config**: Removed unnecessary Darwin build configuration from GoReleaser.

## [1.16.0] - 2026-03-04

### Added

- **Self-Update Logic**: Implemented desktop application self-update functionality.
- **Log Management**: Introduced desktop log export and management features.
- **Caddy Stability**: Implemented Caddy command retry logic for better proxy reliability.

### Improved

- **UI Responsiveness**: Improved desktop UI layout responsiveness and log display for better readability.
- **Diagnostics**: Added additional test helpers and integration tests for desktop services and update logic.

## [1.15.0] - 2026-03-04

### Added

- **Git Project Onboarding**: Introduced the ability to clone Git repositories directly during the project onboarding process.
- **Onboarding UI Enhancements**: Added support for Git URL, branch selection, and progress tracking for repository cloning.
- **Terminal Integration Improvements**: Enhanced terminal output and progress monitoring for long-running onboarding operations.

### Improved

- **Testing Infrastructure**: Expanded integration and frontend tests to cover Git cloning and complex onboarding flows.
- **Desktop UI**: Refined onboarding styles and logic for a smoother repository setup experience.

### Fixed

- **Remotes Cleaning**: Fixed issues where some remote environment references were not correctly cleaned up in the UI.

## [1.14.1] - 2026-03-04

### Improved

- **Linux App Icons**: Optimized SVG logo size and distributed multiple hicolor icon sizes (16x16 up to 256x256) in the Debian package to ensure correct visual weight and visibility in the Ubuntu launcher.

## [1.14.0] - 2026-03-03

### Added

- **Desktop UI Revamp**: Major overhaul of global services controls and header UX for a more premium experience.
- **Modular Controllers**: Introduced `global-services.js` for better state management and dynamic service status handling.
- **Enhanced Bridge Proxies**: Improved backend-to-frontend communication for workspace-wide services.

## [1.13.0] - 2026-03-03

### Added

- **Local Image Fallback**: Introduced the `--fallback-local-build` flag for `up`, `svc up`, and `svc restart` commands. This allows Govard to automatically build missing ddtcorex/govard images locally from embedded blueprints if they cannot be pulled from Docker Hub, ensuring environments can start even without internet access or registry availability.

### Improved

- **`open db` Command UX**: Updated the default behavior of `govard open db` to launch phpMyAdmin (PMA) in the browser for a more immediate visual experience. A new `--client` flag was added to explicitly launch external database client protocols (e.g., `mysql://`).

### Quality & Testing

- **Additional Test Gates**: Added comprehensive tests for image reference parsing, local build spec resolution, and command-level flag existence to maintain high stability.

## [1.12.0] - 2026-03-03

### Added

- **Sync Presets Remote Capabilities**: Added support for remote synchronization presets, enhancing cross-environment workflow flexibility.
- **SSL Auto-Trust**: Automated root CA trust for `svc` lifecycle commands, simplifying SSL management on Linux systems.

### Improved

- **Log Stream Sanitization**: Significantly improved terminal output reliability by stripping ANSI escape codes, control characters, and invalid UTF-8 from log streams.
- **Desktop Stability**: Refined "open" actions and default configurations for a more consistent desktop experience.
- **Sync Options**: Refined synchronization options for better control over remote environment updates.

### Fixed

- **ANSI Fragment Cleaning**: Resolved issues with trailing or orphan ANSI fragments disrupting stream output.

### Quality & Documentation

- **Test Coverage**: Expanded command runtime coverage and refreshed the integration test suite.
- **Project Documentation**: Updated README to highlight remote management features and core differentiators.

## [1.11.0] - 2026-03-02

### Added

- **Embedded Frontend Assets**: The desktop application now embeds all frontend assets (CSS, JS, Fonts) directly into the binary, enabling standalone distribution and simplified packaging.
- **Terminal Integration**: Integrated Terminal with backend PTY support for a full interactive shell experience directly within the desktop application.
- **Debian Packaging Support**: Official support for generating `.deb` packages for Linux distributions, complete with application menu integration and icons.

### Improved

- **Asset Resolution**: Enhanced the path resolution logic to automatically fall back to embedded assets when running in production/installed mode.
- **Development Environment Setup**: Significant documentation updates for local toolchain installation and prerequisites.
- **Frontend Bundle Consolidation**: Merged third-party CSS (Inter, Material Symbols, Terminal) into a single optimized bundle for faster loading.

### Fixed

- **Production Asset Loading**: Fixed a critical issue where the desktop application failed to locate assets after being installed via package managers.

## [1.10.0] - 2026-03-02

### Added

- **Tailwind CSS Integration**: Fully migrated the frontend to Tailwind CSS for improved maintainability and modern aesthetics.
- **Shared Reference Architecture**: Implemented a shared `refs` object across all frontend controllers, ensuring resilient DOM binding and immediate UI updates for dynamically injected elements.
- **Tab Selection Persistence**: The desktop app now preserves the active tab (e.g., Logs & Shell) when switching between environments.

### Fixed

- **Terminal Mounting**: Resolved the "Terminal requires a parent element" error by standardizing controller initialization with live DOM references.
- **Log Service Filtering**: Corrected state management in `main.js` to ensure log output is correctly filtered for the selected service.
- **Process Management**: Improved development server stability by adding robust cleanup logic for redundant `wails` and `govard` instances.

### Improved

- **Testing Infrastructure**: Expanded integration test suite for environment selection and log retrieval.
- **Build Automation**: Enhanced release workflows for multi-platform distribution.

## [1.9.0] - 2026-03-01

### Added

- **Portainer Integration**: Portainer is now available as a new global service, integrated with the `svc` and `open` commands.
- **Streaming Toasts**: Introduced streaming toasts and enhanced desktop UI messages for improved clarity and user feedback.

### Changed

- **Remote Environments**: Removed direct remote connection management from the UI and backend, adding a plan-only bootstrap option instead.
- **System Improvements**: Various system improvements and technical debt reduction.

## [1.8.0] - 2026-02-28

### Added

- **Interactive SSH Sessions**: `govard open shell` now supports fully interactive terminal handoff for remote environments using `syscall.Exec`.
- **Image Pulling Support**: New `govard env pull` command and added `--pull` / `--remove-orphans` flags to `govard env up`.
- **Search Engine Health**: Automatic detection and resolution for Elasticsearch/OpenSearch "read-only" index blocks caused by low disk space.
- **Environment Scopes (Profiles)**: Run isolated environment variants with `--profile <name>`. Config layers merge as Base → Profile (`.govard.<profile>.yml`) → Local (`.govard.local.yml`). Each profile gets its own Docker Compose file and database volumes for full isolation.
- **Network Isolation Mode**: Set `isolated: true` in `features` to prevent containers from reaching the internet.
- **MFTF & Selenium Support**: Set `mftf: true` in `features` to auto-start a Selenium Standalone Chrome container.
- **Frontend LiveReload / Watcher**: Set `livereload: true` in `features` to start a dedicated Node.js watcher container.
- **`govard open mftf`**: New target to open the Selenium VNC viewer in-browser.

### Improved

- **Remote Environments**: Added support for deriving environment configurations from name and making protected status optional.
- **Embedded Terminal**: Consistently handle sync operations and interactive commands within the UI.

## [1.7.0] - 2026-02-27

### Added

- **dnsmasq Service**: Built-in `dnsmasq` service for automatic `.test` domain resolution.
- **Interactive Recipe Selection**: Prompt for recipe (framework) selection during `init` if detection fails.
- **Restructured CLI**: Organized environment commands under a unified `env` subcommand (`govard env up`, `govard env stop`, etc.).
- **Multi-domain Support**: Enhanced support for multiple domains per project.

### Changed

- **Standardized Terminology**: Consistent use of "recipe" and "framework" across CLI and documentation.
- **Bootstrap Logic**: Refined to auto-clone if no source is present and improved remote connectivity tests.
- **Flag Renames**:
  - Renamed `--version` to `--framework-version` in `bootstrap`.
  - Renamed `--framework` to `--recipe` in `profile`.

### Fixed

- **Bootstrap Remote Sync**: Fixed issues with remote synchronization when source already exists.
- **CI Reliability**: Fixed potential CI recursion issues in bootstrap flows.

### Improved

- **Makefile**: Added `fmt-check` for better code quality control.
- **Proxy Naming**: Standardized proxy container naming for better visibility.

## [1.6.0] - 2026-02-26

### Added

- **Composer Cache**: Share the host's Composer cache directory with PHP containers to vastly speed up dependency installation.
- **Log Tailing**: Added `--tail` flag to `govard env logs` and `govard svc logs` for better control over log output.
- **Snapshot Management**: New `snapshot export` and `snapshot delete` subcommands.
- **CI Support**: Added `--no-tty` flag to `govard shell` for non-interactive environments.
- **Docker Images**: Use a non-alpine base image for `varnish:6.0` to resolve libc compatibility issues.
- **Route Revival**: Automatically re-registers domains for all running project containers when global services (`svc`) start or restart.

### Changed

- **Bootstrap Command**: `--clone` is now disabled by default. Running `govard bootstrap` will import DB/media and start containers without downloading the remote source. Pass `--clone` to override.
- **Docker Prefix**: Updated default Docker image prefix to `ddtcorex/govard-`.
- **PHP Redis**: Pinned Redis extension version specifically for PHP 7.1, 7.2, & 7.3 to resolve compilation failures.

### Fixed

- **Docker Error Messages**: Made Docker daemon connection errors significantly clearer and easier to diagnose.
- **Proxy Stability**: Improved `govard svc up` to handle stopped proxy containers and provide better port conflict diagnostics.
- **Configuration**: Support for dot notation (nested keys) in `govard config set` (e.g., `stack.php_version`).
- **SSL Trust**: Fixed diagnostics and instructions for Linux system trust store.

## [1.5.0] - 2026-02-25

### Added

- **Database Commands**: Added `db query` and `db info` commands for easier direct database interaction.
- **Enhanced Integration Tests**: Comprehensive realenv integration tests for bootstrap, sync, db, and open commands.
- **Improved Warden Migration**: Support for modern remotes and stack versions.

### Changed

- **Docker Organization**: Introduced `DOCKER_ORG` variable for better flexibility in image naming.
- **Help Documentation**: Major refactor of help commands with detailed examples and case studies.

## [1.4.0] - 2026-02-25

### Added

- **Migration Suite**: New automatic migration from DDEV and Warden environments during `govard init`.
- **Embedded Blueprints**: Blueprints are now embedded directly into the binary, enabling standalone installation without external dependencies.

### Changed

- **Rename Configuration File**: Standardized on `.govard.yml` (previously `govard.yml`) for consistent hidden file convention.

### Fixed

- **Docker Build Stability**: Enhanced PHP Dockerfiles with version-specific capping for PECL extensions (`redis`, `imagick`, `amqp`) and standard shell compatibility for older PHP versions (7.1, 7.2, 7.3).
- **Integration Test Reliability**: Synchronized test suite with embedded blueprints and updated file naming expectations.

## [1.3.0] - 2026-02-24

### Added

- **Local Snapshots**: Introduced the `snapshot` command to create, list, and restore database and media snapshots for rapid environment switching.
- **Public Tunnels**: New `tunnel` command with Cloudflare Tunnel integration to securely expose local projects to the internet.
- **Project Extensions**: Support for project-specific custom commands and extensions in `.govard/commands`.
- **Enhanced SSL Trust**: Automated root CA management and browser trust via `govard doctor trust`.
- **Deployment & Sync**: Improved `deploy` and `sync` commands for better remote environment orchestration.
- **Observability**: New events tracking for better CLI audit and telemetry.

### Changed

- **Proxy Architecture**: Significant refactor of Caddy route management for better performance and flexibility.
- **Framework Discovery**: Refined detection logic and runtime profiles for Magento 2, Laravel, Symfony, and WordPress.
- **CLI Robustness**: Added comprehensive input validation and clearer error messaging across all commands.

### Fixed

- Improved handling of `sudo` requirements for certificate installation.
- Fixed numerous edge cases in Docker Compose template rendering and service dependency management.
- Corrected various stability issues in remote environment synchronization.

### Quality & Testing

- **Massive Test Suite Expansion**: Added over 50,000 lines of unit, integration, and frontend tests.
- **Automated Quality Gates**: Integrated comprehensive coverage analysis and enhanced CI pipelines.

## [1.2.0] - 2026-02-24

### Added

- **Centralized Docker Image Management**: Introduced custom Elasticsearch and OpenSearch Docker images optimized for Magento 2.
- **Extended Magento 2 Support**: Enhanced Magento directory setup and refactored database import functions.
- **`tool` Subcommand**: New command for runtime wrappers to execute framework-specific CLI tools within project containers.
- **Desktop App Transformation**:
  - Full UI redesign with updated styling and modular dashboard.
  - Added Log viewer, Remote management, and Onboarding modules.
  - Integrated Remote Shell and Sync-plan wiring.
  - Redesigned Toast notification system with message deduplication logic.

### Changed

- **Command Architecture**: Restructured command groups and refactored `config` and `bootstrap` for consistency.
- **Desktop Layout**: Migrated from embedded Mailpit to a dedicated project workspace layout.
- **Docker Efficiency**: Optimized container listing performance for port availability checks.

### Fixed

- Fixed YAML syntax error in Elasticsearch blueprint.
- Corrected test expectations and CLI completion defaults.

## [1.1.2] - 2026-02-20

- Patch release with minor stability fixes.

## [1.1.0] - 2026-02-20

- Added initial Desktop app framework support.
- Enhanced framework discovery for Laravel and Next.js.

## [1.0.0] - 2026-02-20

- Initial professional-grade release of Govard.
