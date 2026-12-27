# AGENTS.md

> Single source of truth for all AI agents working in this repo.
> All agent-specific config files (CLAUDE.md, .cursorrules, copilot-instructions, etc.) point here.

## Two programs live here

| | Where | State |
|---|---|---|
| **dxai 2** (Go) | `cmd/`, `internal/`, `tools/`, `go.mod` | All new work goes here. See the next section |
| **dxai-cli 1.x** (Node.js) | `src/`, `bin/`, `scripts/`, `test/`, `docs/` | Retired. Fix only what hurts people who still use it. Everything from "Project" down describes this one |

`src/registry/data/*.json` must stay on `main` while people still run 1.x: those
copies fetch it from there.

## dxai 2 (Go)

`dxai claude` starts an agent with a setup that lasts one session. The agent's own
settings files are never written, except by `dxai apply`, for apps that cannot be
started with a setup.

```
cmd/dxai            → entry point
internal/cli        → commands; launch.go is the path every launch takes
internal/setup      → dxai.toml: reading, layers, edits that keep comments
internal/catalog    → the built-in list (data/catalog.json, npm lockfiles)
internal/store      → verified copies on disk; downloads by fixed commit or lockfile
internal/check      → what makes a skill or plugin refused, or held for a person
internal/trust      → what a project carries, and what the user approved
internal/agent      → one file per agent: how to find it, and its exact command line
internal/apply      → writing into apps' own files, and undoing it
internal/mcprun     → starts a local server without keys or credential files
internal/audit      → dxai audit
internal/release    → signed releases and self-update
internal/e2e        → tests against the real agents
tools/catalog       → builds the catalogue from publishers' repositories
tools/release       → builds and signs releases
tools/dev           → dev mode, and a demo project to test trust with
tools/install       → install scripts, and rehearse.sh, which tests a whole release
```

**Rules**

- A launch must work even when dxai has a bug: start the agent without the setup
  and say so. The one exception is safety. If the project is not trusted, or an
  item failed its check, leave it out or stop. Never load it.
- Everything has an exact version and a fingerprint. Nothing is started through
  `npx`, `uvx` or a floating version.
- Say "from a verified publisher". Never say an item is safe or certified.
- State limits plainly: if an agent cannot take a part of the setup, add it to
  `Plan.Limits`; if something was left out this time, add it to `Plan.Notes`.
- Facts about an agent come from running the real program, not from its docs
  alone. An agent belongs in `agent.All()` only once it passes `internal/e2e`.
- `apply` changes only entries that dxai recorded and nobody edited since. It
  records first, backs up, then writes.
- Never write a secret into a file, and never pass one to a server.
- Messages for the user go to stderr through `say`, so scripts can read the
  agent's output.
- Two dependencies, `BurntSushi/toml` and `golang.org/x/term`. A new one needs a
  strong reason.

**Dev mode**: `tools/dev/dxai ARGS` builds this checkout and runs it with a trial
folder, and with a pretend home folder for `apply`, `undo` and `import`. Use it for
every manual check, never a bare `go run ./cmd/dxai apply`, which writes into the
user's real settings. `CONTRIBUTING.md` has the walk-through.

**Docs**: `docs/src/content/docs/start/` is about this program, and a test checks that
`commands.md` names every command. The other docs folders describe 1.x.

**Tests**

```bash
go vet ./... && go test ./...
DXAI_E2E=1 go test ./internal/e2e -parallel 5   # needs the agents on PATH; uses a fake model and throwaway homes
bash tools/install/rehearse.sh                  # build, sign, install, update, refuse bad releases
```

**Catalogue**: `GITHUB_TOKEN=$(gh auth token) go run ./tools/catalog`. Publishers
are in `tools/catalog/sources.json`, each with the page on its own site that links
to the repository. Held items need a person to read them, then `-accept NAME`. The
catalogue ships inside the program, so a change reaches people with a release.

**Release**: push a tag such as `v2.0.0`. `release.yml` tests, builds, signs and
drafts it; the maintainer publishes the draft. The signing key exists only as the
`DXAI_SIGNING_KEY` secret of the `release` environment. Publishing is the
maintainer's call.

## Project

