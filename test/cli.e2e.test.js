import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'child_process';
import fs from 'fs-extra';
import path from 'path';
import os from 'os';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const CLI = path.join(__dirname, '..', 'bin', 'cli.js');
const node = process.execPath;

// Spawn the CLI as a real subprocess. Offline commands only — no network.
// CI is dropped from the inherited env: CI=true switches the CLI to JSON output,
// and GitHub Actions always sets it.
function runCli(args, opts = {}) {
  const { CI: _ci, ...env } = process.env;
  return spawnSync(node, [CLI, ...args], {
    encoding: 'utf8',
    env: { ...env, ...(opts.env || {}) },
    cwd: opts.cwd || process.cwd(),
  });
}

let tmpHome;
let proj;
beforeEach(() => {
  tmpHome = fs.mkdtempSync(path.join(os.tmpdir(), 'dxai-e2e-'));
  proj = path.join(tmpHome, 'proj');
  fs.ensureDirSync(proj);
});
afterEach(() => { if (tmpHome) fs.removeSync(tmpHome); });

// Isolate HOME so the CLI reads empty manifests + bundled registry, not the dev's
// real config. The cwd is a project inside it: project mode refuses to run in
// the home directory itself.
const isolated = () => ({ env: { HOME: tmpHome, USERPROFILE: tmpHome }, cwd: proj });

test('e2e: --version prints a semver', () => {
  const r = runCli(['--version']);
  assert.equal(r.status, 0);
  assert.match(r.stdout.trim(), /^\d+\.\d+\.\d+/);
});

test('e2e: --help exits 0 with usage', () => {
  const r = runCli(['--help']);
  assert.equal(r.status, 0);
  assert.match(r.stdout, /Usage:|Examples:/);
});

test('e2e: list --json emits parseable JSON', () => {
  const r = runCli(['list', '--json'], isolated());
  assert.equal(r.status, 0);
  assert.doesNotThrow(() => JSON.parse(r.stdout));
});

test('e2e: doctor --json emits parseable JSON with a summary', () => {
  const r = runCli(['doctor', '--json'], isolated());
  // doctor exits 1 only on errors; either way it prints JSON to stdout first.
  const parsed = JSON.parse(r.stdout);
  assert.ok('summary' in parsed);
  assert.ok(Array.isArray(parsed.findings));
});

test('e2e: cleanup --yes --dry-run --json emits a structured report, touches nothing', () => {
  const r = runCli(['cleanup', '--yes', '--dry-run', '--json'], isolated());
  assert.equal(r.status, 0);
  const parsed = JSON.parse(r.stdout);
  assert.equal(parsed.ok, true);
  assert.equal(parsed.dryRun, true);
  assert.equal(parsed.scope, 'both');
  assert.ok('system' in parsed && 'project' in parsed);
  // Isolated HOME/cwd hold nothing dxai-managed — nothing may be listed for removal.
  assert.deepEqual(parsed.project.files, []);
});

test('e2e: cleanup rejects an unknown scope', () => {
  const r = runCli(['cleanup', 'everything', '--json'], isolated());
  assert.notEqual(r.status, 0);
  assert.match(r.stderr, /Unknown cleanup scope/);
});

// ── Regressions from the 1.0.1 sandbox run ──

test('e2e: an unknown subcommand is named, not reported as an argument to the hidden default command', () => {
  const r = runCli(['bogus'], isolated());
  assert.equal(r.status, 1);
  assert.match(r.stderr, /unknown command 'bogus'/);
  assert.doesNotMatch(r.stderr, /too many arguments/);
});

test('e2e: an expected failure prints one message, not a stack trace', () => {
  const r = runCli(['apply', 'no-such-profile', '--dry-run'], isolated());
  assert.equal(r.status, 1);
  assert.match(r.stderr, /^Error: Profile not found: no-such-profile/);
  assert.doesNotMatch(r.stderr, /^\s+at /m);
  const dbg = runCli(['apply', 'no-such-profile', '--dry-run'], { ...isolated(), env: { ...isolated().env, DXAI_DEBUG: '1' } });
  assert.match(dbg.stderr, /^\s+at /m); // opt-in stack for bug reports
});

