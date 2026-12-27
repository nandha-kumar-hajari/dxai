import fs from 'fs-extra';
import path from 'path';

// Project detection feeds the generated AGENTS.md, so everything it reports must
// be a fact read from the repo — a manifest entry, a lockfile, a config file, a
// Makefile target — never a guess. Anything it can't verify it leaves out.

// ── Stack Signal Mapping ──

const STACK_SIGNALS = {
  react:  { deps: ['react', 'next', 'react-dom', '@remix-run/react'] },
  vue:    { deps: ['vue', 'nuxt', '@nuxt/kit'] },
  svelte: { deps: ['svelte', '@sveltejs/kit'] },
  node:   { deps: ['express', 'fastify', 'koa', 'hono', '@nestjs/core'] },
  python: { files: ['pyproject.toml', 'requirements.txt', 'setup.py', 'Pipfile'] },
  go:     { files: ['go.mod'] },
  rust:   { files: ['Cargo.toml'] },
  mobile: { deps: ['react-native', 'expo'], files: ['pubspec.yaml'] },
};

// JS dependencies worth naming with their declared version: the frameworks the
// stack signals key on, plus TypeScript. The version range is what the repo
// declares, which is what an agent needs to pick the right API.
const VERSIONED_DEPS = [...new Set([...Object.values(STACK_SIGNALS).flatMap((s) => s.deps || []), 'typescript'])];

// Any of these means "an existing project", not an empty directory.
const MANIFEST_FILES = [
  'package.json', 'pyproject.toml', 'requirements.txt', 'setup.py', 'Pipfile',
  'go.mod', 'Cargo.toml', 'pubspec.yaml', 'pom.xml', 'build.gradle', 'build.gradle.kts',
  'Gemfile', 'composer.json', 'mix.exs', 'Makefile',
];

function readText(cwd, file) {
  try { return fs.readFileSync(path.join(cwd, file), 'utf-8'); } catch { return null; }
}

// ── Manifest Detection ──

function detectManifests(cwd) {
  const manifests = { found: false, pkg: null, deps: {}, devDeps: {}, workspaces: null };
  manifests.found = MANIFEST_FILES.some((f) => fs.existsSync(path.join(cwd, f)));

  const pkgPath = path.join(cwd, 'package.json');
  if (fs.existsSync(pkgPath)) {
    try {
      const pkg = fs.readJsonSync(pkgPath);
      manifests.pkg = pkg;
      manifests.deps = pkg.dependencies || {};
      manifests.devDeps = pkg.devDependencies || {};
      manifests.workspaces = pkg.workspaces || null;
    } catch {
      // Malformed package.json
    }
  }

  return manifests;
}

// ── Stack Detection ──

function detectStacks(cwd, manifests) {
  const allDeps = { ...manifests.deps, ...manifests.devDeps };
  const detected = [];

  for (const [stackId, signals] of Object.entries(STACK_SIGNALS)) {
    const byDep = (signals.deps || []).some((dep) => allDeps[dep]);
    const byFile = (signals.files || []).some((f) => fs.existsSync(path.join(cwd, f)));
    if (byDep || byFile) detected.push(stackId);
  }

  return detected;
}

// ── Language / Framework Facts ──

// Declared versions and language settings, each with where it came from.
function detectLanguage(cwd, manifests) {
  const out = { frameworks: [], runtime: [] };
  const { pkg } = manifests;

  if (pkg) {
    const allDeps = { ...manifests.deps, ...manifests.devDeps };
    for (const name of VERSIONED_DEPS) {
      if (allDeps[name]) out.frameworks.push({ name, version: allDeps[name] });
    }
    if (pkg.engines?.node) out.runtime.push(`Node ${pkg.engines.node} (package.json engines)`);
    // Only an explicit "type" is a fact: without one, source is often ESM syntax
    // compiled by a bundler, so "CommonJS" would mislead as much as it informs.
    if (pkg.type === 'module') out.runtime.push('ES modules (package.json "type": "module")');
    else if (pkg.type === 'commonjs') out.runtime.push('CommonJS (package.json "type": "commonjs")');
  }

  const goMod = readText(cwd, 'go.mod');
  const goVersion = goMod?.match(/^go\s+(\S+)/m)?.[1];
  if (goVersion) out.runtime.push(`Go ${goVersion} (go.mod)`);

  const cargo = readText(cwd, 'Cargo.toml');
  const edition = cargo?.match(/^\s*edition\s*=\s*"([^"]+)"/m)?.[1];
  if (edition) out.runtime.push(`Rust edition ${edition} (Cargo.toml)`);
  const rustVersion = cargo?.match(/^\s*rust-version\s*=\s*"([^"]+)"/m)?.[1];
  if (rustVersion) out.runtime.push(`Rust ${rustVersion} minimum (Cargo.toml rust-version)`);

  const pyproject = readText(cwd, 'pyproject.toml');
  const requiresPython = pyproject?.match(/^\s*requires-python\s*=\s*"([^"]+)"/m)?.[1];
  if (requiresPython) out.runtime.push(`Python ${requiresPython} (pyproject.toml requires-python)`);

  return out;
}

