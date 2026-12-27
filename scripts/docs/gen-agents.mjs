import os from 'node:os';
import { AGENT_DEFINITIONS, INSTALL_COMMANDS, AGENT_ID_ALIASES } from '../../src/detect.js';
import { writePage, mdTable } from './lib/render.mjs';

// Render a home-relative path the same way on every generator host so the
// committed page never drifts with the machine that regenerated it.
const HOME = '/home/you';
const tilde = (p) => (typeof p === 'string' ? p.replace(HOME, '~') : p);
const code = (s) => '`' + s + '`';
const list = (v) => (Array.isArray(v) ? v : v ? [v] : []);

// Agent paths depend on the OS (VS Code's user dir) and on overrides such as
// CODEX_HOME. Render them as the CLI computes them on a given platform with no
// overrides set, so the page is identical whichever machine (or CI runner)
// regenerates it — the drift gate used to fail on Linux for a page made on macOS.
const PATH_ENV = ['CODEX_HOME', 'CLAUDE_CONFIG_DIR', 'APPDATA', 'LOCALAPPDATA'];
function onPlatform(platform, fn) {
  const realPlatform = os.platform;
  const saved = PATH_ENV.map((k) => [k, process.env[k]]);
  os.platform = () => platform;
  for (const k of PATH_ENV) delete process.env[k];
  try {
    return fn();
  } finally {
    os.platform = realPlatform;
    for (const [k, v] of saved) if (v !== undefined) process.env[k] = v;
  }
}

// One path, or the macOS and Linux paths when they differ.
function unixPath(fn) {
  const mac = tilde(onPlatform('darwin', fn));
  const linux = tilde(onPlatform('linux', fn));
  return mac === linux ? code(mac) : `${code(mac)} (macOS), ${code(linux)} (Linux)`;
}

function describeDialect(d) {
  if (!d) return '—';
  if (d.kind === 'claude-cli') return '`claude mcp add --scope user …`';
  if (d.kind === 'toml') return 'TOML `[mcp_servers.<id>]`, env forwarded via `env_vars`';
  const env = { dollar: '`${VAR}`', vscode: '`${env:VAR}`', literal: 'value substituted at write time' }[d.envRef] || '—';
  const typed = d.typed ? ` · \`type\` on ${Object.keys(d.typed).join('/')}` : '';
  return `JSON, remote key \`${d.urlKey}\`, env ${env}${typed}`;
}

export default function generate() {
  const sections = [];

  sections.push(
    'Every tool dxai can detect and configure, generated from `AGENT_DEFINITIONS` in `src/detect.js` — the single source of truth the CLI, tests and health checks all read.',
    '',
    'Each definition is verified against the vendor\'s current documentation and stamped with the date. The weekly agent-health workflow flags entries past their review window, install channels that disappeared, and docs that moved.',
    '',
  );

  sections.push('## Detection');
  sections.push('');
  sections.push('An agent counts as installed when any signal hits: a command on `PATH`, a macOS app bundle, or a documented install path that is often missing from `PATH`. The state directory is reported separately.');
  sections.push('');
  sections.push(mdTable(
    ['ID', 'Name', 'Commands', 'macOS app', 'Install paths', 'State dir'],
    AGENT_DEFINITIONS.map((a) => [
      code(a.id),
      a.name,
      list(a.detectCommand).map(code).join(', ') || '—',
      list(a.detectApp).map(code).join(', ') || '—',
      (typeof a.detectPaths === 'function' ? onPlatform('linux', () => a.detectPaths(HOME)) : []).map((p) => code(tilde(p))).join(', ') || '—',
      unixPath(() => a.configDir(HOME)),
    ]),
  ));
  sections.push('');

  sections.push('## MCP configuration');
  sections.push('');
  sections.push('Where dxai writes MCP servers for each agent, and the dialect it writes them in. Where macOS and Linux differ both are shown; Windows equivalents follow each tool\'s convention (`%APPDATA%`, `%LOCALAPPDATA%`).');
  sections.push('');
  sections.push(mdTable(
    ['ID', 'Global file', 'Project file', 'Key', 'Dialect'],
    AGENT_DEFINITIONS.map((a) => [
      code(a.id),
      unixPath(() => a.globalMcpPath(HOME)) + (a.configFormat === 'cli' ? ' (via CLI)' : ''),
      typeof a.projectMcpPath === 'function' ? code('./' + a.projectMcpPath()) : '—',
      code(a.mcpKey) + (a.projectMcpKey && a.projectMcpKey !== a.mcpKey ? ' / ' + code(a.projectMcpKey) : ''),
      describeDialect(a.mcpDialect) + (a.projectMcpDialect ? '; project: ' + describeDialect(a.projectMcpDialect) : ''),
    ]),
  ));
  sections.push('');

  sections.push('## Instruction files');
  sections.push('');
  sections.push('dxai writes one `AGENTS.md` of verified project facts. Agents not listed here read it natively. An agent with its own file gets that file only when it can\'t read `AGENTS.md` itself — a one-line import of it — and never once its installed version reads `AGENTS.md` on its own, because a stray `CLAUDE.md` stops Claude Code reading nested `AGENTS.md` files.');
  sections.push('');
  sections.push(mdTable(
    ['ID', 'Own file', 'Imports AGENTS.md with', 'Reads AGENTS.md natively since'],
    AGENT_DEFINITIONS.filter((a) => a.instructionFile).map((a) => [
      code(a.id), code(a.instructionFile.name), code(a.instructionFile.importLine), a.instructionFile.readsAgentsMdSince ? `v${a.instructionFile.readsAgentsMdSince}` : 'not yet',
    ]),
  ));
  sections.push('');

  sections.push('## Install commands');
  sections.push('');
  sections.push(mdTable(
    ['ID', 'macOS', 'Linux', 'Windows'],
    AGENT_DEFINITIONS.map((a) => {
      const c = INSTALL_COMMANDS[a.id] || {};
      return [code(a.id), c.macOS ? code(c.macOS) : '—', c.Linux ? code(c.Linux) : '—', c.Windows ? code(c.Windows) : '—'];
    }),
  ));
  sections.push('');

  const notices = AGENT_DEFINITIONS.filter((a) => a.notice);
  if (notices.length) {
    sections.push('## Notices');
    sections.push('');
    for (const a of notices) sections.push(`- **${a.name}** — ${a.notice}`);
    sections.push('');
  }

  const aliases = Object.entries(AGENT_ID_ALIASES);
  if (aliases.length) {
    sections.push('## Former ids');
    sections.push('');
    sections.push('Renamed tools keep answering to their old id in `--agents`, profiles and manifests.');
    sections.push('');
    sections.push(mdTable(['Former id', 'Current id'], aliases.map(([from, to]) => [code(from), code(to)])));
    sections.push('');
  }

  sections.push('## Verification');
  sections.push('');
  sections.push(mdTable(
    ['ID', 'Verified', 'Checked against'],
    AGENT_DEFINITIONS.map((a) => [code(a.id), a.verifiedAt || '—', (a.docs || []).map((u) => `<${u}>`).join(', ') || '—']),
  ));
  sections.push('');

  writePage({
    relativePath: 'reference/agents.md',
    frontmatter: {
      title: 'Supported Agents',
      description: `${AGENT_DEFINITIONS.length} tools dxai detects and configures. Auto-generated from src/detect.js.`,
    },
    sourceLabel: 'src/detect.js (generator: scripts/docs/gen-agents.mjs)',
    body: sections.join('\n'),
  });

}
