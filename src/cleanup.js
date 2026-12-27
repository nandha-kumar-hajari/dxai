import inquirer from 'inquirer';
import chalk from 'chalk';
import fs from 'fs-extra';
import path from 'path';

import {
  printBanner, sectionHeader, successMsg, warnMsg,
  errorMsg, infoMsg, quiet, startSpinner,
} from './branding.js';
import { detectOS, AGENT_DEFINITIONS } from './detect.js';
import { MCP_SERVERS } from './registry/mcp-servers.js';
import { SKILLS } from './registry/skills.js';
import {
  scanJsonMcpConfig, removeJsonMcpServers,
  scanTomlMcpConfig, removeTomlMcpServers,
  scanClaudeCodeMcpServers, removeClaudeCodeMcpServers,
  scanBackupFiles, recordedProjectFiles, isEmptyDir, isInside, realPath,
} from './config-remover.js';
import { normalizeOptions } from './runtime.js';
import { confirm, prompt } from './select.js';
import {
  readManifest, SYSTEM_MANIFEST_PATH, PROJECT_MANIFEST_PATH, writeManifest, unrecordMcp, manifestSkillDirs,
  isHomeDirectory,
} from './manifest.js';
import { CURSOR_COMMANDS } from './registry/stacks.js';

// Cleanup removes only what a manifest says dxai put there: MCP server ids per
// agent, skill directories, generated project files. Nothing is found by
// scanning for catalogue ids or known file names — a server the user added by
// hand is often called `github` or `playwright` too, and their own Cursor rules
// live next to the ones dxai generated. No manifest record, no removal.

// Skills are installed into projects (`.agents/skills`, mirrored to
// `.claude/skills` — see installSkills) and the manifest records every
// directory dxai created, so cleanup removes exactly those.
function findManifestSkills(manifest) {
  const found = [];
  for (const [id, entry] of Object.entries(manifest.skills || {})) {
    for (const dir of manifestSkillDirs(entry, id)) {
      if (fs.existsSync(path.join(dir, 'SKILL.md'))) found.push({ id, path: dir, baseDir: path.dirname(dir) });
    }
  }
  return found;
}

// `npx skills` leaves a `skills-lock.json` in the project root next to
// `.agents/skills`. Once every skill it tracks has been removed the lock is
// orphaned; delete it then, and only then.
function pruneSkillsLocks(removedSkillPaths) {
  const removedByRoot = new Map();
  for (const p of removedSkillPaths) {
    const base = path.dirname(p);
    if (path.basename(base) !== 'skills') continue;
    const root = path.dirname(path.dirname(base));
    if (!removedByRoot.has(root)) removedByRoot.set(root, new Set());
    removedByRoot.get(root).add(path.basename(p));
  }
  for (const [root, removed] of removedByRoot) {
    const lock = path.join(root, 'skills-lock.json');
    if (!fs.existsSync(lock)) continue;
    try {
      const tracked = Object.keys(fs.readJsonSync(lock).skills || {});
      if (tracked.every((id) => removed.has(id))) fs.removeSync(lock);
    } catch { /* not ours to judge — leave it */ }
  }
}

function globalMcpPaths(agent, home) {
  const legacy = typeof agent.legacyGlobalMcpPaths === 'function' ? agent.legacyGlobalMcpPaths(home) : [];
  return [agent.globalMcpPath(home), ...legacy];
}

// The server ids a manifest records for one agent — the only candidates.
function recordedMcpIds(manifest, agentId) {
  return Object.keys(manifest?.mcp?.[agentId] || {});
}

// Checkbox values are `${agentId}::${serverId}` so one prompt can span agents;
// regroup the picks into { [agentId]: [serverId] }.
function groupPicks(picks) {
  const out = {};
  for (const pick of picks) {
    const [agentId, serverId] = pick.split('::');
    (out[agentId] ||= []).push(serverId);
  }
  return out;
}

function countIds(byAgent) {
  return Object.values(byAgent).reduce((sum, ids) => sum + ids.length, 0);
}

// Report a per-item failure: shown in text mode, collected for --json and the
// exit code. A cleanup that could not remove something must not claim success.
function fail(ctx, message) {
  ctx.errors.push(message);
  quiet(ctx, () => errorMsg(message));
}

