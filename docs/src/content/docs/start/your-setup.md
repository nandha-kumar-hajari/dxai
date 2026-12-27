---
title: Choose your setup
description: Add skills, plugins and servers, and write them down in dxai.toml.
---

## Find and add

```bash
dxai search database
dxai add neon
dxai remove neon
```

| Kind | What it is |
|---|---|
| **Skill** | Instructions, sometimes with scripts, that an agent reads when a task needs them |
| **Server** | An MCP server: tools the agent can use, hosted by the publisher or run on your computer |
| **Plugin** | A bundle: skills, commands, helper agents and hooks |

If a publisher has a skill and a server with the same name, `add` and `remove` take both.

You start with one server, `context7`, for looking up documentation. In web projects you also get the skills `frontend-design` and `webapp-testing`. To take a default out, use `dxai remove context7`.

Keep it small. Each skill and server is extra text that the agent reads in every session.

## Plugins and hooks

```bash
dxai add hookify
dxai allow hookify           # let its hooks run, after showing you what they are
dxai allow hookify --stop
```

A plugin's hooks are commands that run by themselves, so they stay off until you allow them. dxai asks again when the plugin changes. Commands, helper agents and hooks work in Claude Code only; the other agents get a plugin's skills and hosted servers.

## The file

Your choices are in `~/.config/dxai/dxai.toml` (`%APPDATA%\dxai\dxai.toml` on Windows). You can edit it by hand:

```toml
version = 1

[skills]
use = ["pdf", "webapp-testing"]

[plugins]
use = ["feature-dev"]

[servers]
use = ["linear", "playwright"]
remove = ["context7"]      # take out something a lower layer added

[safety]
level = "standard"         # relaxed, standard or strict

[agents.claude]            # only when one agent must differ
model = "opus"
effort = "medium"
```

An unknown setting is an error, so a typo is never ignored in silence. If a file cannot be read, the agent still starts, without your skills and servers and at the `strict` level.

## Which file wins

From lowest to highest:

1. dxai's defaults
2. `dxai.toml` in the project, for everyone who works on it
3. your own `dxai.toml`
4. `dxai.local.toml` in the project, for what only you want there. Add it to `.gitignore`

There is one exception: a project can raise the safety level, but never lower it.
