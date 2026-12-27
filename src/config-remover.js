import fs from 'fs-extra';
import path from 'path';
import { execFileSync } from 'child_process';
import { warnMsg } from './branding.js';
import { writeJsonAtomic, writeFileAtomic } from './fs-atomic.js';
import { backupFile } from './backup.js';
import { fileSha256 } from './manifest.js';

function escapeRegExp(s) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

// Line-anchored [mcp_servers.<id>] header matcher — avoids matching a
// commented-out header or an id that is a prefix of another. Only horizontal
// whitespace may precede the bracket: a `\s*` here would swallow the blank
// lines before a section, so the match would start on those lines and the
// remover would delete the blank lines instead of the section.
function tomlHeaderRe(id) {
  return new RegExp(`^[ \\t]*\\[mcp_servers\\.${escapeRegExp(id)}\\][ \\t]*$`, 'm');
}

// ── JSON Config Scanning & Removal ──

// Scan a JSON config file for known MCP server IDs under a given key.
// Returns array of server IDs found. An unparseable file reads as "none found"
// with a warning, or throws with `strict` — callers about to act on the answer
// (remove, cleanup) must not mistake "can't read it" for "not there".
export function scanJsonMcpConfig(filePath, mcpKey, knownIds, { strict = false } = {}) {
  if (!fs.existsSync(filePath)) return [];

  let config;
  try {
    config = fs.readJsonSync(filePath);
  } catch (err) {
    if (strict) throw new Error(`Could not parse ${filePath} as JSON: ${err.message}`, { cause: err });
    warnMsg(`Could not parse ${filePath}: ${err.message}`);
    return [];
  }
  if (!config?.[mcpKey] || typeof config[mcpKey] !== 'object') return [];
  return knownIds.filter((id) => id in config[mcpKey]);
}

// Remove specific server IDs from a JSON MCP config.
// If the mcpKey object becomes empty, removes it entirely. With
// `removeIfEmpty`, a file left with no keys at all is deleted instead of being
// rewritten as `{}` — used for project-level files dxai created itself.
// The file is snapshotted to `.bak.<ts>` before it is changed or deleted (pass
// `backup: false` only when the caller is deleting backups anyway), so
// `dxai rollback` can undo a removal. Returns { removed, backup, deletedFile }.
export function removeJsonMcpServers(filePath, mcpKey, idsToRemove, { removeIfEmpty = false, backup = true } = {}) {
  if (!fs.existsSync(filePath)) return { removed: 0 };

  let config;
  try {
    config = fs.readJsonSync(filePath);
  } catch (err) {
    // Surface rather than silently report "removed 0" on a file we couldn't read.
    throw new Error(`Could not parse ${filePath} as JSON: ${err.message}`, { cause: err });
  }

  if (!config[mcpKey] || typeof config[mcpKey] !== 'object') return { removed: 0 };

  let removed = 0;
  for (const id of idsToRemove) {
    if (id in config[mcpKey]) {
      delete config[mcpKey][id];
      removed++;
    }
  }

  if (Object.keys(config[mcpKey]).length === 0) {
    delete config[mcpKey];
  }

  if (removed === 0) return { removed };

  const snapshot = backup ? backupFile(filePath) : null;
  if (removeIfEmpty && Object.keys(config).length === 0) {
    fs.removeSync(filePath);
    return { removed, backup: snapshot, deletedFile: true };
  }

  writeJsonAtomic(filePath, config, { spaces: 2 });
  return { removed, backup: snapshot };
}

// ── TOML Config Scanning & Removal ──

// Scan a TOML config file for known MCP server sections.
// Looks for [mcp_servers.<id>] patterns.
export function scanTomlMcpConfig(filePath, knownIds) {
  if (!fs.existsSync(filePath)) return [];

  try {
    const content = fs.readFileSync(filePath, 'utf-8');
    return knownIds.filter((id) => tomlHeaderRe(id).test(content));
  } catch {
    return [];
  }
}