// ── System Cleanup ──

// ctx: { nonInteractive, dryRun, json, includeBackups, errors }
// Returns a structured report of what was (or would be) removed.
async function runSystemCleanup(home, ctx) {
  const { nonInteractive, dryRun } = ctx;

  quiet(ctx, () => sectionHeader('System Cleanup — Scanning'));

  const spinner = startSpinner(ctx, 'Scanning global configs...');
  const manifest = readManifest(SYSTEM_MANIFEST_PATH);

  const agentFindings = [];
  const unreadable = new Set();
  for (const agent of AGENT_DEFINITIONS) {
    const ids = recordedMcpIds(manifest, agent.id);
    if (ids.length === 0) continue;
    const finding = { agent, foundServers: [] };

    try {
      switch (agent.configFormat) {
        case 'json': {
          // Scan the current file plus any former location dxai used to write to.
          const paths = globalMcpPaths(agent, home);
          finding.foundServers = [...new Set(paths.flatMap((p) => scanJsonMcpConfig(p, agent.mcpKey, ids, { strict: true })))];
          finding.configPath = paths[0];
          break;
        }
        case 'toml': {
          const configPath = agent.globalMcpPath(home);
          finding.foundServers = scanTomlMcpConfig(configPath, ids);
          finding.configPath = configPath;
          break;
        }
        case 'cli': {
          finding.foundServers = scanClaudeCodeMcpServers(ids);
          break;
        }
      }
    } catch (err) {
      unreadable.add(agent.id);
      spinner?.stop();
      fail(ctx, `${agent.name}: ${err.message}`);
      continue;
    }

    if (finding.foundServers.length > 0) {
      agentFindings.push(finding);
    }
  }

  const foundSkills = findManifestSkills(manifest);

  // Manifest entries whose server/skill is no longer in the live config were
  // removed by hand (or by a rollback); they'd otherwise linger as phantom
  // drift in `list`/`status` forever. Drop them now, unless this is a dry run.
  // An agent whose config could not be read proves nothing either way.
  const stale = {};
  for (const agent of AGENT_DEFINITIONS) {
    const recorded = recordedMcpIds(manifest, agent.id);
    if (recorded.length === 0 || unreadable.has(agent.id)) continue;
    const found = agentFindings.find((f) => f.agent.id === agent.id)?.foundServers || [];
    const gone = recorded.filter((id) => !found.includes(id));
    if (gone.length) stale[agent.id] = gone;
  }
  const staleSkills = Object.entries(manifest.skills || {})
    .filter(([id, entry]) => !manifestSkillDirs(entry, id).some((d) => fs.existsSync(path.join(d, 'SKILL.md'))))
    .map(([id]) => id);
  if (!dryRun) pruneSystemManifest(stale, [], staleSkills);

  // Scan backup files (only for file-based agents — CLI agents don't write backups,
  // and their globalMcpPath sits in $HOME which would surface unrelated .bak files)
  const backupTargets = AGENT_DEFINITIONS
    .filter((a) => a.configFormat !== 'cli')
    .flatMap((a) => {
      try { return globalMcpPaths(a, home); } catch { return []; }
    });
  const foundBackups = scanBackupFiles([...new Set(backupTargets)]);

  spinner?.stop();

  const totalMcpServers = agentFindings.reduce((sum, f) => sum + f.foundServers.length, 0);
  if (totalMcpServers === 0 && foundSkills.length === 0 && foundBackups.length === 0) {
    quiet(ctx, () => infoMsg('No dxai-managed system configurations found.'));
    return { mcp: {}, skills: [], backups: [], snapshots: [] };
  }

  // Select MCP servers to remove — everything found in non-interactive mode.
  let mcpToRemove = {};
  if (totalMcpServers > 0) {
    if (nonInteractive) {
      for (const finding of agentFindings) {
        mcpToRemove[finding.agent.id] = [...finding.foundServers];
      }
    } else {
      console.log();
      sectionHeader('MCP Servers Found');

      const mcpChoices = [];
      for (const finding of agentFindings) {
        mcpChoices.push(new inquirer.Separator(chalk.cyan(`\n  ${finding.agent.name}`)));
        for (const serverId of finding.foundServers) {
          const server = MCP_SERVERS.find((s) => s.id === serverId);
          const label = server ? server.name : serverId;
          mcpChoices.push({
            name: `${label} (${finding.agent.name})`,
            value: `${finding.agent.id}::${serverId}`,
            checked: true,
          });
        }
      }

      console.log();
      const { selectedMcp } = await prompt([
        {
          type: 'checkbox',
          name: 'selectedMcp',
          message: 'Select MCP servers to remove:',
          choices: mcpChoices,
          pageSize: 25,
          loop: false,
        },
      ]);

      mcpToRemove = groupPicks(selectedMcp);
    }
  }

  // Select skills to remove — everything found in non-interactive mode.
  let skillsToRemove = [];
  if (foundSkills.length > 0) {
    if (nonInteractive) {
      skillsToRemove = foundSkills.map((s) => s.path);
    } else {
      console.log();
      sectionHeader('Installed Skills Found');

      const skillChoices = foundSkills.map((s) => {
        const skill = SKILLS.find((sk) => sk.id === s.id);
        const label = skill ? skill.name : s.id;
        return { name: `${label} (${s.path})`, value: s.path, checked: true };
      });

      console.log();
      const { selectedSkills } = await prompt([
        {
          type: 'checkbox',
          name: 'selectedSkills',
          message: 'Select skills to remove:',
          choices: skillChoices,
          pageSize: 20,
          loop: false,
        },
      ]);
      skillsToRemove = selectedSkills;
    }
  }

  // Backup files — non-interactive keeps them unless --backups was passed.
  let deleteBackups = false;
  if (foundBackups.length > 0) {
    if (nonInteractive) {
      deleteBackups = !!ctx.includeBackups;
    } else {
      console.log();
      deleteBackups = await confirm(`Delete ${foundBackups.length} backup file(s)?`, { defaultValue: false });
    }
  }

  const mcpCount = countIds(mcpToRemove);
  if (mcpCount === 0 && skillsToRemove.length === 0 && !deleteBackups) {
    quiet(ctx, () => infoMsg('Nothing selected for removal.'));
    return { mcp: {}, skills: [], backups: [], snapshots: [] };
  }

  // Summary & confirm (interactive only)
  quiet(ctx, () => {
    console.log();
    sectionHeader(dryRun ? 'Cleanup Summary (dry run)' : 'Cleanup Summary');
    if (mcpCount > 0) infoMsg(`MCP servers to remove: ${mcpCount}`);
    if (skillsToRemove.length > 0) infoMsg(`Skills to remove: ${skillsToRemove.length}`);
    if (deleteBackups) infoMsg(`Backup files to delete: ${foundBackups.length}`);
  });

  if (!nonInteractive && !dryRun) {
    console.log();
    if (!(await confirm('Proceed with cleanup?', { defaultValue: false }))) {
      warnMsg('Cleanup cancelled.');
      return { mcp: {}, skills: [], backups: [], snapshots: [], cancelled: true };
    }
  }

  const report = {
    mcp: mcpToRemove,
    skills: skillsToRemove,
    backups: deleteBackups ? [...foundBackups] : [],
    snapshots: [],
  };

  // Execute (skipped entirely on --dry-run)
  if (dryRun) return report;

  quiet(ctx, () => {
    console.log();
    sectionHeader('Removing');
  });

  // Every config file is snapshotted before it is edited, so `dxai rollback`
  // can undo the cleanup — unless the user asked for backups to be deleted.
  const removeOpts = { backup: !deleteBackups };
  const removedMcp = {};
  for (const [agentId, serverIds] of Object.entries(mcpToRemove)) {
    const agent = AGENT_DEFINITIONS.find((a) => a.id === agentId);
    if (!agent) continue;

    const spin = startSpinner(ctx, `Removing from ${agent.name}...`);
    let removed = 0;
    // Ids that failed stay in the manifest, so a later run can retry them.
    let failedIds = [];

    switch (agent.configFormat) {
      case 'json':
      case 'toml': {
        const paths = agent.configFormat === 'json' ? globalMcpPaths(agent, home) : [agent.globalMcpPath(home)];
        for (const configPath of paths) {
          if (!fs.existsSync(configPath)) continue;
          try {
            const r = agent.configFormat === 'json'
              ? removeJsonMcpServers(configPath, agent.mcpKey, serverIds, removeOpts)
              : removeTomlMcpServers(configPath, serverIds, removeOpts);
            removed += r.removed;
            if (r.backup) report.snapshots.push(r.backup);
          } catch (err) {
            spin?.stop();
            failedIds = serverIds;
            fail(ctx, `${agent.name}: could not clean ${configPath} — ${err.message}`);
          }
        }
        break;
      }
      case 'cli': {
        const { removed: n, errors } = removeClaudeCodeMcpServers(serverIds);
        removed = n;
        failedIds = errors.map((e) => e.id);
        for (const err of errors) {
          spin?.stop();
          fail(ctx, `${agent.name}: failed to remove "${err.id}" — ${err.error}`);
        }
        break;
      }
    }
    spin?.stop();
    removedMcp[agentId] = serverIds.filter((id) => !failedIds.includes(id));
    quiet(ctx, () => successMsg(`Removed ${removed} server(s) from ${agent.name}`));
  }

  const removedSkillPaths = [];
  for (const skillPath of skillsToRemove) {
    try {
      fs.removeSync(skillPath);
      removedSkillPaths.push(skillPath);
      quiet(ctx, () => successMsg(`Removed skill: ${path.basename(skillPath)} (${path.dirname(skillPath)})`));
    } catch (err) {
      fail(ctx, `Failed to remove ${skillPath}: ${err.message}`);
    }
  }
  pruneSkillsLocks(removedSkillPaths);

  if (deleteBackups) {
    for (const backupPath of foundBackups) {
      try {
        fs.removeSync(backupPath);
      } catch { /* best-effort */ }
    }
    quiet(ctx, () => successMsg(`Deleted ${foundBackups.length} backup file(s)`));
  }
  if (report.snapshots.length > 0) {
    quiet(ctx, () => infoMsg(`Backed up ${report.snapshots.length} config file(s) first — \`dxai-cli rollback\` restores them.`));
  }

  // Prune the manifest so `list`/`status` reflect what was just removed —
  // otherwise removed servers/skills linger forever as phantom drift.
  pruneSystemManifest(removedMcp, removedSkillPaths);

  return report;
}

