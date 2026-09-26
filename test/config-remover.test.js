import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'fs-extra';
import path from 'path';
import os from 'os';
import {
  scanJsonMcpConfig, removeJsonMcpServers,
  scanTomlMcpConfig, removeTomlMcpServers,
  scanBackupFiles, recordedProjectFiles,
  outputHasServerId, claudeMcpServerNames,
} from '../src/config-remover.js';
import { fileSha256 } from '../src/manifest.js';

let tmp;
beforeEach(() => { tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dxai-rm-')); });
afterEach(() => { if (tmp) fs.removeSync(tmp); });

test('scanJsonMcpConfig finds known IDs', () => {
  const p = path.join(tmp, 'mcp.json');
  fs.writeJsonSync(p, { mcpServers: { github: {}, custom: {} } });
  const found = scanJsonMcpConfig(p, 'mcpServers', ['github', 'context7']);
  assert.deepEqual(found, ['github']);
});

test('removeJsonMcpServers cleans empty mcpKey object', () => {
  const p = path.join(tmp, 'mcp.json');
  fs.writeJsonSync(p, { mcpServers: { github: {} } });
  removeJsonMcpServers(p, 'mcpServers', ['github']);
  const after = fs.readJsonSync(p);
  assert.equal('mcpServers' in after, false);
});

test('scanTomlMcpConfig matches section headers', () => {
  const p = path.join(tmp, 'config.toml');
  fs.writeFileSync(p, '[mcp_servers.github]\ncommand = "x"\n\n[mcp_servers.custom]\n');
  const found = scanTomlMcpConfig(p, ['github', 'context7']);
  assert.deepEqual(found, ['github']);
});

test('removeTomlMcpServers strips section block', () => {
  const p = path.join(tmp, 'config.toml');
  fs.writeFileSync(p, '[mcp_servers.github]\ncommand = "x"\n\n[mcp_servers.custom]\nfoo = "bar"\n');
  removeTomlMcpServers(p, ['github']);
  const content = fs.readFileSync(p, 'utf8');
  assert.doesNotMatch(content, /\[mcp_servers\.github\]/);
  assert.match(content, /\[mcp_servers\.custom\]/);
});

test('scanBackupFiles is specific to the configured filename', () => {
  fs.writeFileSync(path.join(tmp, 'mcp.json.bak.2025-01-01'), '{}');
  fs.writeFileSync(path.join(tmp, 'unrelated.bak.txt'), 'x');
  fs.writeFileSync(path.join(tmp, 'other.json.bak.2025-01-01'), '{}');
  const found = scanBackupFiles([path.join(tmp, 'mcp.json')]);
  assert.equal(found.length, 1);
  assert.ok(found[0].endsWith('mcp.json.bak.2025-01-01'));
});

test('recordedProjectFiles returns only files the manifest names, never other files by name', () => {
  fs.outputFileSync(path.join(tmp, '.cursor', 'rules', 'react.mdc'), 'generated');
  fs.outputFileSync(path.join(tmp, '.cursor', 'rules', 'team.mdc'), 'the user\'s own rule');
  fs.writeFileSync(path.join(tmp, '.cursorignore'), 'secrets/');
  const manifest = { files: [{ relativePath: path.join('.cursor', 'rules', 'react.mdc'), sha256: fileSha256(path.join(tmp, '.cursor', 'rules', 'react.mdc')) }] };
  const found = recordedProjectFiles(tmp, manifest);
  assert.deepEqual(found.map((f) => f.relativePath), [path.join('.cursor', 'rules', 'react.mdc')]);
  assert.equal(found[0].mayHaveCustomEdits, false);
  assert.deepEqual(recordedProjectFiles(tmp, { files: [] }), []);
});

test('recordedProjectFiles protects files edited since dxai wrote them, instruction files, and unhashed legacy entries', () => {
  const rule = path.join(tmp, 'r.mdc');
  fs.writeFileSync(rule, 'generated');
  const sha256 = fileSha256(rule);
  fs.writeFileSync(rule, 'generated + the user\'s edit');
  fs.writeFileSync(path.join(tmp, 'AGENTS.md'), '# x');
  fs.writeFileSync(path.join(tmp, 'legacy.mdc'), 'x');
  const found = recordedProjectFiles(tmp, { files: [
    { relativePath: 'r.mdc', sha256 },
    { relativePath: 'AGENTS.md', sha256: fileSha256(path.join(tmp, 'AGENTS.md')) },
    { relativePath: 'legacy.mdc' },
  ] });
  assert.deepEqual(found.map((f) => [f.relativePath, f.mayHaveCustomEdits, f.reason]), [
    ['r.mdc', true, 'edited since dxai wrote it'],
    ['AGENTS.md', true, 'instruction file'],
    ['legacy.mdc', true, 'recorded without a content hash'],
  ]);
});

test('recordedProjectFiles ignores manifest entries that point outside the project', () => {
  const outside = fs.mkdtempSync(path.join(os.tmpdir(), 'dxai-outside-'));
  try {
    fs.writeFileSync(path.join(outside, 'victim.txt'), 'x');
    const rel = path.relative(tmp, path.join(outside, 'victim.txt'));
    assert.deepEqual(recordedProjectFiles(tmp, { files: [{ relativePath: rel, sha256: fileSha256(path.join(outside, 'victim.txt')) }] }), []);
  } finally {
    fs.removeSync(outside);
  }
});

test('removeJsonMcpServers snapshots the file before changing it', () => {
  const p = path.join(tmp, 'mcp.json');
  fs.writeJsonSync(p, { mcpServers: { github: {}, mine: {} } });
  const r = removeJsonMcpServers(p, 'mcpServers', ['github']);
  assert.ok(r.backup && fs.existsSync(r.backup));
  assert.ok(fs.readJsonSync(r.backup).mcpServers.github, 'the snapshot holds the pre-removal content');
  assert.deepEqual(Object.keys(fs.readJsonSync(p).mcpServers), ['mine']);
  assert.equal(removeJsonMcpServers(p, 'mcpServers', ['github']).backup, undefined); // nothing removed, nothing snapshotted
});

test('removeTomlMcpServers snapshots the file before deleting it', () => {
  const p = path.join(tmp, 'config.toml');
  fs.writeFileSync(p, '[mcp_servers.x]\nurl = "https://a"\n');
  const r = removeTomlMcpServers(p, ['x'], { removeIfEmpty: true });
  assert.equal(r.deletedFile, true);
  assert.match(fs.readFileSync(r.backup, 'utf8'), /mcp_servers\.x/);
});

// ── outputHasServerId (claude mcp list matching) ──
test('outputHasServerId matches whole tokens only — "git" must not match "github"', () => {
  const output = 'github: https://api.githubcopilot.com/mcp/ (HTTP)\nplaywright: npx @playwright/mcp';
  assert.equal(outputHasServerId(output, 'github'), true);
  assert.equal(outputHasServerId(output, 'playwright'), true);
  assert.equal(outputHasServerId(output, 'git'), false);
  assert.equal(outputHasServerId(output, 'play'), false);
});

test('claudeMcpServerNames reads the name column only — an id inside a URL or command is not a match', () => {
  const output = [
    'Checking MCP server health…',
    '',
    'docs: https://mcp.context7.com/mcp (HTTP) - ✓ Connected',
    'pw: npx @playwright/mcp@latest  - ✓ Connected',
    'claude.ai Notion: https://mcp.notion.com/mcp - ✓ Connected',
    'github: https://api.githubcopilot.com/mcp/ (HTTP) - ✘ Failed to connect',
  ].join('\n');
  assert.deepEqual([...claudeMcpServerNames(output)], ['docs', 'pw', 'github']);
  assert.equal(outputHasServerId(output, 'context7'), false);
  assert.equal(outputHasServerId(output, 'playwright'), false);
  assert.equal(outputHasServerId(output, 'github'), true);
});

test('outputHasServerId handles hyphenated ids and boundaries', () => {
  const output = 'sequential-thinking: npx -y @modelcontextprotocol/server-sequential-thinking';
  assert.equal(outputHasServerId(output, 'sequential-thinking'), true);
  assert.equal(outputHasServerId(output, 'sequential'), false);
  assert.equal(outputHasServerId('', 'anything'), false);
  assert.equal(outputHasServerId(output, ''), false);
});