**dxai** — Interactive CLI to bootstrap AI-powered dev environments across Cursor, Claude Code, VS Code/Copilot, Codex, Gemini CLI, Google Antigravity, and Devin (formerly Windsurf). One command configures MCP servers, agent skills, cursor rules, and project instruction files in the right format for each tool. The authoritative list of supported tools is `AGENT_DEFINITIONS` in `src/detect.js` — don't enumerate agents in prose elsewhere; link to the generated [Supported Agents](docs/src/content/docs/reference/agents.md) page.

## Tech Stack

- **Runtime**: Node.js 20+ (ES modules only, no CommonJS)
- **Language**: JavaScript (no TypeScript, but JSDoc is welcome)
- **CLI framework**: Commander.js v14
- **Interactive prompts**: Inquirer.js
- **Tests**: `node:test` + `node:assert/strict` — run `npm test` (don't hardcode the count here; it drifts)
- **Lint**: ESLint flat config (`eslint.config.mjs`) — run `npm run lint`
- **CI**: GitHub Actions (Ubuntu/macOS/Windows x Node 20/22/24; lint + docs-drift on Node 22)

## Architecture

```
bin/cli.js              → Commander entry point, exports buildProgram()
src/index.js            → Main orchestration: run(), apply(), saveProfileCmd()
src/config-writer.js    → All file writers (JSON, TOML, CLI, markdown)
src/config-remover.js   → Manifest-aware config removal
src/detect.js           → OS, prerequisite detection + AGENT_DEFINITIONS (the single source of truth for every supported tool: detection, config paths, MCP dialect, docs, verifiedAt)
src/detect-project.js   → Project facts: stack, declared versions, runtime settings, package manager, commands, configured tools
src/profile.js          → Profile load/merge/save/discovery
src/manifest.js         → Install manifest tracking (.dxai/manifest.json)
src/inspect.js          → list / status / doctor commands
src/update.js           → Remote registry refresh (refreshRegistry + dxai update)
src/auto-update.js      → Periodic TTL-based catalog auto-refresh on setup runs
src/cleanup.js          → Manifest-aware cleanup (prunes manifest on removal)
src/mcp-cmd.js          → Fast-path `dxai add` / `dxai remove` MCP commands
src/rollback.js         → dxai rollback — restore files from .bak.<ts> snapshots
src/runtime.js          → Option normalization
src/select.js           → Shared selection resolution (flag > defaults > prompt), catalog checkbox builder, confirm()
src/branding.js         → Banner, colors, message helpers, quiet()/startSpinner()/reportMcpResults()
src/handshake.js        → `doctor --handshake`: spawn a stdio MCP server and confirm it answers initialize
src/net.js              → fetch with per-attempt timeout + retry/backoff (shared)
src/fs-atomic.js        → Atomic file writes (temp + rename); explicit 0600 mode, else keeps the existing file's mode
src/backup.js           → `.bak.<ts>` snapshots: millisecond names + collision check, pruning (shared by writers and rollback)
src/registry/
  validate.js           → Validation for untrusted registry data (commands, repo/path, ids, registry blocks)
  loader.js             → Cache > bundled JSON resolution (DXAI_REGISTRY_SOURCE=bundled skips the cache)
  mcp-registry.js       → Official MCP Registry resolver: fetch a record, pick a transport, apply it to an entry
  mcp-servers.js        → MCP server catalog re-export
  skills.js             → Skills catalog re-export
  automation-tools.js   → Automation tool catalog re-export
  stacks.js             → Tech stacks, Cursor slash commands, AGENTS.md / CLAUDE.md / GEMINI.md builders
  data/
    mcp-servers.json    → MCP server catalog (count lives in the JSON — don't cite numbers here, they drift)
    skills.json         → Skills catalog
    automation-tools.json → Automation tool catalog
scripts/
  registry-sync.mjs     → Re-resolves registry-linked catalog entries; run weekly by the catalog-health workflow (opens a bot PR)
  catalog-health.mjs    → Flags drifted pins and dead remote URLs; weekly, opens an issue
  agent-health.mjs      → Flags agent definitions past their review window, vanished brew/winget channels, moved docs; weekly, opens an issue
  run-tests.mjs         → Portable test runner (drops CI from the env, forces the bundled catalog)
  check-syntax.mjs      → `node --check` over every src/bin file (CI)
  docs/                 → Doc generators (gen-*.mjs) + check-drift.mjs; gen-agents.mjs renders docs/src/content/docs/reference/agents.md
```

## Data Flow

1. **Detect** — OS, installed agents, prerequisites, project stack/versions/tooling/commands
2. **Collect** — Interactive prompts or CLI flags; resolve profile
3. **Validate** — Unknown IDs throw with "Known: ..." hint
4. **Write** — Merge configs, substitute placeholders, back up existing files, record manifest
5. **Record** — Entries written to `~/.dxai/manifest.json` (system) and `.dxai/manifest.json` (project)

## Commands

```
dxai system             # Global IDE configs, MCP servers, skills
dxai project            # Repo-local rules, CLAUDE.md, AGENTS.md, stack detection
dxai both               # System + project in one go
dxai init               # Alias for `dxai project`
dxai add <mcp...>       # Fast-path: add MCP server(s) to detected agents
dxai remove <mcp...>    # Fast-path: remove MCP server(s) (alias: rm)
dxai apply [profile]    # Non-interactive from a saved profile
dxai save-profile       # Persist selections as reusable profile
dxai list / status / doctor   # Manifest inspection and drift detection
dxai cleanup [scope]    # Remove dxai-managed configs (scope: system|project|both; supports -y/--json/--dry-run/--backups)
dxai rollback           # Restore files from their most recent .bak.<ts> backup
dxai update             # Refresh registry cache from remote
```

## Release & Versioning

The catalogue and the CLI code ship on **two independent tracks**. Most upstream
churn (a new MCP, a renamed package, a better description) touches only the data
track and needs no npm release.

- **Data track — catalogue JSON** (`src/registry/data/*.json`). Push to `main`.
  It reaches every user automatically within the auto-update TTL (7 days, see
  `src/auto-update.js`), or instantly via `dxai update`. **No `package.json`
  version bump.** Use for: new/changed servers, skills, automation tools;
  description edits; marking entries `stale`; pin bumps. Registry-linked MCP
  entries maintain themselves: the weekly `sync` job in `catalog-health.yml`
  re-resolves them from the official MCP Registry and opens a PR when something
  changed — review and merge, don't hand-edit resolver-owned fields.
- **Code track — npm package**. Bump `package.json` version + publish. **Only**
  when CLI *logic* changes: new commands, new agent support, schema/derivation
  changes, bug fixes. Cadence: semver, per feature — not per upstream release.

**Merged is not released.** `npx dxai-cli` runs the last *published* package, so
a fix in `src/` or `bin/` reaches users only after `npm publish`; a merge to
`main` ships the data track alone. Before calling a code fix shipped, compare
`npm view dxai-cli version gitHead` with `main`, and report merged-but-unpublished
fixes as unreleased. Release steps: "Releasing" in
`docs/src/content/docs/internals/development.mdx`. Publishing is the
maintainer's call: prepare and test the release, then hand over `npm publish`.

**The data track has no version gate.** Already-published CLIs read the catalogue
from `main`, so keep its JSON changes additive: a new required field or changed
shape must still work in the oldest published version still in use.

**Why you rarely "go back" per upstream release:** skills resolve by `repo` +
`path` (always latest source); URL-based MCPs self-update; `npx`-based MCPs float
to latest **unless** pinned via a server's `version` field.

### Version-pinning policy

Pin minimally. Set a server's `version` **only** when reproducibility genuinely
matters; otherwise omit it so `npx` floats to latest and upstream fixes flow with
no maintainer action. The `catalog-health` GitHub Action flags pins that have
drifted from npm `latest` and dead URLs, opening an issue — so the few pins that
exist surface themselves rather than rotting silently.

## Coding Conventions

- ES modules only — `import`/`export`, never `require()`
- One responsibility per file
- Destructuring over repeated property access
- `async/await` throughout — no raw callbacks or `.then()` chains
- Throw with context; catch specifically; validate at boundaries
- No `console.log` for debugging in committed code — use the branding helpers for user-facing output
- Quiet/loud modes: `--json` suppresses spinners, colors, and decorative text

## Testing Conventions

- Framework: `node:test` with `node:assert/strict`
- Run: `npm test` (or `node --test 'test/**/*.test.js'`). The runner sets
  `DXAI_REGISTRY_SOURCE=bundled`; run a single file the same way, or a stale
  `~/.dxai/cache` will stand in for the catalog in the repo
- Anything that spawns the CLI synchronously cannot serve it from the same
  process — put fixtures in `test/fixtures/*.mjs` and spawn them (see
  `fake-registry.mjs`, `fake-mcp-server.mjs`)
- Smoke: `npm run smoke`
- Pattern: temp directories, isolated file ops, no side effects
- Test names describe scenarios: "merges new server into existing config", not "test mergeJson"
- Mock at boundaries (filesystem), not between internal modules

## Key Rules

- Read 2-3 similar files before generating new code — match existing patterns
- No placeholder implementations (TODO without issue, empty function bodies)
- Dead code gets deleted, not commented out
- No hardcoded URLs, ports, secrets, or environment-specific values
- Conventional commits: `feat:`, `fix:`, `chore:`, `docs:`, `refactor:`, `test:`
- One logical change per commit
- Config writes must be idempotent — merge, don't overwrite
- Back up existing config files before modifying *or removing from* them — add, remove and cleanup alike (only when something actually changes; snapshots are capped at 5 per file). Mint names only through `src/backup.js` — it guarantees two snapshots of one file never share a name, so a rollback can always be undone
- Every interactive question goes through `prompt()` / `confirm()` in `src/select.js`, never `inquirer.prompt` directly: the wrapper refuses to prompt without a TTY (piped stdin used to hang forever, closed stdin crashed). `--yes`, `CI=true` and `--json` all mean non-interactive
- Anything that removes or restores must honour `--project` the same way the write path does (`projectConfigFormat` / `projectMcpKey`), and verify the on-disk result in tests — a "removed" message is not proof
- Cleanup deletes only what a manifest records: MCP ids per agent, skill `dirs` dxai created, project `files`. Never find candidates by catalogue id or by file name — a user's own `github` server or `team.mdc` rule shares the namespace. No record, no removal; an unreadable config is an error, not "nothing there". A recorded file whose `sha256` no longer matches was edited by the user and is kept under `--yes`. `test/cli.e2e.test.js` holds the "never touched by dxai" golden case
- Project mode (setup, cleanup, `--project`) refuses to run in the home directory: there every project path is a global config and the project manifest is the system manifest
- Never write a secret value into a project-level file (it gets committed): agents with `envRef: 'literal'` and `secret` inputs are refused for project scope with a pointer to the global install
- Removal keeps a config file's mode (a 0600 file with a substituted secret must not come back as 0644) and deletes a project file it emptied rather than leaving `{}`
- Codex TOML is emitted only via `tomlString()` in `src/detect.js`, and placeholder values spliced into a rendered `{ toml }` block are escaped the same way (`substitutePlaceholders`); registry ids are slug-checked by `isSafeId`, remote URLs must be https (`validateTransport`), and `requiresInput` / `requiresEnv` are shape-checked (`validateInputs`: no control characters, no quotes in defaults, env-var-shaped names) — a poisoned catalogue entry must not be able to inject into a config file. `test/toml-safety.test.js` holds the golden cases
- Record all writes to the manifest for drift detection; skills are recorded by **id** (the on-disk directory name), never display name
- Every agent definition must carry `docs` (the vendor pages it was verified against) and `verifiedAt`; `test/detect.test.js` enforces the shape and `scripts/agent-health.mjs` enforces freshness. See "Supported agents" below before touching `AGENT_DEFINITIONS`
- Never hand-write per-agent `configs` blocks in the catalogue — declare `transport` and let derivation render each agent's dialect (`test/registry-schema.test.js` rejects entries without one)
- Setup, add, remove and cleanup must exit non-zero (and report `ok: false` in `--json`) when any step fails (`errorCount` plumbing in `src/index.js` / `src/mcp-cmd.js`, `ctx.errors` in `src/cleanup.js`)
- Global installs on the user's machine (automation tools, `npm install -g`) are opt-in only: never a `--yes` default

## Supported agents (src/detect.js → AGENT_DEFINITIONS)

The tools dxai configures are moving targets: in 2026 alone Windsurf became
Devin Desktop and moved its MCP file, Antigravity split into three installs,
Gemini CLI was cut off for consumer accounts, Cursor retired `.cursor/commands`,
Claude Code made `local` the default MCP scope, and Codex never interpolated the
`$VAR` env values we wrote. Each of those shipped as a silent gap because the
definitions were written once and never re-checked. The rules below exist so
that cannot happen again.

**One source of truth.** `AGENT_DEFINITIONS` drives detection, every config
writer, cleanup/status, the `--agents` help text, the docs (`gen-agents.mjs`),
and the health check. Nothing else may hardcode an agent's paths, keys, binary
names or install commands. If you find a duplicate, delete it and read the
definition.

**Every entry is verified, and says so.** A definition must carry:

- `docs` — the vendor pages (MCP config reference + install page) it was checked against.
- `verifiedAt` — the date of that check (`YYYY-MM-DD`). Bump it only after actually re-reading the docs.
- `install` — the machine-checkable channel ids (`brewCask`, `winget`) the health check probes.
- `mcpDialect` — how the agent spells an MCP server: remote URL key, whether the
  schema requires a `type` field, and `envRef` (how the agent references an env
  var: `dollar` = `${VAR}`, `vscode` = `${env:VAR}`, `literal` = no interpolation,
  dxai substitutes the value at write time). Never assume `${VAR}` works — check.
- `projectMcpPath` / `projectMcpDialect` / `projectConfigFormat` when the project
  file differs from the global one (Claude Code: CLI globally, `.mcp.json` in projects).
- Multiple `detectCommand` / `detectApp` names and `detectPaths` when a tool has
  renamed itself or installs outside `PATH` (`~/.local/bin`, in-app shims).

**Renames keep the old id working.** When a product renames, change the
definition's `id`/`name`, add the former id to `AGENT_ID_ALIASES` (flags,
profiles and manifests are normalised through it), add the former config
location to `legacyGlobalMcpPaths` so status/cleanup still see what dxai wrote
there, and add the former catalogue key to `MCP_CONFIG_ALIASES`.