// Remove cleaned-up entries from the system manifest. `mcpToRemove` is
// { [agentId]: [serverId] }; `skillPaths` are the removed skill directories;
// `skillIds` are skills to drop outright (nothing left on disk for them).
function pruneSystemManifest(mcpToRemove, skillPaths, skillIds = []) {
  if (!fs.existsSync(SYSTEM_MANIFEST_PATH)) return;
  for (const [agentId, serverIds] of Object.entries(mcpToRemove)) {
    unrecordMcp(SYSTEM_MANIFEST_PATH, agentId, serverIds);
  }

  const m = readManifest(SYSTEM_MANIFEST_PATH);
  let changed = false;
  const drop = (key) => { if (m.skills[key]) { delete m.skills[key]; changed = true; } };
  for (const skillPath of skillPaths) {
    const skillId = path.basename(skillPath);
    const entry = m.skills[skillId];
    if (entry) {
      // Forget just this directory; the id stays while another copy remains.
      const remaining = manifestSkillDirs(entry, skillId).filter((d) => d !== skillPath && fs.existsSync(path.join(d, 'SKILL.md')));
      if (remaining.length === 0) drop(skillId);
      else { m.skills[skillId] = forgetDirs(entry, remaining); changed = true; }
    }
    // Legacy manifests may still key skills by display name.
    const skill = SKILLS.find((s) => s.id === skillId);
    if (skill?.name) drop(skill.name);
  }
  for (const id of skillIds) drop(id);

  if (changed) writeManifest(SYSTEM_MANIFEST_PATH, m);
}