test('e2e: a prompt without a terminal fails fast with a --yes hint instead of hanging', () => {
  // spawnSync pipes stdin, so this used to block on the scope prompt forever.
  const r = runCli(['cleanup', '--dry-run'], isolated());
  assert.equal(r.status, 1);
  assert.match(r.stderr, /interactive terminal/);
  assert.match(r.stderr, /--yes/);
});

test('e2e: save-profile rejects unknown ids up front', () => {
  const r = runCli(['save-profile', 'bad', '--agents', 'nope', '--mcp', 'nada'], isolated());
  assert.equal(r.status, 1);
  assert.match(r.stderr, /Unknown agent ID\(s\): nope\. Known:/);
  assert.ok(!fs.existsSync(path.join(tmpHome, '.dxai', 'profiles', 'bad.json')));
  const ok = runCli(['save-profile', 'good', '--agents', 'windsurf', '--mcp', 'github', '--json'], isolated());
  assert.equal(ok.status, 0, ok.stderr);
  assert.deepEqual(JSON.parse(ok.stdout).profile.agents, ['devin-desktop']); // former id normalised
});

test('e2e: cleanup never deletes a user\'s own home-level skill that shares a catalogue id', () => {
  const mine = path.join(tmpHome, '.claude', 'skills', 'frontend-design', 'SKILL.md');
  fs.outputFileSync(mine, '# mine, not dxai\'s');
  const r = runCli(['cleanup', 'system', '--yes', '--json'], isolated());
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(JSON.parse(r.stdout).system.skills, []);
  assert.ok(fs.existsSync(mine));
});

test('e2e: project cleanup removes generated Cursor command skills and empty project MCP files', () => {
  const init = runCli(['init', '--yes', '--json', '--no-update', '--agents', 'cursor,claude-code', '--stack', 'node', '--mcp', 'github',
    '--features', 'cursor-commands,project-mcp'], isolated());
  assert.equal(init.status, 0, init.stderr);
  assert.ok(fs.existsSync(path.join(proj, '.cursor', 'skills', 'pr', 'SKILL.md')));
  assert.ok(fs.existsSync(path.join(proj, '.mcp.json')));

  const r = runCli(['cleanup', 'project', '--yes', '--json'], isolated());
  assert.equal(r.status, 0, r.stderr);
  const report = JSON.parse(r.stdout);
  assert.ok(report.project.files.some((f) => f.endsWith(path.join('pr', 'SKILL.md'))));
  assert.ok(!fs.existsSync(path.join(proj, '.cursor', 'skills', 'pr')));
  assert.ok(!fs.existsSync(path.join(proj, '.mcp.json')), '.mcp.json should be deleted, not left as {}');
  assert.ok(!fs.existsSync(path.join(proj, '.cursor', 'mcp.json')));
  const manifest = fs.readJsonSync(path.join(proj, '.dxai', 'manifest.json'));
  assert.deepEqual(manifest.mcp, {});
});

