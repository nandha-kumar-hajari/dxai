<p align="center">
  <img src="docs/public/og.png" alt="dxai" width="640">
</p>

<p align="center">
  <strong>Start any coding agent with a safe, ready-made setup.</strong>
</p>

```bash
dxai claude
```

`dxai` starts the agent you already use, with skills, plugins and MCP servers from verified publishers, and with safety settings turned on. The setup lasts for that session. Your agent's own settings files stay as they are, and running plain `claude` works as before.

It is one small program for macOS, Linux and Windows. It needs no account and sends no usage data.

> **Status:** version 2 is being finished on this branch and has no published release yet. To try it, [build it from source](#build-from-source). The older npm version, `dxai-cli` 1.x, is retired; its documentation is still at <https://dxai.dev>. The pages for version 2 are in [docs/src/content/docs/start](docs/src/content/docs/start).

## Install

These work once 2.0.0 is released:

```bash
# macOS and Linux
curl -fsSL https://github.com/nandha-kumar-hajari/dxai/releases/latest/download/install.sh | sh
```

```powershell
# Windows
irm https://github.com/nandha-kumar-hajari/dxai/releases/latest/download/install.ps1 | iex
```

### Build from source

You need [Go](https://go.dev/dl/) 1.27 or newer. Local servers such as Playwright also need Node.js.

```bash
git clone --branch next https://github.com/nandha-kumar-hajari/dxai
cd dxai
mkdir -p ~/.local/bin
go build -o ~/.local/bin/dxai ./cmd/dxai
dxai version                   # prints: dxai dev
```

If the terminal says `command not found`, add `~/.local/bin` to your PATH.

### Try it in dev mode

To test without installing, and without touching your real editor settings:

```bash
tools/dev/dxai claude --explain    # builds this checkout and runs it in a trial folder
tools/dev/dxai claude
tools/dev/dxai reset               # empty the trial folder
```

[CONTRIBUTING.md](CONTRIBUTING.md#dev-mode) explains dev mode, a ten-minute walk through every feature, and the automatic tests.

## Use it

```bash
dxai claude                    # start Claude Code in this folder
dxai claude --explain          # show exactly what would be started, and start nothing
dxai claude --plain            # start it without dxai's setup
dxai claude -p "fix the test"  # everything else goes to the agent
```

| Agent | Start with | Skills | Servers | Plugins |
|---|---|---|---|---|
| Claude Code | `dxai claude` | yes | yes | yes |
| Codex | `dxai codex` | yes | yes | skills and hosted servers |
| GitHub Copilot CLI | `dxai copilot` | yes | yes | skills and hosted servers |
| Grok Build | `dxai grok` | yes | yes | skills and hosted servers |
| OpenCode | `dxai opencode` | yes | yes | skills and hosted servers |
| Gemini CLI | `dxai gemini` | no, Gemini has no way to add them for one session | yes | hosted servers |

Some apps can only be set up through their own files. For those, dxai adds its entries, keeps yours, and can take its own out again:

```bash
dxai apply cursor              # also: vscode, antigravity, devin
dxai apply cursor --explain    # only show what would change
dxai undo cursor
```

### Choose what you want

```bash
dxai search database           # find skills, plugins and servers
dxai add neon                  # for you, in every project
dxai add linear --project      # for everyone who works on this project
dxai remove neon
dxai status                    # what is in your setup here, and why
dxai update                    # newest dxai and catalogue, and repair damaged copies
```

Your choices are in `~/.config/dxai/dxai.toml`, and a project's are in `dxai.toml` at its root:

```toml
version = 1

[skills]
use = ["pdf", "webapp-testing"]

[plugins]
use = ["feature-dev"]

[servers]
use = ["linear", "playwright"]
remove = ["context7"]     # take out something a lower layer added

[safety]
level = "standard"        # relaxed, standard or strict

[agents.claude]           # only when one agent must differ
effort = "medium"
```

Later layers win: dxai's defaults, then the project, then you, then `dxai.local.toml` in the project for things only you want there. A project can raise the safety level but never lower it.

## Safety

**What dxai does**

- **Verified publishers only.** Every item comes from the publisher's own repository, and the publisher's own website links to that repository. Items are checked for hidden text and risky commands, and a new version waits 7 days before it can enter the catalogue.
- **Exact copies.** Each item has a fixed version and a fingerprint of every file. An altered copy is not used.
- **Projects have to be trusted.** A cloned repository can carry hooks, servers and skills that run on your computer. dxai lists them and leaves them out until you say yes. It asks again when they change, or when a script that their commands name changes.
- **Hooks are off.** A plugin's hooks run by themselves, so they stay off until you allow that exact version with `dxai allow`.
- **Local servers are not handed your keys.** They are started without your environment variables. On macOS, and on Linux with [bubblewrap](https://github.com/containers/bubblewrap), they also cannot read `~/.ssh`, `~/.aws` and similar places. Browser servers such as Playwright bring their own sandbox and are the exception.
- **Signed updates.** `dxai update` installs only a release signed with dxai's key, and never an older one.

**What it cannot do**

- Find every hidden instruction, or see changes inside servers that others host.
- Block credential files the same way in every agent. `dxai <agent> --explain` says what applies.
- Protect an agent that you start without dxai.
- Keep local servers from reading your files on Windows, which has no tool for it.
- Hide keys in your environment from a local server that goes looking for them. On macOS and Windows, and on Linux without bubblewrap, a program can read the variables of the agent that started it. Hosted servers have no such access.

"From a verified publisher" tells you who made something. It does not promise that it is free of mistakes.

`dxai audit` lists everything your agents can already load, including what other tools installed, and what to fix first. It changes nothing.

To report a security problem, use [a private report](https://github.com/nandha-kumar-hajari/dxai/security/advisories/new).

## Coming from `dxai-cli` 1.x

```bash
dxai import                          # carry over your skills and servers
npx dxai-cli@1.1.0 cleanup system    # take the old entries out of your agents' settings
```

## Settings

| Variable | What it does |
|---|---|
| `DXAI_HOME` | Keep all of dxai's own files in one folder, for a trial run |
| `DXAI_NO_UPDATE_CHECK` | Do not look for a new version once a day |

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) has the setup, dev mode and tests. [AGENTS.md](AGENTS.md) explains the code and its rules.

## License

[MIT](LICENSE)
