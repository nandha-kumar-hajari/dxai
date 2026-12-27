import { TECH_STACKS } from '../../src/registry/stacks.js';
import { writePage, mdTable } from './lib/render.mjs';

export default function generate() {
  const sections = [];

  sections.push(
    'Stacks dxai recognizes in your project. The stack only labels the generated `AGENTS.md`: dxai writes **facts it verified in the repo**, not style rules or framework advice.',
    '',
    'Pass `--stack <id1>,<id2>` for non-interactive runs. Detected stacks are pre-checked in the wizard; with nothing detected and no `--stack`, no stack is claimed.',
    '',
    'Detection signals: `package.json` dependencies (React/Vue/Svelte/Node/mobile), or manifest files (`pyproject.toml`, `requirements.txt`, `go.mod`, `Cargo.toml`, `pubspec.yaml`).',
    '',
  );

  sections.push('## Supported stacks');
  sections.push('');
  sections.push(mdTable(['ID', 'Name', 'Covers'], TECH_STACKS.map((s) => ['`' + s.id + '`', s.name, s.label])));
  sections.push('');

  sections.push('## What goes into AGENTS.md');
  sections.push('');
  sections.push('Only what dxai can read from the repo, each with its source:');
  sections.push('');
  sections.push('- **Declared versions** of the frameworks the stack signals key on, plus TypeScript (`package.json`).');
  sections.push('- **Runtime and language settings**: Node `engines`, an explicit `"type"` (ES modules / CommonJS), the `go` directive, the Rust edition and `rust-version`, Python `requires-python`.');
  sections.push('- **Package manager** from the lockfile (npm, pnpm, yarn, bun, uv, poetry, pipenv) or Corepack\'s `packageManager` field.');
  sections.push('- **Commands** the repo defines: `package.json` scripts, conventional Makefile targets, then the toolchain\'s own (`go test ./...`, `cargo test`, `uv run pytest`).');
  sections.push('- **Tooling** that is configured: linter, formatter, test framework, type checker, CI.');
  sections.push('- **Monorepo** tools (workspaces, Turborepo, Nx, Lerna).');
  sections.push('');
  sections.push('Claude Code (v2.1.281+), Codex, Cursor, Copilot, Devin and Antigravity read `AGENTS.md` natively, so they need nothing else. An agent that can\'t — Gemini CLI, or an older Claude Code — gets its own file (`GEMINI.md`, `CLAUDE.md`) that imports `AGENTS.md` rather than repeating it. See [Supported Agents](/reference/agents/#instruction-files). dxai never overwrites any of these files once they exist.');

  writePage({
    relativePath: 'registry/stacks.md',
    frontmatter: {
      title: 'Tech Stacks',
      description: `${TECH_STACKS.length} stacks recognized; the generated AGENTS.md states only facts verified in the repo.`,
    },
    sourceLabel: 'src/registry/stacks.js (TECH_STACKS), src/detect-project.js — generator: scripts/docs/gen-stacks.mjs',
    body: sections.join('\n'),
  });
}