test('e2e: project cleanup removes skills its manifest recorded inside the project, never paths outside it', () => {
  const inside = path.join(proj, '.agents', 'skills', 'docx');
  const mirror = path.join(proj, '.claude', 'skills', 'docx');
  const outside = fs.mkdtempSync(path.join(os.tmpdir(), 'dxai-outside-'));
  const outsideSkill = path.join(outside, 'docx');
  for (const d of [inside, mirror, outsideSkill]) fs.outputFileSync(path.join(d, 'SKILL.md'), '# docx');
  fs.outputJsonSync(path.join(proj, 'skills-lock.json'), { version: 1, skills: { docx: {} } });
  fs.outputJsonSync(path.join(proj, '.dxai', 'manifest.json'), {
    version: 1, agents: [], mcp: {}, tools: {}, files: [],
    skills: { docx: { addedAt: 'x', path: path.join(proj, '.agents', 'skills'), dirs: [inside, mirror, outsideSkill] } },
  });
  try {
    const r = runCli(['cleanup', 'project', '--yes', '--json'], isolated());
    assert.equal(r.status, 0, r.stderr);
    const report = JSON.parse(r.stdout);
    assert.equal(report.project.skills.length, 2);
    assert.ok(!fs.existsSync(inside) && !fs.existsSync(mirror));
    assert.ok(fs.existsSync(path.join(outsideSkill, 'SKILL.md')), 'a manifest path outside the project must be ignored');
    assert.ok(!fs.existsSync(path.join(proj, 'skills-lock.json')), 'orphaned skills-lock.json is removed');
    assert.ok(!fs.existsSync(path.join(proj, '.agents')), 'emptied skill dirs are removed');
    // The entry survives only for the directory that was (rightly) left alone.
    assert.deepEqual(fs.readJsonSync(path.join(proj, '.dxai', 'manifest.json')).skills.docx.dirs, [outsideSkill]);
  } finally {
    fs.removeSync(outside);
  }
});

// ── Cleanup touches only what a manifest recorded (2026-09-26 audit) ──

// Snapshot every file under `dir` (path → content) so a test can prove nothing changed.
function snapshotTree(dir) {
  const out = {};
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else out[path.relative(dir, p)] = fs.readFileSync(p, 'utf8');
    }
  };
  walk(dir);
  return out;
}

test('e2e: cleanup in a project dxai never touched removes nothing — not rules, ignores or servers that share catalogue names', () => {
  fs.outputFileSync(path.join(proj, '.cursor', 'rules', 'team.mdc'), '---\nalwaysApply: true\n---\nUse tabs.\n');
  fs.outputFileSync(path.join(proj, '.cursor', 'commands', 'deploy.md'), '# deploy\n');
  fs.outputFileSync(path.join(proj, '.cursorignore'), 'secrets/\n');
  fs.outputJsonSync(path.join(proj, '.mcp.json'), { mcpServers: { playwright: { command: 'my-own-playwright' } } });
  fs.outputJsonSync(path.join(proj, '.vscode', 'mcp.json'), { servers: { github: { type: 'http', url: 'https://gh.internal/mcp' } } });
  fs.outputJsonSync(path.join(tmpHome, '.cursor', 'mcp.json'), { mcpServers: { github: { url: 'https://gh.internal/mcp' } } });
  fs.outputFileSync(path.join(tmpHome, '.codex', 'config.toml'), '# mine\n[mcp_servers.memory]\ncommand = "npx"\n');
  const before = snapshotTree(tmpHome);

  const r = runCli(['cleanup', '--yes', '--json'], isolated());
  assert.equal(r.status, 0, r.stderr);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true);
  assert.deepEqual(report.system.mcp, {});
  assert.deepEqual(report.project.files, []);
  assert.deepEqual(report.project.mcp, {});
  assert.deepEqual(snapshotTree(tmpHome), before, 'every file is byte-identical afterwards');
});

test('e2e: cleanup removes the server dxai added, keeps the user\'s own in the same file, and snapshots it first', () => {
  const cursorMcp = path.join(tmpHome, '.cursor', 'mcp.json');
  fs.outputJsonSync(cursorMcp, { mcpServers: { github: { url: 'https://gh.internal/mcp' } } });
  const add = runCli(['add', 'context7', '--agents', 'cursor', '--yes', '--json'], isolated());
  assert.equal(add.status, 0, add.stderr);

  const r = runCli(['cleanup', 'system', '--yes', '--json'], isolated());
  assert.equal(r.status, 0, r.stderr);
  const report = JSON.parse(r.stdout);
  assert.deepEqual(report.system.mcp, { cursor: ['context7'] });
  assert.deepEqual(Object.keys(fs.readJsonSync(cursorMcp).mcpServers), ['github']);
  assert.equal(report.system.snapshots.length, 1);
  assert.ok(fs.readJsonSync(report.system.snapshots[0]).mcpServers.context7, 'the snapshot holds the pre-cleanup file');

  const list = runCli(['rollback', '--list', '--json'], isolated());
  assert.equal(JSON.parse(list.stdout).available[0].original, cursorMcp);
});

