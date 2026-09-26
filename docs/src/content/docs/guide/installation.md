---
title: Installation
description: How to install or run dxai, with or without a global install.
---

Three ways to run dxai. Pick the one that suits your workflow.

## 1. `npx` (no install)

```bash
npx dxai-cli
```

`npx` downloads dxai on demand and runs it. Best for one-off setup or trying it out. No commitment to a global install.

## 2. Global install via npm

```bash
npm install -g dxai-cli
dxai-cli --version
```

Now `dxai-cli` is on your `$PATH`. Use this if you'll run it often, or if you want shell completions later.

To uninstall:

```bash
npm uninstall -g dxai-cli
```

## 3. From source (for contributors)

```bash
git clone https://github.com/nandha-kumar-hajari/dxai.git
cd dxai
npm install
node bin/cli.js --help

# optional: link the local checkout as a global command
npm link
dxai-cli --version
```

When you're done:

```bash
npm unlink -g dxai-cli
```

## System requirements

- **Node.js 20+** — tested in CI on Node 20, 22, 24.
- **npm** / **npx** — ships with Node.
- **Git** — recommended; needed for the skills-install fallback path.

dxai is verified on **macOS, Linux, and Windows** in the GitHub Actions matrix.

## What it touches on your machine

dxai writes to two scopes:

- **System** — your home dir: `~/.cursor/mcp.json`, `~/.codex/config.toml`, etc. See [Config files](/reference/config-files/) for the full per-tool list.
- **Project** — your current working directory (never your home directory itself): `AGENTS.md`, `CLAUDE.md`, `.cursor/skills/*`, project MCP files, etc.

Existing MCP config files are merged (idempotent) and snapshotted with a timestamped sibling (`<file>.bak.<timestamp>`) before dxai edits them — on add, remove and cleanup. Instruction files (`AGENTS.md`, `CLAUDE.md`, …) are only ever created, never overwritten. Claude Code's config is changed through its own `claude mcp` CLI.
