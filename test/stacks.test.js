import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildAgentsMd, buildInstructionFile } from '../src/registry/stacks.js';

const CLAUDE = { name: 'CLAUDE.md', importLine: '@AGENTS.md' };
const GEMINI = { name: 'GEMINI.md', importLine: '@./AGENTS.md' };
const buildClaudeMd = (stacks, profile, opts) => buildInstructionFile(CLAUDE, 'Claude Code', stacks, profile, opts);
const buildGeminiMd = (stacks, profile, opts) => buildInstructionFile(GEMINI, 'Gemini CLI', stacks, profile, opts);

// The generated files land in other people's repos, so they must carry only
// facts dxai verified — no style dogma, no framework advice, no guesses.

const goProfile = {
  language: { frameworks: [], runtime: ['Go 1.24 (go.mod)'] },
  tooling: { linter: { type: 'golangci-lint', configFile: '.golangci.yml' }, formatter: null, testFramework: null, typeChecker: null, ci: { type: 'GitHub Actions', path: '.github/workflows/' }, packageManager: null },
  monorepo: { detected: false, type: null },
  commands: { test: 'make test', build: 'go build ./...' },
};

test('AGENTS.md states the detected facts and nothing else', () => {
  const md = buildAgentsMd(['go'], goProfile);
  assert.match(md, /^# AGENTS\.md/);
  assert.match(md, /- Stack: Go/);
  assert.match(md, /- Go 1\.24 \(go\.mod\)/);
  assert.match(md, /- Test: `make test`/);
  assert.match(md, /- Linter: golangci-lint \(`\.golangci\.yml`\)/);
  assert.match(md, /- CI: GitHub Actions/);
  // None of the old cross-stack rule lists or maturity notes.
  for (const junk of [/TypeScript/, /barrel/, /console\.log/, /[Mm]aturity/, /greenfield/, /Conventional commits/, /Gin or Echo/]) {
    assert.doesNotMatch(md, junk);
  }
});

test('AGENTS.md commands come out in a stable order', () => {
  const md = buildAgentsMd([], { ...goProfile, commands: { lint: 'l', test: 't', dev: 'd' } });
  assert.ok(md.indexOf('Dev server') < md.indexOf('- Test') && md.indexOf('- Test') < md.indexOf('- Lint'));
});

test('AGENTS.md for a directory with nothing detected says so instead of inventing a stack', () => {
  const md = buildAgentsMd([], { language: { frameworks: [], runtime: [] }, tooling: {}, monorepo: { detected: false }, commands: {} });
  assert.match(md, /Nothing detected yet/);
  assert.doesNotMatch(md, /Stack:/);
});

test('an agent\'s own instruction file imports AGENTS.md instead of repeating it', () => {
  const claude = buildClaudeMd(['go'], goProfile, { importAgentsMd: true });
  const gemini = buildGeminiMd(['go'], goProfile, { importAgentsMd: true });
  assert.match(claude, /^@AGENTS\.md$/m);
  assert.match(gemini, /^@\.\/AGENTS\.md$/m);
  for (const md of [claude, gemini]) {
    assert.doesNotMatch(md, /make test/, 'facts live only in AGENTS.md');
  }
  assert.match(claude, /Claude Code-specific/);
  assert.match(gemini, /Gemini CLI-specific/);
});

test('without an AGENTS.md to import, CLAUDE.md carries the facts itself', () => {
  const claude = buildClaudeMd(['go'], goProfile, { importAgentsMd: false });
  assert.doesNotMatch(claude, /@AGENTS\.md/);
  assert.match(claude, /- Test: `make test`/);
});