**Audit checklist** — run it for an agent whenever the health check flags it,
whenever the vendor ships a major version, and at least every 90 days:

1. Binary name(s) and macOS bundle name(s) — check the vendor's Homebrew cask
   artifacts (`brew info --cask <token>`) and the install docs. Watch for shims
   installed by the app itself (`~/.antigravity-ide/.../bin`, `~/.local/bin`).
2. State directory and global MCP file path per OS; project MCP file path.
3. MCP JSON/TOML schema: top-level key, remote URL key, required `type`,
   env-var interpolation syntax, any per-agent extras (`headers`, `env_vars`).
4. CLI-driven agents: default scope, flag order quirks, what expands and what
   doesn't (Claude Code: nothing expands at user scope, `--env` must not sit
   directly before the server name).
5. Instruction and skills surfaces: whether the tool reads `AGENTS.md`
   natively (and from which version) or its own file — record it in
   `instructionFile` (`readsAgentsMdSince` once native support ships); skills
   directories it discovers.
6. Install commands: current brew cask token (`old_tokens` means a rename),
   winget id (publisher moves), official installer script, deprecations.
7. Product status: rebrands, sunsets, audience restrictions → `notice`.
8. Update the definition, the golden rows in `test/registry-schema.test.js`,
   bump `verifiedAt`, run `npm run docs:generate`, and note the change in the
   commit body with the doc URLs.