// A skill entry reduced to `dirs`; the legacy `path` field is dropped so it
// cannot re-add a directory that was just forgotten.
function forgetDirs(entry, dirs) {
  const { path: _legacy, ...rest } = entry;
  return { ...rest, dirs };
}

// ── Project Cleanup ──

// ctx: { nonInteractive, dryRun, json, includeBackups, errors }
async function runProjectCleanup(ctx) {
  const { nonInteractive, dryRun } = ctx;
  const cwd = process.cwd();

  quiet(ctx, () => sectionHeader('Project Cleanup — Scanning'));

  const spinner = startSpinner(ctx, 'Scanning project files...');

  const projectManifest = readManifest(path.join(cwd, PROJECT_MANIFEST_PATH));
  const foundFiles = recordedProjectFiles(cwd, projectManifest);

  // Skills recorded by a project-mode run live in this project's manifest. A
  // checked-out `.dxai/manifest.json` is repo content, so only directories
  // inside the project are ever candidates — never a path it points elsewhere.
  const foundSkills = findManifestSkills(projectManifest)
    .filter((s) => isInside(cwd, s.path))
    .map((s) => ({ ...s, path: realPath(s.path) }));

  const projectMcpFindings = [];
  const projectMcpPaths = [];
  for (const agent of AGENT_DEFINITIONS) {
    if (!agent.projectMcpPath) continue;
    const projectConfigPath = path.join(cwd, agent.projectMcpPath());
    projectMcpPaths.push(projectConfigPath);
    const ids = recordedMcpIds(projectManifest, agent.id);
    if (ids.length === 0 || !fs.existsSync(projectConfigPath)) continue;

    let foundServers;
    try {
      foundServers = (agent.projectConfigFormat || agent.configFormat) === 'toml'
        ? scanTomlMcpConfig(projectConfigPath, ids)
        : scanJsonMcpConfig(projectConfigPath, agent.projectMcpKey || agent.mcpKey, ids, { strict: true });
    } catch (err) {
      spinner?.stop();
      fail(ctx, `Project ${agent.name}: ${err.message}`);
      continue;
    }
    if (foundServers.length > 0) {
      projectMcpFindings.push({ agent, configPath: projectConfigPath, foundServers });
    }
  }
  const foundBackups = scanBackupFiles([...new Set(projectMcpPaths)]);

  spinner?.stop();

  if (foundFiles.length === 0 && projectMcpFindings.length === 0 && foundSkills.length === 0 && foundBackups.length === 0) {
    quiet(ctx, () => infoMsg('No dxai-managed project files found in current directory.'));
    return { files: [], skippedFiles: [], mcp: {}, skills: [], backups: [], snapshots: [] };
  }

  // Select project files to remove. Non-interactive mirrors the interactive
  // defaults: instruction files and anything edited since dxai wrote it are NOT
  // removed automatically — they're reported as skipped instead.
  let filesToRemove = [];
  let skippedFiles = [];
  if (foundFiles.length > 0) {
    if (nonInteractive) {
      filesToRemove = foundFiles.filter((f) => !f.mayHaveCustomEdits).map((f) => f.absolutePath);
      skippedFiles = foundFiles.filter((f) => f.mayHaveCustomEdits).map((f) => f.relativePath);
    } else {
      console.log();
      sectionHeader('Project Files Found');

      const fileChoices = foundFiles.map((f) => ({
        name: f.mayHaveCustomEdits ? `${f.relativePath} (${f.reason})` : f.relativePath,
        value: f.absolutePath,
        checked: !f.mayHaveCustomEdits,
      }));

      console.log();
      const { selectedFiles } = await prompt([
        {
          type: 'checkbox',
          name: 'selectedFiles',
          message: 'Select project files to remove:',
          choices: fileChoices,
          pageSize: 20,
          loop: false,
        },
      ]);
      filesToRemove = selectedFiles;
    }
  }

  // Select project MCP servers to remove — everything found when non-interactive.
  let projectMcpToRemove = {};
  if (projectMcpFindings.length > 0) {
    if (nonInteractive) {
      for (const finding of projectMcpFindings) {
        projectMcpToRemove[finding.agent.id] = [...finding.foundServers];
      }
    } else {
      console.log();
      sectionHeader('Project MCP Servers Found');

      const mcpChoices = [];
      for (const finding of projectMcpFindings) {
        mcpChoices.push(new inquirer.Separator(chalk.cyan(`\n  ${finding.agent.name}`) + chalk.dim(` — ${finding.configPath}`)));
        for (const serverId of finding.foundServers) {
          const server = MCP_SERVERS.find((s) => s.id === serverId);
          const label = server ? server.name : serverId;
          mcpChoices.push({
            name: `${label}`,
            value: `${finding.agent.id}::${serverId}`,
            checked: true,
          });
        }
      }

      console.log();
      const { selectedProjectMcp } = await prompt([
        {
          type: 'checkbox',
          name: 'selectedProjectMcp',
          message: 'Select project MCP servers to remove:',
          choices: mcpChoices,
          pageSize: 25,
          loop: false,
        },
      ]);

      projectMcpToRemove = groupPicks(selectedProjectMcp);
    }
  }

  // Project-installed skills — everything found when non-interactive.
  let skillsToRemove = [];
  if (foundSkills.length > 0) {
    if (nonInteractive) {
      skillsToRemove = foundSkills.map((s) => s.path);
    } else {
      console.log();
      sectionHeader('Installed Skills Found');
      console.log();
      const { selectedSkills } = await prompt([
        {
          type: 'checkbox',
          name: 'selectedSkills',
          message: 'Select skills to remove:',
          choices: foundSkills.map((s) => ({ name: `${s.id} (${path.relative(cwd, s.path)})`, value: s.path, checked: true })),
          pageSize: 20,
          loop: false,
        },
      ]);
      skillsToRemove = selectedSkills;
    }
  }

  // Backups of the project MCP files — same rule as system cleanup.
  let deleteBackups = false;
  if (foundBackups.length > 0) {
    if (nonInteractive) {
      deleteBackups = !!ctx.includeBackups;
    } else {
      console.log();
      deleteBackups = await confirm(`Delete ${foundBackups.length} project backup file(s)?`, { defaultValue: false });
    }
  }

  const projectMcpCount = countIds(projectMcpToRemove);
  if (filesToRemove.length === 0 && projectMcpCount === 0 && skillsToRemove.length === 0 && !deleteBackups) {
    quiet(ctx, () => {
      infoMsg('Nothing selected for removal.');
      if (skippedFiles.length > 0) infoMsg(`Kept (may contain your edits): ${skippedFiles.join(', ')}`);
    });
    return { files: [], skippedFiles, mcp: {}, skills: [], backups: [], snapshots: [] };
  }

  // Summary & confirm (interactive only)
  quiet(ctx, () => {
    console.log();
    sectionHeader(dryRun ? 'Cleanup Summary (dry run)' : 'Cleanup Summary');
    if (filesToRemove.length > 0) infoMsg(`Files to remove: ${filesToRemove.length}`);
    if (skippedFiles.length > 0) infoMsg(`Kept (may contain your edits): ${skippedFiles.join(', ')}`);
    if (projectMcpCount > 0) infoMsg(`Project MCP servers to remove: ${projectMcpCount}`);
    if (skillsToRemove.length > 0) infoMsg(`Skills to remove: ${skillsToRemove.length}`);
    if (deleteBackups) infoMsg(`Backup files to delete: ${foundBackups.length}`);
  });

  if (!nonInteractive && !dryRun) {
    console.log();
    if (!(await confirm('Proceed with cleanup?', { defaultValue: false }))) {
      warnMsg('Cleanup cancelled.');
      return { files: [], skippedFiles, mcp: {}, skills: [], backups: [], snapshots: [], cancelled: true };
    }
  }

  const report = {
    files: filesToRemove.map((f) => path.relative(cwd, f)),
    skippedFiles,
    mcp: projectMcpToRemove,
    skills: skillsToRemove.map((s) => path.relative(cwd, s)),
    backups: deleteBackups ? foundBackups.map((b) => path.relative(cwd, b)) : [],
    snapshots: [],
  };

  // Execute (skipped entirely on --dry-run)
  if (dryRun) return report;

  quiet(ctx, () => {
    console.log();
    sectionHeader('Removing');
  });

  const removedFiles = [];
  for (const filePath of filesToRemove) {
    try {
      fs.removeSync(filePath);
      removedFiles.push(filePath);
      quiet(ctx, () => successMsg(`Removed: ${path.relative(cwd, filePath)}`));
    } catch (err) {
      fail(ctx, `Failed to remove ${path.relative(cwd, filePath)}: ${err.message}`);
    }
  }

  const removedSkillPaths = [];
  for (const skillPath of skillsToRemove) {
    try {
      fs.removeSync(skillPath);
      removedSkillPaths.push(skillPath);
      quiet(ctx, () => successMsg(`Removed skill: ${path.relative(cwd, skillPath)}`));
    } catch (err) {
      fail(ctx, `Failed to remove ${skillPath}: ${err.message}`);
    }
  }
  pruneSkillsLocks(removedSkillPaths);

  if (deleteBackups) {
    for (const backupPath of foundBackups) {
      try { fs.removeSync(backupPath); } catch { /* best-effort */ }
    }
    quiet(ctx, () => successMsg(`Deleted ${foundBackups.length} backup file(s)`));
  }

  for (const [agentId, serverIds] of Object.entries(projectMcpToRemove)) {
    const agent = AGENT_DEFINITIONS.find((a) => a.id === agentId);
    if (!agent) continue;

    const projectConfigPath = path.join(cwd, agent.projectMcpPath());
    try {
      // A project config dxai emptied out is deleted rather than left as `{}`.
      const opts = { removeIfEmpty: true, backup: !deleteBackups };
      const { removed, deletedFile, backup } = (agent.projectConfigFormat || agent.configFormat) === 'toml'
        ? removeTomlMcpServers(projectConfigPath, serverIds, opts)
        : removeJsonMcpServers(projectConfigPath, agent.projectMcpKey || agent.mcpKey, serverIds, opts);
      if (backup) report.snapshots.push(path.relative(cwd, backup));
      quiet(ctx, () => successMsg(`Removed ${removed} server(s) from project ${agent.name} config${deletedFile ? ' (file removed, nothing left in it)' : ''}`));
    } catch (err) {
      fail(ctx, `Failed to clean project ${agent.name} config: ${err.message}`);
    }
  }
  if (report.snapshots.length > 0) {
    quiet(ctx, () => infoMsg(`Backed up ${report.snapshots.length} project config file(s) first — \`dxai-cli rollback\` restores them.`));
  }

  const dirsToCheck = [
    path.join(cwd, '.cursor', 'rules'),
    path.join(cwd, '.cursor', 'commands'),
    ...Object.keys(CURSOR_COMMANDS).map((name) => path.join(cwd, '.cursor', 'skills', name)),
    path.join(cwd, '.cursor', 'skills'),
    path.join(cwd, '.cursor'),
    path.join(cwd, '.vscode'),
    path.join(cwd, '.gemini'),
    path.join(cwd, '.codex'),
    path.join(cwd, '.devin'),
    path.join(cwd, '.agents', 'skills'),
    path.join(cwd, '.agents'),
    path.join(cwd, '.claude', 'skills'),
    path.join(cwd, '.claude'),
    path.join(cwd, 'agent', 'skills'),
    path.join(cwd, 'agent'),
  ];

  for (const dir of dirsToCheck) {
    if (isEmptyDir(dir)) {
      try {
        fs.removeSync(dir);
      } catch { /* best-effort */ }
    }
  }

  // Prune the project manifest for the files, MCP servers and skills we removed.
  pruneProjectManifest(cwd, removedFiles, projectMcpToRemove);

  return report;
}