test('e2e: cleanup keeps a generated file the user has edited since', () => {
  const init = runCli(['init', '--yes', '--json', '--no-update', '--agents', 'cursor', '--stack', 'node', '--features', 'cursor-commands,cursor-ignore'], isolated());
  assert.equal(init.status, 0, init.stderr);
  const pr = path.join(proj, '.cursor', 'skills', 'pr', 'SKILL.md');
  fs.appendFileSync(pr, '\nAlways open PRs as drafts.\n');

  const r = runCli(['cleanup', 'project', '--yes', '--json'], isolated());
  assert.equal(r.status, 0, r.stderr);
  const report = JSON.parse(r.stdout);
  assert.ok(report.project.skippedFiles.includes(path.join('.cursor', 'skills', 'pr', 'SKILL.md')));
  assert.ok(fs.existsSync(pr), 'the edited file survives');
  assert.ok(!fs.existsSync(path.join(proj, '.cursorignore')), 'an untouched generated file is still removed');
});

test('e2e: project mode refuses to run in the home directory, where project paths are the global configs', () => {
  const home = { env: isolated().env, cwd: tmpHome };
  const init = runCli(['init', '--yes', '--json', '--no-update', '--agents', 'cursor', '--stack', 'node'], home);
  assert.equal(init.status, 1);
  assert.match(init.stderr, /home directory/);
  assert.ok(!fs.existsSync(path.join(tmpHome, 'AGENTS.md')));
  assert.ok(!fs.existsSync(path.join(tmpHome, '.cursor')));

  const cleanup = runCli(['cleanup', '--yes', '--json'], home);
  assert.equal(cleanup.status, 0, cleanup.stderr);
  assert.deepEqual(JSON.parse(cleanup.stdout).project, { skipped: 'home directory' });
  assert.equal(runCli(['cleanup', 'project', '--yes', '--json'], home).status, 1);
});

test('e2e: cleanup and remove exit non-zero, and keep the manifest record, when a config cannot be parsed', () => {
  const cursorMcp = path.join(tmpHome, '.cursor', 'mcp.json');
  assert.equal(runCli(['add', 'context7', '--agents', 'cursor', '--yes', '--json'], isolated()).status, 0);
  fs.writeFileSync(cursorMcp, '{ "mcpServers": { // a comment\n } }');

  const r = runCli(['cleanup', 'system', '--yes', '--json'], isolated());
  assert.equal(r.status, 1);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, false);
  assert.match(report.errors[0], /Could not parse/);
  const manifest = fs.readJsonSync(path.join(tmpHome, '.dxai', 'manifest.json'));
  assert.ok(manifest.mcp.cursor.context7, 'an unreadable config proves nothing — the record stays');

  const rm = runCli(['remove', 'context7', '--agents', 'cursor', '--json'], isolated());
  assert.equal(rm.status, 1);
  assert.equal(JSON.parse(rm.stdout).ok, false);
});

test('e2e: system --yes never installs automation tools (global npm installs) unless they are named', () => {
  const r = runCli(['system', '--yes', '--json', '--no-update', '--agents', 'cursor', '--mcp', 'context7', '--skills', ''], isolated());
  assert.equal(r.status, 0, r.stderr);
  const out = JSON.parse(r.stdout);
  assert.deepEqual(out.system.tools, []);
  assert.equal(out.system.results.tools, null);

  const saved = runCli(['save-profile', 'team', '--agents', 'cursor', '--tools', 'agent-browser', '--json'], isolated());
  assert.equal(saved.status, 0, saved.stderr);
  assert.deepEqual(JSON.parse(saved.stdout).profile.tools, ['agent-browser']); // opting in is explicit and reproducible
  assert.equal(runCli(['save-profile', 'bad', '--tools', 'nope'], isolated()).status, 1);
});
