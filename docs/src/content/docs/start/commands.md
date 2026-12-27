---
title: Commands
description: Every dxai command, option and environment variable.
---

## Start an agent

| Command | What it does |
|---|---|
| `dxai claude [...]` | Start Claude Code. `codex`, `copilot`, `gemini`, `grok` and `opencode` work the same way |
| `dxai claude --explain` | Show what would be started, and start nothing |
| `dxai claude --plain` | Start it without dxai's setup |
| `dxai claude -- [...]` | Pass on everything after `--` untouched, even `--explain` and `--plain` |

Other arguments go to the agent. The exit code is the agent's own. Commands that manage the agent itself, such as `dxai claude update`, are passed on without a setup.

## Your setup

| Command | What it does |
|---|---|
| `dxai status` | What is in your setup here, where each part came from, and which agents are installed |
| `dxai search WORDS` | Find skills, plugins and servers |
| `dxai add NAME...` | Add items for you. With `--project`, for this project |
| `dxai remove NAME...` | Take items out. With `--project`, for this project |
| `dxai update` | Get the newest dxai and catalogue, and repair damaged copies |
| `dxai import` | Carry over your choices from the npm version, 1.x |

## Apps

| Command | What it does |
|---|---|
| `dxai apply` | List the apps, and which have your setup |
| `dxai apply APP...` | Put your setup into `cursor`, `vscode`, `antigravity` or `devin`. With `--explain`, only show what would change |
| `dxai undo APP...` | Take it out again |

## Safety

| Command | What it does |
|---|---|
| `dxai audit` | List everything your agents can load, and what to fix first |
| `dxai trust` | Review what this project adds. `--forget` stops trusting it |
| `dxai allow PLUGIN` | Let a plugin run its hooks. `--stop` turns them off again |

## Other

| Command | What it does |
|---|---|
| `dxai version` | Show the version |
| `dxai help` | Show the short help |

## Environment variables

| Variable | What it does |
|---|---|
| `DXAI_HOME` | Keep all of dxai's own files in one folder, for a trial run |
| `DXAI_NO_UPDATE_CHECK` | Do not look for a new version once a day |
| `DXAI_INSTALL_DIR` | Where the install scripts put the program |

## Where files are

| | macOS and Linux | Windows |
|---|---|---|
| Your choices | `~/.config/dxai` | `%APPDATA%\dxai` |
| Verified copies | `~/.local/share/dxai` | `%LOCALAPPDATA%\dxai\data` |
| What you trusted, allowed and applied, and backups | `~/.local/state/dxai` | `%LOCALAPPDATA%\dxai\state` |
| Files for running sessions, removed after 30 days | `~/.cache/dxai` | `%LOCALAPPDATA%\dxai\cache` |

On macOS and Linux, `XDG_CONFIG_HOME` and the other XDG variables are followed.
