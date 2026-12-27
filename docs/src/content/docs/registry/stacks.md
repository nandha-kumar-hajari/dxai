---
title: Tech Stacks
description: 8 stacks recognized; the generated AGENTS.md states only facts verified in the repo.
---
<!--
AUTO-GENERATED — do not edit by hand.
Regenerate via: npm run docs:generate
Source: src/registry/stacks.js (TECH_STACKS), src/detect-project.js — generator: scripts/docs/gen-stacks.mjs
-->

Stacks dxai recognizes in your project. The stack only labels the generated `AGENTS.md`: dxai writes **facts it verified in the repo**, not style rules or framework advice.

Pass `--stack <id1>,<id2>` for non-interactive runs. Detected stacks are pre-checked in the wizard; with nothing detected and no `--stack`, no stack is claimed.

Detection signals: `package.json` dependencies (React/Vue/Svelte/Node/mobile), or manifest files (`pyproject.toml`, `requirements.txt`, `go.mod`, `Cargo.toml`, `pubspec.yaml`).

## Supported stacks

| ID | Name | Covers |
| --- | --- | --- |
| `react` | React | React / Next.js / TypeScript |
| `vue` | Vue | Vue / Nuxt |
| `svelte` | Svelte | Svelte / SvelteKit |
| `python` | Python | Python / FastAPI / Django |
| `node` | Node.js | Node.js / Express |
| `go` | Go | Go / Gin / Echo |
| `rust` | Rust | Rust |
| `mobile` | Mobile | React Native / Flutter |

## What goes into AGENTS.md

Only what dxai can read from the repo, each with its source:

- **Declared versions** of the frameworks the stack signals key on, plus TypeScript (`package.json`).
- **Runtime and language settings**: Node `engines`, an explicit `"type"` (ES modules / CommonJS), the `go` directive, the Rust edition and `rust-version`, Python `requires-python`.
- **Package manager** from the lockfile (npm, pnpm, yarn, bun, uv, poetry, pipenv) or Corepack's `packageManager` field.
- **Commands** the repo defines: `package.json` scripts, conventional Makefile targets, then the toolchain's own (`go test ./...`, `cargo test`, `uv run pytest`).
- **Tooling** that is configured: linter, formatter, test framework, type checker, CI.
- **Monorepo** tools (workspaces, Turborepo, Nx, Lerna).

Claude Code (v2.1.281+), Codex, Cursor, Copilot, Devin and Antigravity read `AGENTS.md` natively, so they need nothing else. An agent that can't — Gemini CLI, or an older Claude Code — gets its own file (`GEMINI.md`, `CLAUDE.md`) that imports `AGENTS.md` rather than repeating it. See [Supported Agents](/reference/agents/#instruction-files). dxai never overwrites any of these files once they exist.