Local run: `node scripts/agent-health.mjs` (network). CI: the `agent-health`
job in `catalog-health.yml` runs weekly and opens/updates an issue labelled
`agent-health`.

## Agent-Specific Notes

### Template Generators (src/registry/stacks.js)

This file contains `buildAgentsMd()` and `buildInstructionFile()` — the functions that generate instruction files for *other* projects. Changes here affect every user's generated output.

The rule: generated files state only facts `src/detect-project.js` verified in that repo (declared versions, runtime settings, package manager, commands the repo defines, configured tools), each traceable to a file. No style rules, framework advice or maturity guesses — they were generic, and often wrong for the repo at hand (Svelte 5 runes for a Svelte 4 app, ESM for a CommonJS codebase, Node/Express rules for Java). AGENTS.md carries the facts and most agents read it natively. An agent with its own file declares `instructionFile` in `AGENT_DEFINITIONS`; `writeProjectInstructions()` writes that file (a one-line import of AGENTS.md) only when the agent can't read AGENTS.md itself — never once its installed version reaches `readsAgentsMdSince`, since a stray CLAUDE.md stops Claude Code reading nested AGENTS.md files. When a vendor ships native support, set that field; no code change. `test/stacks.test.js` and `test/detect-project.test.js` hold the golden cases.

