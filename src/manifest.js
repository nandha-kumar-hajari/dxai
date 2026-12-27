import fs from 'fs-extra';
import path from 'path';
import os from 'os';
import { createHash } from 'node:crypto';
import { warnMsg } from './branding.js';
import { writeJsonAtomic } from './fs-atomic.js';
import { AGENT_ID_ALIASES } from './detect.js';

const HOME = os.homedir();

export const SYSTEM_MANIFEST_PATH = path.join(HOME, '.dxai', 'manifest.json');
export const PROJECT_MANIFEST_PATH = path.join('.dxai', 'manifest.json');
export const MANIFEST_VERSION = 1;

function realPath(p) {
  try { return fs.realpathSync(p); } catch { return path.resolve(p); }
}

// True when `dir` is the home directory. There, every project-level path is also
// a global one (`./.cursor/mcp.json` is `~/.cursor/mcp.json`, and
// `./.dxai/manifest.json` is the system manifest), so project setup and cleanup
// would edit the user's global configs under the project's name. Callers refuse.
export function isHomeDirectory(dir, home = HOME) {
  return realPath(dir) === realPath(home);
}

export function assertProjectDirectory(dir = process.cwd()) {
  if (isHomeDirectory(dir)) {
    throw new Error(
      'Project mode cannot run in your home directory: its project paths are your global configs. ' +
      'cd into a project first (use `system` for global setup).'
    );
  }
}

// Content hash of a generated file, recorded at write time so cleanup can tell a
// file dxai wrote and nobody touched from one the user has since edited.
export function fileSha256(filePath) {
  return createHash('sha256').update(fs.readFileSync(filePath)).digest('hex');
}

export function emptyManifest() {
  return {
    version: MANIFEST_VERSION,
    createdAt: null,
    updatedAt: null,
    agents: [],
    mcp: {},     // { [agentId]: { [serverId]: { addedAt, configPath } } }
    skills: {},  // { [skillId]: { addedAt, path, dirs } } — path: base dir of the last install; dirs: every skill directory written (incl. mirrors)
    tools: {},   // { [toolId]: { addedAt } }
    files: [],   // [{ relativePath, addedAt, sha256 }] — sha256: content as dxai wrote it
  };
}

export function readManifest(filePath) {
  if (!fs.existsSync(filePath)) return emptyManifest();
  try {
    const data = fs.readJsonSync(filePath);
    // Future migrations would go here, gated on data.version.
    return migrateAgentIds({ ...emptyManifest(), ...data });
  } catch (err) {
    // A corrupt manifest must not silently read as "nothing installed" — that
    // would hide real installs from `list`/`status` and let a subsequent write
    // clobber recoverable data. Preserve the bad file and warn loudly.
    try {
      const salvage = `${filePath}.corrupt`;
      if (!fs.existsSync(salvage)) fs.copySync(filePath, salvage);
      warnMsg(`Manifest at ${filePath} is unreadable (${err.message}); preserved a copy at ${path.basename(salvage)}.`);
    } catch { /* best-effort salvage */ }
    return emptyManifest();
  }
}

// Fold entries recorded under a former agent id (e.g. `windsurf`) into the
// current id so list/status/cleanup keep seeing them after a rename. The next
// write persists the migrated shape.
function migrateAgentIds(manifest) {
  for (const [alias, target] of Object.entries(AGENT_ID_ALIASES)) {
    if (manifest.mcp && manifest.mcp[alias]) {
      manifest.mcp[target] = { ...(manifest.mcp[alias]), ...(manifest.mcp[target] || {}) };
      delete manifest.mcp[alias];
    }
    if (Array.isArray(manifest.agents) && manifest.agents.includes(alias)) {
      manifest.agents = [...new Set(manifest.agents.map((id) => (id === alias ? target : id)))];
    }
  }
  return manifest;
}

export function writeManifest(filePath, manifest) {
  const now = new Date().toISOString();
  const out = {
    ...manifest,
    version: MANIFEST_VERSION,
    createdAt: manifest.createdAt || now,
    updatedAt: now,
  };
  writeJsonAtomic(filePath, out, { spaces: 2 });
  return out;
}

// Convenience: load → mutate → save.
function updateManifest(filePath, mutator) {
  const m = readManifest(filePath);
  mutator(m);
  return writeManifest(filePath, m);
}