// Remove TOML sections for specific server IDs.
// A section runs from its `[mcp_servers.<id>]` header line to the line before
// the next table header (`[...]` or `[[...]]`) or the end of the file. Blank
// lines directly above the header go with it. Line-based on purpose: the
// writer's own layout separates sections with blank lines, and a character
// regex over the whole file mis-measured those (see tomlHeaderRe).
// With `removeIfEmpty`, a file left with nothing but whitespace is deleted.
// Snapshotted first, like removeJsonMcpServers.
export function removeTomlMcpServers(filePath, idsToRemove, { removeIfEmpty = false, backup = true } = {}) {
  if (!fs.existsSync(filePath)) return { removed: 0 };

  let content;
  try {
    content = fs.readFileSync(filePath, 'utf-8');
  } catch {
    return { removed: 0 };
  }

  const lines = content.split('\n');
  const isHeader = (line) => /^[ \t]*\[/.test(line);
  let removed = 0;

  for (const id of idsToRemove) {
    const re = tomlHeaderRe(id);
    const start = lines.findIndex((line) => re.test(line));
    if (start === -1) continue;

    let end = start + 1;
    while (end < lines.length && !isHeader(lines[end])) end++;

    // Take the blank lines above the header too, so sections don't leave
    // growing gaps behind; keep one separator when something precedes them.
    let from = start;
    while (from > 0 && lines[from - 1].trim() === '') from--;
    if (from < start && from > 0) from++;

    lines.splice(from, end - from);
    removed++;
  }

  if (removed === 0) return { removed };

  const snapshot = backup ? backupFile(filePath) : null;
  content = lines.join('\n').trimEnd() + '\n';
  if (removeIfEmpty && content.trim() === '') {
    fs.removeSync(filePath);
    return { removed, backup: snapshot, deletedFile: true };
  }
  writeFileAtomic(filePath, content);
  return { removed, backup: snapshot };
}

// ── Claude Code CLI Scanning & Removal ──

// Server names from `claude mcp list` output. Each server is one line of the
// form `<name>: <command or url> - <status>`; only the part before the first
// `: ` is the name. Matching an id anywhere on the line would read a server
// whose *URL* mentions `context7.com` or whose command runs `@playwright/mcp` as
// dxai's `context7` / `playwright`, then skip adding or remove the wrong thing.
// Cloud-managed servers (`claude.ai Notion: …`) carry a space in the name and
// never match a catalogue id, so they drop out here too.
export function claudeMcpServerNames(output) {
  const names = new Set();
  for (const line of (output || '').split('\n')) {
    const m = /^\s*([A-Za-z0-9][A-Za-z0-9._-]*):\s/.exec(line);
    if (m) names.add(m[1]);
  }
  return names;
}

export function outputHasServerId(output, id) {
  return Boolean(id) && claudeMcpServerNames(output).has(id);
}

// `claude mcp list` output, or '' when the CLI is missing/unresponsive.
// execFileSync (argv, no shell) — the previous `2>/dev/null || true` shell form
// silently broke on Windows cmd.exe, reading every server as "not configured".
export function listClaudeCodeMcpOutput() {
  try {
    return execFileSync('claude', ['mcp', 'list'], {
      stdio: ['ignore', 'pipe', 'ignore'],
      timeout: 10000,
    }).toString();
  } catch {
    return '';
  }
}

// Remove MCP servers from Claude Code via CLI. dxai adds at user scope, so it
// removes at user scope: without `--scope`, the CLI removes from whichever scope
// holds the name first, which can be a project-local server of the same name.
// Claude Code's own config file (~/.claude.json) also holds unrelated state, so
// it is not snapshotted — `dxai add` re-creates a server removed by mistake.
export function removeClaudeCodeMcpServers(serverIds) {
  let removed = 0;
  const errors = [];

  for (const id of serverIds) {
    try {
      // argv form (no shell) so an id can never be interpreted as a command.
      execFileSync('claude', ['mcp', 'remove', '--scope', 'user', id], {
        stdio: 'pipe',
        timeout: 10000,
      });
      removed++;
    } catch (err) {
      errors.push({ id, error: err.message });
    }
  }

  return { removed, errors };
}

// Which of `knownIds` Claude Code has configured, by exact server name.
export function scanClaudeCodeMcpServers(knownIds) {
  if (knownIds.length === 0) return [];
  const names = claudeMcpServerNames(listClaudeCodeMcpOutput());
  return knownIds.filter((id) => names.has(id));
}

// ── Backup File Scanning ──

// Find .bak.* files alongside the given config file paths.
// Matches siblings of the form <basename>.bak.<ts> only — avoids surfacing
// unrelated backup files when a config sits in a shared dir like $HOME.
export function scanBackupFiles(configFilePaths) {
  const backups = [];

  for (const configPath of configFilePaths) {
    const dir = path.dirname(configPath);
    const base = path.basename(configPath);
    if (!fs.existsSync(dir)) continue;

    try {
      const files = fs.readdirSync(dir);
      const prefix = `${base}.bak.`;
      for (const file of files) {
        if (file.startsWith(prefix)) {
          backups.push(path.join(dir, file));
        }
      }
    } catch {
      // Skip unreadable directories
    }
  }

  return backups;
}

// ── Project File Scanning ──

// Instruction files people are expected to edit: never removed by `--yes`, and
// unchecked by default in the interactive picker, even when unmodified.
const CUSTOM_EDIT_FILES = new Set([
  'CLAUDE.md', 'GEMINI.md', 'AGENTS.md',
  '.gitattributes', '.editorconfig',
]);

// True when `child` is `parent` or lives underneath it, comparing real paths so
// neither `..` segments nor a symlinked parent (macOS /var → /private/var) can
// make a path look like it is somewhere it is not.
export function realPath(p) {
  try { return fs.realpathSync(p); } catch { return path.resolve(p); }
}
export function isInside(parent, child) {
  const rel = path.relative(realPath(parent), realPath(child));
  return rel === '' || (!rel.startsWith('..') && !path.isAbsolute(rel));
}

// The project files dxai generated, as recorded in the project manifest, that
// still exist. Never a directory scan: a file the manifest does not name is the
// user's, whatever it is called. A checked-out `.dxai/manifest.json` is repo
// content, so an entry pointing outside the project is ignored.
// Returns [{ relativePath, absolutePath, mayHaveCustomEdits, reason }] where
// `mayHaveCustomEdits` means "leave it unless the user explicitly picks it":
// an instruction file, a file changed since dxai wrote it, or one recorded by an
// older dxai without a content hash to compare against.
export function recordedProjectFiles(cwd, manifest) {
  const found = [];
  for (const entry of manifest?.files || []) {
    const rel = entry?.relativePath;
    if (typeof rel !== 'string' || !rel) continue;
    const absolutePath = path.join(cwd, rel);
    if (!fs.existsSync(absolutePath) || !isInside(cwd, absolutePath)) continue;

    let reason = null;
    if (CUSTOM_EDIT_FILES.has(rel)) reason = 'instruction file';
    else if (!entry.sha256) reason = 'recorded without a content hash';
    else {
      try {
        if (fileSha256(absolutePath) !== entry.sha256) reason = 'edited since dxai wrote it';
      } catch {
        reason = 'unreadable';
      }
    }
    found.push({ relativePath: rel, absolutePath, mayHaveCustomEdits: reason !== null, reason });
  }
  return found;
}

// Check if a directory is empty (or only contains empty subdirectories).
export function isEmptyDir(dirPath) {
  if (!fs.existsSync(dirPath)) return true;
  try {
    const entries = fs.readdirSync(dirPath);
    return entries.length === 0;
  } catch {
    return true;
  }
}
