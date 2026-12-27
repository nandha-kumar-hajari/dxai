import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'fs-extra';
import path from 'path';
import os from 'os';
import { detectProject } from '../src/detect-project.js';

let tmp;
beforeEach(() => { tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dxai-dp-')); });
afterEach(() => { if (tmp) fs.removeSync(tmp); });

const write = (rel, content) => fs.outputFileSync(path.join(tmp, rel), content);

test('an empty directory is not a project and reports no facts', () => {
  const p = detectProject(tmp);
  assert.equal(p.exists, false);
  assert.deepEqual(p.detectedStacks, []);
  assert.deepEqual(p.language, { frameworks: [], runtime: [] });
  assert.deepEqual(p.commands, {});
});

test('detects react via package.json deps, with the declared versions', () => {
  fs.writeJsonSync(path.join(tmp, 'package.json'), {
    name: 'x',
    dependencies: { react: '^19.0.0', next: '15.3.0' },
    devDependencies: { typescript: '^5.6.0' },
  });
  const p = detectProject(tmp);
  assert.equal(p.exists, true);
  assert.ok(p.detectedStacks.includes('react'));
  assert.deepEqual(p.language.frameworks, [
    { name: 'react', version: '^19.0.0' }, { name: 'next', version: '15.3.0' }, { name: 'typescript', version: '^5.6.0' },
  ]);
});

test('module system is reported only when package.json says so', () => {
  fs.writeJsonSync(path.join(tmp, 'package.json'), { name: 'x', type: 'commonjs', engines: { node: '>=20' } });
  assert.deepEqual(detectProject(tmp).language.runtime, [
    'Node >=20 (package.json engines)', 'CommonJS (package.json "type": "commonjs")',
  ]);
  fs.writeJsonSync(path.join(tmp, 'package.json'), { name: 'x' });
  assert.deepEqual(detectProject(tmp).language.runtime, [], 'no "type" is not evidence of CommonJS');
});

test('a Java, Django or Makefile-only repo is an existing project, not an empty directory', () => {
  for (const file of ['pom.xml', 'requirements.txt', 'Makefile']) {
    const dir = fs.mkdtempSync(path.join(tmp, 'p-'));
    fs.writeFileSync(path.join(dir, file), '');
    assert.equal(detectProject(dir).exists, true, file);
  }
});

test('python: tools configured in pyproject.toml, uv, and commands run through it', () => {
  write('pyproject.toml', [
    '[project]', 'requires-python = ">=3.12"', 'dependencies = ["fastapi"]',
    '[dependency-groups]', 'dev = ["pytest>=8", "ruff"]',
    '[tool.ruff]', 'line-length = 100', '[tool.ruff.format]', 'quote-style = "double"', '[tool.mypy]', 'strict = true',
  ].join('\n'));
  write('uv.lock', '');
  const p = detectProject(tmp);
  assert.ok(p.detectedStacks.includes('python'));
  assert.deepEqual(p.language.runtime, ['Python >=3.12 (pyproject.toml requires-python)']);
  assert.equal(p.tooling.packageManager, 'uv');
  assert.equal(p.tooling.testFramework?.type, 'pytest');
  assert.deepEqual(p.tooling.linter, { type: 'ruff', configFile: 'pyproject.toml' });
  assert.deepEqual(p.tooling.formatter, { type: 'ruff', configFile: 'pyproject.toml' });
  assert.equal(p.tooling.typeChecker?.type, 'mypy');
  assert.deepEqual(p.commands, {
    test: 'uv run pytest', lint: 'uv run ruff check .', format: 'uv run ruff format .', typecheck: 'uv run mypy .',
  });
});

test('pytest mentioned only in a comment is not a test framework', () => {
  write('pyproject.toml', '[project]\nname = "x"\n# TODO: add pytest later\n');
  assert.equal(detectProject(tmp).tooling.testFramework, null);
});

test('go: version from go.mod, toolchain commands, Makefile targets win', () => {
  write('go.mod', 'module example.com/svc\n\ngo 1.24\n');
  write('.golangci.yml', 'version: "2"\n');
  let p = detectProject(tmp);
  assert.deepEqual(p.language.runtime, ['Go 1.24 (go.mod)']);
  assert.deepEqual(p.commands, { test: 'go test ./...', build: 'go build ./...', lint: 'golangci-lint run' });

  write('Makefile', 'test:\n\tgo test -race ./...\ncheck: lint test\nlint:\n\tgolangci-lint run\nVAR := x\n');
  p = detectProject(tmp);
  assert.equal(p.commands.test, 'make test', 'the repo\'s own target beats the toolchain default');
  assert.equal(p.commands.typecheck, undefined, '`make check` is not a type check');
});

test('rust: edition and rust-version from Cargo.toml, cargo commands', () => {
  write('Cargo.toml', '[package]\nname = "x"\nedition = "2024"\nrust-version = "1.85"\n');
  const p = detectProject(tmp);
  assert.deepEqual(p.language.runtime, ['Rust edition 2024 (Cargo.toml)', 'Rust 1.85 minimum (Cargo.toml rust-version)']);
  assert.equal(p.commands.test, 'cargo test');
  assert.equal(p.commands.lint, 'cargo clippy --all-targets');
});

test('every monorepo tool is reported, not just the first', () => {
  fs.writeJsonSync(path.join(tmp, 'package.json'), { name: 'x', workspaces: ['packages/*'] });
  write('turbo.json', '{}');
  const p = detectProject(tmp);
  assert.equal(p.monorepo.detected, true);
  assert.equal(p.monorepo.type, 'npm workspaces + Turborepo');
});

test('commands go through the detected package manager; bun uses `bun run`, not its own test runner', () => {
  write('pnpm-lock.yaml', '');
  fs.writeJsonSync(path.join(tmp, 'package.json'), {
    name: 'x',
    scripts: { dev: 'vite', build: 'vite build', lint: 'eslint .', test: 'vitest', check: 'svelte-check' },
  });
  let p = detectProject(tmp);
  assert.equal(p.tooling.packageManager, 'pnpm');
  assert.deepEqual(p.commands, { dev: 'pnpm run dev', test: 'pnpm run test', build: 'pnpm run build', lint: 'pnpm run lint', typecheck: 'pnpm run check' });

  fs.removeSync(path.join(tmp, 'pnpm-lock.yaml'));
  write('bun.lock', '');
  p = detectProject(tmp);
  assert.equal(p.commands.test, 'bun run test');

  fs.removeSync(path.join(tmp, 'bun.lock'));
  write('package-lock.json', '{}');
  assert.equal(detectProject(tmp).commands.test, 'npm test');
});

test('corepack packageManager names the manager when there is no lockfile', () => {
  fs.writeJsonSync(path.join(tmp, 'package.json'), { name: 'x', packageManager: 'pnpm@9.12.0' });
  assert.equal(detectProject(tmp).tooling.packageManager, 'pnpm');
});

test('detects ESLint via flat config', () => {
  fs.writeJsonSync(path.join(tmp, 'package.json'), { name: 'x' });
  fs.writeFileSync(path.join(tmp, 'eslint.config.js'), 'export default [];');
  const p = detectProject(tmp);
  assert.equal(p.tooling.linter?.type, 'eslint');
});
