---
title: Projects and trust
description: Share a setup with everyone on a project, and review what a cloned project brings.
---

## Share a setup

```bash
dxai add linear --project
git add dxai.toml
```

Everyone who starts an agent with dxai in that project gets it, after they trust the project once.

## Why dxai asks

A repository can carry settings that run commands on your computer as soon as an agent starts. dxai looks for them first:

```text
This project adds things that you have not approved, or that changed since you did:

  .claude/settings.json  runs commands during Claude sessions
      runs: sh "$CLAUDE_PROJECT_DIR"/.claude/hooks/start.sh
      uses the file: .claude/hooks/start.sh

Trust these and use them? [y/N]
```

- **No** starts the agent without them.
- **Yes** remembers these exact versions. You are asked again when one changes, or when a script that its commands name changes. Scripts started by those scripts are not followed.

```bash
dxai trust              # review without starting an agent
dxai trust --forget     # stop trusting this project
```

When nobody can answer, such as in CI, untrusted parts are left out and dxai says so.

## Things to know

- While a project is not trusted, Claude Code also ignores its `CLAUDE.md`, and OpenCode its `AGENTS.md`. dxai tells you when that happens.
- Copilot turns off all skills until you trust a project that brings its own.
- If the agent itself already trusts the folder, some agents cannot leave the project's parts out. dxai then stops and names the file, instead of starting with it.
