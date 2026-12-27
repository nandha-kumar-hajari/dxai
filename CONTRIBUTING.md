# Contributing to dxai

This is about dxai 2, the Go program in `cmd/`, `internal/` and `tools/`. [AGENTS.md](AGENTS.md) explains how the code is organised and the rules it follows.

## Set up

You need [Go](https://go.dev/dl/) 1.27 or newer and git. Node.js 22 is needed for local servers and for the documentation site.

```bash
git clone https://github.com/nandha-kumar-hajari/dxai
cd dxai
go test ./...
```

## Dev mode

`tools/dev/dxai` builds your checkout and runs it. It is safe to use next to an installed dxai:

- Every run has your latest change.
- dxai's own files go into a trial folder, `~/.cache/dxai-dev`.
- `apply`, `undo` and `import` get a pretend home folder there, so your real Cursor, VS Code and other settings are not touched.

```bash
tools/dev/dxai version          # prints: dxai dev
tools/dev/dxai claude --explain
tools/dev/dxai where            # the trial folder
tools/dev/dxai reset            # empty it and start fresh
```

It works from any folder, so give it a short name for this terminal:

```bash
alias dxdev="$PWD/tools/dev/dxai"
```

Agents started in dev mode are your real ones, with your real login. They use your account as usual. To see only what would happen, add `--explain`.

On Windows, run it in Git Bash. Or do the same by hand in PowerShell. Without the script there is no pretend home folder, so use `apply` only with `--explain`:

```powershell
go build -o $env:TEMP\dxai-dev\dxai.exe ./cmd/dxai
$env:DXAI_HOME = "$env:TEMP\dxai-dev\files"
& $env:TEMP\dxai-dev\dxai.exe claude --explain
```

## Try everything by hand

This takes about ten minutes and uses the alias from above.

**1. A normal start**

```bash
dxdev audit                     # only reads
dxdev claude --explain          # settings, servers and the exact command
dxdev claude                    # the line under the prompt starts with "dxai"; /mcp lists context7
dxdev codex                     # and any other agent you have
```

**2. Adding things**

```bash
dxdev search browser
dxdev add playwright pdf
dxdev status
dxdev claude                    # downloads them once; /mcp now lists playwright too
```

**3. A project that is not trusted**

From the checkout, make a throwaway project with a harmless hook, a skill and a server. The hook only writes to `hook-ran.txt`.

```bash
cd "$(tools/dev/demo-project)"
```

```bash
dxdev claude                    # answer n, then leave Claude
ls hook-ran.txt                 # no such file: the hook did not run
dxdev claude                    # answer y; Claude may ask about the folder too
cat hook-ran.txt                # now it ran
echo "# changed" >> .claude/hooks/start.sh
dxdev trust                     # asks again, because the script changed
```

**4. A plugin with a hook**

```bash
dxdev add explanatory-output-style
dxdev claude --explain          # the plugin is there, its hook is off
dxdev allow explanatory-output-style
dxdev allow explanatory-output-style --stop
```

**5. Editors**

```bash
dxdev apply cursor --explain
dxdev apply cursor
cat "$(dxdev where)/home/.cursor/mcp.json"
dxdev undo cursor
```

The script never touches the real app. To see your setup in the real Cursor, run the built program without the script. This does change `~/.cursor/mcp.json`, after saving a copy:

```bash
export DXAI_HOME="$(dxdev where)/real"
"$(dxdev where)/bin/dxai" apply cursor      # restart Cursor and look under Settings > MCP
"$(dxdev where)/bin/dxai" undo cursor
unset DXAI_HOME
```

**6. A damaged copy**

```bash
f=$(find "$(dxdev where)/dxai/data/skills" -name SKILL.md | head -1)
echo x >> "$f"
dxdev status                    # names the altered item
dxdev update                    # gets a clean copy
```

When you are done: `dxdev reset`.

## Automatic tests

| Command | What it covers | Needs |
|---|---|---|
| `go vet ./... && go test ./...` | Everything that can be tested without agents | nothing |
| `DXAI_E2E=1 go test ./internal/e2e -v` | Starts the real agents against a pretend model, in throwaway homes. Uses no account and no tokens | the agents on your PATH; missing ones are skipped |
| `bash tools/install/rehearse.sh` | Builds and signs a release with a throwaway key, installs it, updates it, and offers bad ones that must be refused | perl, python and curl |

One test: `go test ./internal/apply -run TestUndo -v`. The whole output of an agent that fails: `DXAI_E2E=full`.

GitHub runs the first and the third on Linux, macOS and Windows for every push to `main` and every pull request that changes the Go code.

## The documentation site

```bash
npm ci && npm run docs:install
npm run docs:dev                # http://localhost:4321
```

Pages for version 2 are in `docs/src/content/docs/start/`. The other folders describe the retired npm version, and many of their files are generated.

The landing page is `docs/src/pages/index.astro`, with its pictures and terminal in `docs/src/landing/`. The terminal shows recorded sessions, so record them again when dxai's own words change.

When you add or rename a command, update `start/commands.md`. A test fails if a command is missing there.

## The catalogue

```bash
GITHUB_TOKEN=$(gh auth token) go run ./tools/catalog
```

This looks for new versions in the publishers' repositories and checks them. To add a publisher, edit `tools/catalog/sources.json`: name the repository, and the page on the publisher's own site that links to it.

An item listed as `hold` needs a person. Read the named file, and if it is fine, run it again with `-accept NAME`. An item listed as `reject` never gets in.

## Before you open a pull request

- Add a test that fails without your change.
- Run the first command in the table above. If you changed how an agent starts, run the second. For installing or updating, run the third.
- Use a prefix such as `feat:`, `fix:` or `docs:` in the commit message, and keep one change per commit.