// ── Tooling Detection ──

// A `[tool.<name>]` table in pyproject.toml (the usual home of Python tool config).
const pyprojectHasTool = (pyproject, tool) => new RegExp(`^\\s*\\[tool\\.${tool}[\\].]`, 'm').test(pyproject || '');

// pytest listed as a dependency: a quoted requirement ("pytest>=8"), a Poetry
// key (`pytest = "^8"`) or a requirements line. The bare word in a comment
// ("# TODO: add pytest") is not a dependency.
const listsPytest = (text) => /["']pytest(?:[<>=~!;[\s]|["'])|^\s*pytest\s*=|^pytest\b/m.test(text || '');

function detectTooling(cwd, pkg) {
  const tooling = {
    linter: null,
    formatter: null,
    testFramework: null,
    typeChecker: null,
    ci: null,
    packageManager: null,
  };

  const exists = (f) => fs.existsSync(path.join(cwd, f));
  const firstFile = (files) => files.find(exists) || null;
  const pyproject = readText(cwd, 'pyproject.toml');

  const linterChecks = [
    { type: 'eslint', files: ['.eslintrc', '.eslintrc.js', '.eslintrc.cjs', '.eslintrc.json', '.eslintrc.yml', 'eslint.config.js', 'eslint.config.mjs', 'eslint.config.cjs', 'eslint.config.ts'] },
    { type: 'biome', files: ['biome.json', 'biome.jsonc'] },
    { type: 'ruff', files: ['ruff.toml', '.ruff.toml'], pyproject: 'ruff' },
    { type: 'flake8', files: ['.flake8'], pyproject: 'flake8' },
    { type: 'golangci-lint', files: ['.golangci.yml', '.golangci.yaml', '.golangci.toml'] },
  ];
  for (const check of linterChecks) {
    const file = firstFile(check.files) || (check.pyproject && pyprojectHasTool(pyproject, check.pyproject) ? 'pyproject.toml' : null);
    if (file) { tooling.linter = { type: check.type, configFile: file }; break; }
  }

  const formatterChecks = [
    { type: 'prettier', files: ['.prettierrc', '.prettierrc.js', '.prettierrc.cjs', '.prettierrc.json', '.prettierrc.yml', 'prettier.config.js', 'prettier.config.mjs', 'prettier.config.cjs'] },
    { type: 'biome', files: ['biome.json', 'biome.jsonc'] },
    { type: 'black', files: [], pyproject: 'black' },
    { type: 'ruff', files: [], pyproject: 'ruff.format' },
    { type: 'rustfmt', files: ['rustfmt.toml', '.rustfmt.toml'] },
  ];
  for (const check of formatterChecks) {
    const file = firstFile(check.files) || (check.pyproject && pyprojectHasTool(pyproject, check.pyproject) ? 'pyproject.toml' : null);
    if (file) { tooling.formatter = { type: check.type, configFile: file }; break; }
  }

  const allDeps = { ...(pkg?.dependencies || {}), ...(pkg?.devDependencies || {}) };
  if (allDeps['vitest']) tooling.testFramework = { type: 'vitest' };
  else if (allDeps['jest']) tooling.testFramework = { type: 'jest' };
  else if (allDeps['mocha']) tooling.testFramework = { type: 'mocha' };
  else if (exists('pytest.ini') || pyprojectHasTool(pyproject, 'pytest') || listsPytest(pyproject) || listsPytest(readText(cwd, 'requirements-dev.txt')) || listsPytest(readText(cwd, 'requirements.txt'))) {
    tooling.testFramework = { type: 'pytest' };
  }

  if (allDeps['typescript'] && exists('tsconfig.json')) tooling.typeChecker = { type: 'tsc', configFile: 'tsconfig.json' };
  else if (exists('mypy.ini') || pyprojectHasTool(pyproject, 'mypy')) tooling.typeChecker = { type: 'mypy', configFile: exists('mypy.ini') ? 'mypy.ini' : 'pyproject.toml' };

  if (exists('.github/workflows')) {
    tooling.ci = { type: 'GitHub Actions', path: '.github/workflows/' };
  } else if (exists('.gitlab-ci.yml')) {
    tooling.ci = { type: 'GitLab CI', path: '.gitlab-ci.yml' };
  } else if (exists('.circleci')) {
    tooling.ci = { type: 'CircleCI', path: '.circleci/' };
  }

  if (exists('pnpm-lock.yaml')) tooling.packageManager = 'pnpm';
  else if (exists('yarn.lock')) tooling.packageManager = 'yarn';
  else if (exists('bun.lockb') || exists('bun.lock')) tooling.packageManager = 'bun';
  else if (exists('package-lock.json')) tooling.packageManager = 'npm';
  else if (exists('uv.lock')) tooling.packageManager = 'uv';
  else if (exists('poetry.lock')) tooling.packageManager = 'poetry';
  else if (exists('Pipfile.lock')) tooling.packageManager = 'pipenv';
  else if (typeof pkg?.packageManager === 'string') {
    // Corepack's `"packageManager": "pnpm@9.1.0"` names it even without a lockfile.
    tooling.packageManager = pkg.packageManager.split('@')[0] || null;
  }

  return tooling;
}

// ── Command Extraction ──

const COMMAND_KEYS = {
  dev: ['dev', 'start:dev', 'serve'],
  test: ['test', 'test:unit', 'test:all'],
  build: ['build'],
  lint: ['lint', 'lint:fix'],
  format: ['format', 'fmt'],
  typecheck: ['typecheck', 'type-check', 'types:check', 'check-types', 'check'],
};

// package.json scripts, run through the detected package manager. `bun test`
// and `pnpm test`-style shorthands differ (`bun test` runs Bun's own runner, not
// the script), so everything but npm's `test` goes through `<pm> run`.
function scriptCommands(pkg, packageManager) {
  const commands = {};
  if (!pkg?.scripts) return commands;
  const pm = ['npm', 'pnpm', 'yarn', 'bun'].includes(packageManager) ? packageManager : 'npm';
  for (const [key, names] of Object.entries(COMMAND_KEYS)) {
    const name = names.find((n) => pkg.scripts[n]);
    if (!name) continue;
    commands[key] = pm === 'npm' && name === 'test' ? 'npm test' : `${pm} run ${name}`;
  }
  return commands;
}

// Makefile targets with a conventional name. `check` is left out: in a
// Makefile it usually means "run every check", not a type check.
const MAKE_TARGETS = {
  dev: ['dev', 'run', 'serve'],
  test: ['test'],
  build: ['build'],
  lint: ['lint'],
  format: ['format', 'fmt'],
  typecheck: ['typecheck', 'type-check'],
};
function makeCommands(cwd) {
  const makefile = readText(cwd, 'Makefile');
  if (!makefile) return {};
  const targets = new Set([...makefile.matchAll(/^([A-Za-z0-9][A-Za-z0-9_.-]*)\s*:(?!=)/gm)].map((m) => m[1]));
  const commands = {};
  for (const [key, names] of Object.entries(MAKE_TARGETS)) {
    const name = names.find((n) => targets.has(n));
    if (name) commands[key] = `make ${name}`;
  }
  return commands;
}

// The toolchain's own commands, which hold for any project of that kind.
function toolchainCommands(cwd, tooling) {
  const exists = (f) => fs.existsSync(path.join(cwd, f));
  if (exists('go.mod')) {
    return {
      test: 'go test ./...',
      build: 'go build ./...',
      ...(tooling.linter?.type === 'golangci-lint' ? { lint: 'golangci-lint run' } : {}),
    };
  }
  if (exists('Cargo.toml')) {
    return { test: 'cargo test', build: 'cargo build', lint: 'cargo clippy --all-targets', format: 'cargo fmt' };
  }
  const run = { uv: 'uv run ', poetry: 'poetry run ', pipenv: 'pipenv run ' }[tooling.packageManager] || '';
  const py = {};
  if (tooling.testFramework?.type === 'pytest') py.test = `${run}pytest`;
  if (tooling.linter?.type === 'ruff') py.lint = `${run}ruff check .`;
  if (tooling.formatter?.type === 'ruff') py.format = `${run}ruff format .`;
  else if (tooling.formatter?.type === 'black') py.format = `${run}black .`;
  if (tooling.typeChecker?.type === 'mypy') py.typecheck = `${run}mypy .`;
  return py;
}

// First source wins per command: package.json scripts, then Makefile targets
// (both are what the repo itself defines), then the toolchain defaults.
function extractCommands(cwd, pkg, tooling) {
  return { ...toolchainCommands(cwd, tooling), ...makeCommands(cwd), ...scriptCommands(pkg, tooling.packageManager) };
}

// ── Monorepo Detection ──

function detectMonorepo(cwd, manifests) {
  const exists = (f) => fs.existsSync(path.join(cwd, f));
  const tools = [];
  if (manifests.workspaces) tools.push('npm workspaces');
  if (exists('pnpm-workspace.yaml')) tools.push('pnpm workspaces');
  if (exists('lerna.json')) tools.push('Lerna');
  if (exists('nx.json')) tools.push('Nx');
  if (exists('turbo.json')) tools.push('Turborepo');
  return { detected: tools.length > 0, type: tools.length ? tools.join(' + ') : null, tools };
}

// ── Main Export ──

export function detectProject(cwd) {
  const manifests = detectManifests(cwd);
  const tooling = detectTooling(cwd, manifests.pkg);
  return {
    exists: manifests.found,
    detectedStacks: detectStacks(cwd, manifests),
    language: detectLanguage(cwd, manifests),
    tooling,
    monorepo: detectMonorepo(cwd, manifests),
    commands: extractCommands(cwd, manifests.pkg, tooling),
  };
}