### Registry Data (src/registry/data/)

JSON catalogs for MCP servers, skills, and automation tools.

**Adding an MCP server — prefer `transport`.** Declare the server's transport
once and let the per-agent config blocks be *derived* from `AGENT_DEFINITIONS`
(`src/detect.js#renderAgentConfig`, applied by `deriveConfigs` in
`src/registry/mcp-servers.js`):

```jsonc
{ "id": "context7", "transport": { "type": "http", "url": "https://…/mcp" } }
{ "id": "foo",      "transport": { "type": "stdio", "command": "npx", "args": ["-y", "@scope/pkg"] } }
```

Env vars are wired automatically from the server's `requiresEnv` keys. A new
agent added to `AGENT_DEFINITIONS` (with an `mcpDialect`) instantly supports every
transport-based server. Explicit `configs.<agent>` blocks still work and override
derivation per agent — an escape hatch for servers that don't fit the common
shapes. Migrate legacy explicit entries to `transport` opportunistically.

**Prefer linking to the official MCP Registry.** If the server has a record on
registry.modelcontextprotocol.io, the entry only needs curation fields plus a
`registry` block; the resolver (`src/registry/mcp-registry.js`) fills in
`transport` / `requiresEnv` / `requiresInput` / `stale`:

```jsonc
{ "id": "linear", "name": "Linear", "description": "…", "category": "productivity",
  "registry": { "name": "app.linear/linear" } }
{ "id": "cloudflare", "…": "…",
  "registry": { "name": "com.cloudflare.mcp/mcp", "prefer": { "remote": "bindings.mcp.cloudflare.com" } } }
```

