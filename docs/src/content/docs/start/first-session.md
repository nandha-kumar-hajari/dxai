---
title: Your first session
description: See what dxai would do, start an agent with it, and check that it worked.
---

## 1. Look first

```bash
cd your-project
dxai claude --explain
```

This starts nothing. It shows the skills and servers you would get, the safety level, and the exact command and files that dxai would use.

You can also see what your agents load today, before dxai changes anything:

```bash
dxai audit
```

## 2. Start

```bash
dxai claude
```

`dxai codex`, `copilot`, `gemini`, `grok` and `opencode` work the same way. You sign in and work as you always do.

If the project brings its own hooks, servers or skills, dxai lists them and asks before using them. See [Projects and trust](/start/projects/).

Everything after the agent's name goes to the agent:

```bash
dxai claude -p "explain this repo"
dxai codex exec "fix the failing test"
```

## 3. Check that it worked

- In Claude Code, the line under the prompt starts with `dxai`, and `/mcp` lists `context7`.
- `dxai status` shows what is in your setup and which part came from where.

## 4. Add something

```bash
dxai search browser
dxai add playwright
dxai claude
```

The first start after adding something downloads it. After that, starting works offline.

## Go back at any time

```bash
dxai claude --plain     # this once, without dxai
claude                  # or start it yourself, exactly as before
```

dxai does not edit your agent's settings files, so there is nothing to undo. Only [`dxai apply`](/start/editors/) writes into an app's settings, and that has its own undo.