// Record MCP installs from a writeMcpConfigs / writeProjectMcpConfigs result map.
// `mcpResults` is { [agentId]: { agent, added, skipped, errors, path, addedIds } }.
// Only the IDs each agent actually merged (r.addedIds) are recorded, so the
// manifest never claims servers that were skipped because they were already present.
// `meta` ({ [serverId]: { registry, requiresEnv } }) carries provenance for servers
// that are not in the bundled catalogue (added live by registry name), so
// `doctor`/`status` can still reason about them later.
function recordMcp(filePath, mcpResults, meta = {}) {
  if (!mcpResults) return;
  updateManifest(filePath, (m) => {
    const now = new Date().toISOString();
    for (const [agentId, r] of Object.entries(mcpResults)) {
      const ids = r.addedIds || [];
      if (ids.length === 0) continue;
      if (!m.mcp[agentId]) m.mcp[agentId] = {};
      for (const serverId of ids) {
        m.mcp[agentId][serverId] = { addedAt: now, configPath: r.path || null, ...(meta[serverId] || {}) };
      }
      if (!m.agents.includes(agentId)) m.agents.push(agentId);
    }
  });
}

// Skill ids are also the on-disk directory names, so manifest keys line up with
// what cleanup looks for. Skills land in the *current project* (`.agents/skills`,
// mirrored to `.claude/skills`), so one id can be installed in several places
// over time; `dirs` accumulates every directory so cleanup can find all of them.
// Only directories dxai itself created are recorded (`skillResults.dirs`): a
// user's own `.claude/skills/<id>` that was already there must never become a
// cleanup target just because a catalogue skill shares its name.
function recordSkills(filePath, skillResults) {
  const created = skillResults?.dirs || {};
  const ids = Object.keys(created).filter((id) => created[id].length > 0);
  if (ids.length === 0) return;
  updateManifest(filePath, (m) => {
    const now = new Date().toISOString();
    for (const skillId of ids) {
      const prev = m.skills[skillId] || {};
      const dirs = new Set(prev.dirs || []);
      if (prev.path) dirs.add(path.join(prev.path, skillId));
      for (const dir of created[skillId]) dirs.add(dir);
      m.skills[skillId] = { addedAt: prev.addedAt || now, updatedAt: now, dirs: [...dirs] };
    }
  });
}

// Every directory the manifest says a skill was written to (current and
// legacy shapes), whether or not it still exists.
export function manifestSkillDirs(entry, skillId) {
  const dirs = new Set(entry?.dirs || []);
  if (entry?.path) dirs.add(path.join(entry.path, skillId));
  return [...dirs];
}

export function recordSystemMcp(mcpResults, meta) {
  recordMcp(SYSTEM_MANIFEST_PATH, mcpResults, meta);
}

export function recordProjectMcp(mcpResults, cwd = process.cwd(), meta) {
  recordMcp(path.join(cwd, PROJECT_MANIFEST_PATH), mcpResults, meta);
}

export function recordSystemSkills(skillResults) {
  recordSkills(SYSTEM_MANIFEST_PATH, skillResults);
}

export function recordProjectSkills(skillResults, cwd = process.cwd()) {
  recordSkills(path.join(cwd, PROJECT_MANIFEST_PATH), skillResults);
}

export function recordSystemTools(toolResults) {
  if (!toolResults || toolResults.installed.length === 0) return;
  updateManifest(SYSTEM_MANIFEST_PATH, (m) => {
    if (!m.tools) m.tools = {};
    const now = new Date().toISOString();
    for (const toolId of toolResults.installed) {
      m.tools[toolId] = { addedAt: now };
    }
  });
}

// Remove specific MCP server IDs for one agent from a manifest file, cleaning up
// an emptied agent bucket. No-op (and never creates the file) when the manifest
// doesn't exist. Returns the count actually removed.
export function unrecordMcp(filePath, agentId, ids) {
  if (!fs.existsSync(filePath)) return 0;
  let removed = 0;
  updateManifest(filePath, (m) => {
    if (!m.mcp[agentId]) return;
    for (const id of ids) {
      if (m.mcp[agentId][id]) { delete m.mcp[agentId][id]; removed++; }
    }
    if (Object.keys(m.mcp[agentId]).length === 0) delete m.mcp[agentId];
  });
  return removed;
}

export function unrecordSystemMcp(agentId, ids) {
  return unrecordMcp(SYSTEM_MANIFEST_PATH, agentId, ids);
}

export function unrecordProjectMcp(agentId, ids, cwd = process.cwd()) {
  return unrecordMcp(path.join(cwd, PROJECT_MANIFEST_PATH), agentId, ids);
}

// Record files dxai just wrote, with their content hash. A file written again
// (it was deleted and regenerated) gets its hash refreshed.
export function recordProjectFiles(filePaths, cwd = process.cwd()) {
  if (!filePaths || filePaths.length === 0) return;
  const filePath = path.join(cwd, PROJECT_MANIFEST_PATH);
  updateManifest(filePath, (m) => {
    const now = new Date().toISOString();
    for (const rel of filePaths) {
      const sha256 = fileSha256(path.join(cwd, rel));
      const existing = m.files.find((f) => f.relativePath === rel);
      if (existing) existing.sha256 = sha256;
      else m.files.push({ relativePath: rel, addedAt: now, sha256 });
    }
  });
}