// Drop removed files/servers from the project manifest, plus anything it still
// records that is no longer on disk (removed by hand, or by a rollback).
function pruneProjectManifest(cwd, filePaths, projectMcpToRemove) {
  const manifestPath = path.join(cwd, PROJECT_MANIFEST_PATH);
  if (!fs.existsSync(manifestPath)) return;

  for (const [agentId, serverIds] of Object.entries(projectMcpToRemove)) {
    unrecordMcp(manifestPath, agentId, serverIds);
  }

  const m = readManifest(manifestPath);
  let changed = false;
  const removedRel = new Set(filePaths.map((f) => path.relative(cwd, f)));
  const files = m.files.filter((f) => !removedRel.has(f.relativePath) && fs.existsSync(path.join(cwd, f.relativePath)));
  if (files.length !== m.files.length) { m.files = files; changed = true; }

  for (const [agentId, servers] of Object.entries(m.mcp)) {
    const agent = AGENT_DEFINITIONS.find((a) => a.id === agentId);
    if (!agent?.projectMcpPath) continue;
    const p = path.join(cwd, agent.projectMcpPath());
    let live;
    try {
      live = (agent.projectConfigFormat || agent.configFormat) === 'toml'
        ? scanTomlMcpConfig(p, Object.keys(servers))
        : scanJsonMcpConfig(p, agent.projectMcpKey || agent.mcpKey, Object.keys(servers), { strict: true });
    } catch {
      continue; // unreadable proves nothing — keep the records
    }
    for (const id of Object.keys(servers)) {
      if (!live.includes(id)) { delete servers[id]; changed = true; }
    }
    if (Object.keys(servers).length === 0) { delete m.mcp[agentId]; changed = true; }
  }
  for (const [id, entry] of Object.entries(m.skills || {})) {
    const remaining = manifestSkillDirs(entry, id).filter((d) => fs.existsSync(path.join(d, 'SKILL.md')));
    if (remaining.length === 0) { delete m.skills[id]; changed = true; }
    else if (remaining.length !== manifestSkillDirs(entry, id).length) {
      m.skills[id] = forgetDirs(entry, remaining);
      changed = true;
    }
  }
  if (changed) writeManifest(manifestPath, m);
}