Ownership rule: the resolver writes only the fields listed in
`registry.resolved.fields`; on first resolution it claims every resolvable field
the entry does not define. To hand-curate an owned field, edit it *and* remove
it from that list; delete a field to hand it back. `registry.prefer` takes
`transport` (`remote` default | `package`), `remote` (URL substring to pick one
of many), and `pin: true` (write the package version — off by default, pin
minimally). Remote-first; `oci`/`mcpb` packages and remotes that need auth
headers are not rendered yet. Run `node scripts/registry-sync.mjs --dry-run`
to see what a sync would change; find canonical names with
`GET https://registry.modelcontextprotocol.io/v0/servers?search=<name>&version=latest`
(search is a noisy substring match — verify the namespace is the vendor's).
`dxai add <registry-name>` resolves any registry server live for one run;
those are recorded in the manifest with their `registry` name and env var names.

**Validation is enforced.** `test/registry-schema.test.js` validates every entry
(ids, category refs, `requires*` shapes) and locks the derivation output via a
golden table. A typo in a config key or an unknown agent target now fails CI
instead of silently breaking a user's setup.

**Registry data is untrusted.** The catalog is fetched over the network
(cache-over-bundled) and only shape-checked on fetch, so any field that reaches a
shell/exec/URL sink must be validated via `src/registry/validate.js` first:
package/install commands run through `parseSafeCommand`/`isSafeSpawnSpec`
(allowlisted binary + clean package spec, no shell), tool `detectCommand` through
`isSafeBinaryName` (a bare binary name — it is probed via the shell), skill
`repo`/`path` through `isValidRepo`/`isValidSkillPath`, version refs through
`isSafeVersionRef`, map keys through `isSafeId`, registry names through
`isValidRegistryName`, and resolver-produced remotes through `isHttpsUrl`.
`dxai update` rejects a payload that fails `validateRegistryPayload` and falls
back to the bundled snapshot; live-resolved output is validated again before it
is cached, and a failure keeps the snapshot. Never interpolate registry values into an `execSync` shell string — use
`execFileSync` (argv form). Avoid shell pipes (`| head`, `| wc`) in any exec
call: they silently break under Windows cmd.exe — do the post-processing in JS.

### Profile System (src/profile.js)

Discovery chain: `./.dxai/profile.json` -> `~/.dxai/config.json` -> `~/.dxairc(.json)`. CLI flags always beat profile values. `PROFILE_KEYS` whitelist controls what's persisted.