// ── Main Cleanup Entry Point ──

const CLEANUP_SCOPES = ['system', 'project', 'both'];

// `dxai cleanup [scope]` — interactive by default; --yes/--json run without
// prompts (removing everything dxai-managed except files that may carry the
// user's edits, and backups), --dry-run reports without touching anything.
export async function cleanup(scopeArg, opts = {}) {
  const runtime = normalizeOptions(opts);
  const json = runtime.json;
  const nonInteractive = runtime.nonInteractive || json;
  const dryRun = runtime.dryRun;
  const ctx = { nonInteractive, dryRun, json, includeBackups: !!opts.backups, errors: [] };

  let scope = scopeArg;
  if (scope && !CLEANUP_SCOPES.includes(scope)) {
    throw new Error(`Unknown cleanup scope: ${scope}. Known: ${CLEANUP_SCOPES.join(', ')}`);
  }

  // In the home directory the project paths *are* the global configs, and the
  // project manifest is the system manifest. An explicit project cleanup there
  // is refused; `both` just skips the project half.
  const inHome = isHomeDirectory(process.cwd());
  if (scope === 'project' && inHome) {
    throw new Error('Project cleanup cannot run in your home directory: its project paths are your global configs. cd into the project first (use `cleanup system` for global configs).');
  }

  if (!json) {
    printBanner();
    sectionHeader(dryRun ? 'Cleanup (dry run)' : 'Cleanup');
    console.log();
  }

  if (!scope) {
    if (nonInteractive) {
      scope = 'both';
    } else {
      const { picked } = await prompt([
        {
          type: 'list',
          name: 'picked',
          message: 'What would you like to clean up?',
          choices: [
            { name: 'System — global MCP configs, skills, backups', value: 'system' },
            { name: 'Project — project files, rules, commands', value: 'project' },
            { name: 'Both — system and project', value: 'both' },
          ],
        },
      ]);
      scope = picked;
    }
  }
  if (scope === 'project' && inHome) {
    throw new Error('Project cleanup cannot run in your home directory. cd into the project first.');
  }

  const { home } = detectOS();
  const report = { ok: true, dryRun, scope, system: null, project: null, errors: [] };

  if (scope === 'system' || scope === 'both') {
    report.system = await runSystemCleanup(home, ctx);
  }

  if (scope === 'both' && inHome) {
    report.project = { skipped: 'home directory' };
    quiet(ctx, () => infoMsg('Skipped project cleanup: this is your home directory, not a project.'));
  } else if (scope === 'project' || scope === 'both') {
    report.project = await runProjectCleanup(ctx);
  }

  report.errors = ctx.errors;
  report.ok = ctx.errors.length === 0;
  if (!report.ok) process.exitCode = 1;

  if (json) {
    process.stdout.write(JSON.stringify(report, null, 2) + '\n');
    return report;
  }

  console.log();
  if (dryRun) warnMsg('Dry run — no files were changed.');
  else if (report.ok) successMsg('Cleanup complete.');
  else errorMsg(`Cleanup finished with ${ctx.errors.length} error(s) — see above.`);
  console.log();
  return report;
}
