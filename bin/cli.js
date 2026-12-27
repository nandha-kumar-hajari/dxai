#!/usr/bin/env node

import { Command, Option } from 'commander';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { realpathSync } from 'node:fs';
import { run, apply, saveProfileCmd, listProfilesCmd } from '../src/index.js';
import { cleanup } from '../src/cleanup.js';
import { addMcp, removeMcp } from '../src/mcp-cmd.js';
import { rollbackCmd } from '../src/rollback.js';
import { listCmd, statusCmd, doctorCmd } from '../src/inspect.js';
import { updateCmd } from '../src/update.js';

const require = createRequire(import.meta.url);
const pkg = require('../package.json');

// Comma-separated list parser for repeatable selection flags.
const csv = (v) => v.split(',').map((s) => s.trim()).filter(Boolean);

// Build the configured commander program. Exported so doc generators (and any
// other tooling) can introspect subcommands and options as data.
export function buildProgram() {
  const program = new Command();

  program
    .name('dxai-cli')
    .description('Interactive CLI to bootstrap your AI-powered dev environment.')
    .version(pkg.version, '-v, --version', 'output the version number')
    .showHelpAfterError('(run with --help for usage)');

  // Shared options applied to setup subcommands.
  const sharedSetupOptions = (cmd) =>
    cmd
      .addOption(new Option('-y, --yes', 'skip prompts; use defaults / values from flags'))
      .addOption(new Option('--agents <list>', 'comma-separated agent IDs (cursor,claude-code,vscode,vscode-insiders,codex,gemini,antigravity,antigravity-ide,antigravity-cli,devin-desktop,devin-cli; former ids like windsurf still work)').argParser(csv))
      .addOption(new Option('--mcp <list>', 'comma-separated MCP server IDs').argParser(csv))
      .addOption(new Option('--skills <list>', 'comma-separated skill IDs').argParser(csv))
      .addOption(new Option('--tools <list>', 'comma-separated automation tool IDs to install globally with npm (agent-browser,agent-device); none unless named').argParser(csv))
      .addOption(new Option('--features <list>', 'comma-separated project feature IDs').argParser(csv))
      .addOption(new Option('--stack <list>', 'comma-separated tech stack IDs').argParser(csv))
      .addOption(new Option('--profile <nameOrPath>', 'load a saved profile (name or path)'))
      .addOption(new Option('--no-profile', 'skip auto-discovery of project/user profiles'))
      .addOption(new Option('--json', 'emit machine-readable JSON output (no colors, no spinners)'))
      .addOption(new Option('--dry-run', 'preview changes without writing'))
      .addOption(new Option('--no-update', 'skip the periodic catalog refresh check'));

  sharedSetupOptions(
    program
      .command('system')
      .description('System-level setup (global IDE configs, MCP servers, skills)')
      .action(async (opts) => {
        await run('system', opts);
      })
  );

  sharedSetupOptions(
    program
      .command('project')
      .alias('init')
      .description('Project-level setup (AGENTS.md project facts, CLAUDE.md, project MCP, .editorconfig, etc.)')
      .action(async (opts) => {
        await run('project', opts);
      })
  );

  sharedSetupOptions(
    program
      .command('both')
      .description('Run system + project setup in one go')
      .action(async (opts) => {
        await run('both', opts);
      })
  );

  program
    .command('cleanup [scope]')
    .alias('reset')
    .description('Remove dxai-managed configs, files, and skills (scope: system | project | both)')
    .addOption(new Option('-y, --yes', 'non-interactive; remove everything dxai-managed (custom-edit-prone files and backups are kept)'))
    .addOption(new Option('--backups', 'with --yes/--json: also delete .bak.<ts> backup files'))
    .addOption(new Option('--json', 'emit machine-readable JSON output (implies non-interactive)'))
    .addOption(new Option('--dry-run', 'preview what would be removed without deleting anything'))
    .action(async (scope, opts) => {
      await cleanup(scope, opts);
    });

  // dxai add <id...> — fast path: add MCP server(s) without the wizard
  program
    .command('add <mcp...>')
    .description('Add MCP server(s) to detected agents (fast path, no wizard). Takes catalogue ids or official MCP Registry names like io.github.owner/server')
    .addOption(new Option('--agents <list>', 'comma-separated agent IDs to target (default: detected)').argParser(csv))
    .addOption(new Option('--project', 'write to project-level config instead of global'))
    .addOption(new Option('-y, --yes', 'non-interactive; use defaults for any required inputs'))
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .addOption(new Option('--dry-run', 'preview what would be added without writing'))
    .action(async (mcp, opts) => {
      await addMcp(mcp, opts);
    });

  // dxai remove <id...> — fast path: remove MCP server(s) without the wizard
  program
    .command('remove <mcp...>')
    .alias('rm')
    .description('Remove MCP server(s) from detected agents (fast path, no wizard)')
    .addOption(new Option('--agents <list>', 'comma-separated agent IDs to target (default: detected)').argParser(csv))
    .addOption(new Option('--project', 'remove from project-level config instead of global'))
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .addOption(new Option('--dry-run', 'preview what would be removed without writing'))
    .action(async (mcp, opts) => {
      await removeMcp(mcp, opts);
    });

  // dxai rollback — restore config/project files from their latest .bak.<ts>
  program
    .command('rollback')
    .description('Restore dxai-managed files from their most recent .bak.<ts> backup')
    .addOption(new Option('--list', 'list restorable backups without changing anything'))
    .addOption(new Option('-y, --yes', 'restore the latest backup for every file without prompting'))
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .addOption(new Option('--dry-run', 'preview what would be restored without writing'))
    .action(async (opts) => {
      await rollbackCmd(opts);
    });

  // dxai apply [name|path] — non-interactive run from a saved profile
  program
    .command('apply [nameOrPath]')
    .description('Run setup using a saved profile (auto-loads ./.dxai/profile.json if no name given)')
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .addOption(new Option('--dry-run', 'preview changes without writing'))
    .action(async (nameOrPath, opts) => {
      await apply(nameOrPath, opts);
    });

  // dxai save-profile <name> — capture flag values into a profile file
  program
    .command('save-profile [name]')
    .description('Save selections as a profile. Defaults to ~/.dxai/profiles/<name>.json')
    .addOption(new Option('--mode <mode>', 'mode to record: system | project | both'))
    .addOption(new Option('--agents <list>', 'comma-separated agent IDs').argParser(csv))
    .addOption(new Option('--mcp <list>', 'comma-separated MCP server IDs').argParser(csv))
    .addOption(new Option('--skills <list>', 'comma-separated skill IDs').argParser(csv))
    .addOption(new Option('--tools <list>', 'comma-separated automation tool IDs (installed globally with npm)').argParser(csv))
    .addOption(new Option('--features <list>', 'comma-separated feature IDs').argParser(csv))
    .addOption(new Option('--stack <list>', 'comma-separated stack IDs').argParser(csv))
    .addOption(new Option('--here', 'save as project-local ./.dxai/profile.json instead'))
    .addOption(new Option('--path <path>', 'save to an explicit file path'))
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .action(async (name, opts) => {
      await saveProfileCmd(name, opts);
    });

  // dxai profiles — list discoverable profiles
  program
    .command('profiles')
    .description('List discoverable profiles (~/.dxai/profiles + ./.dxai)')
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .action(async (opts) => {
      await listProfilesCmd(opts);
    });

  // dxai list — show what dxai installed (from manifest)
  program
    .command('list')
    .description('Show dxai-managed installs from the manifest (system + project)')
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .action(async (opts) => {
      await listCmd(opts);
    });

  // dxai status — diff manifest vs actual config files
  program
    .command('status')
    .description('Compare manifest with live config files; surface drift')
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .action(async (opts) => {
      await statusCmd(opts);
    });

  // dxai doctor — validate environment + configs
  program
    .command('doctor')
    .description('Validate dxai installation: configs parse, env vars set, tools on PATH')
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .addOption(new Option('--handshake', 'spawn each installed MCP server and verify it speaks JSON-RPC over stdio'))
    .action(async (opts) => {
      await doctorCmd(opts);
    });

  // dxai update — refresh registry cache (MCP servers, skills) from remote
  program
    .command('update')
    .description('Fetch the latest registry (MCP servers, skills) and cache it locally')
    .addOption(new Option('--json', 'emit machine-readable JSON output'))
    .addOption(new Option('--registry-version <ref>', 'registry tag/branch to fetch (default: main)'))
    .addOption(new Option('--registry-url <url>', 'registry base URL (overrides DXAI_REGISTRY_URL)'))
    .addOption(new Option('--no-resolve', 'skip re-resolving registry-linked MCP servers live from the official MCP Registry'))
    .action(async (opts) => {
      await updateCmd(opts);
    });

  // Default action when no subcommand is given — preserve interactive menu.
  // Commander routes an unknown subcommand here as a positional argument, so
  // name the mistake instead of leaking "too many arguments for 'start'".
  sharedSetupOptions(
    program
      .command('start', { isDefault: true, hidden: true })
      .argument('[command]')
      .description('Interactive menu (default when no subcommand is given)')
      .action(async (command, opts) => {
        if (command !== undefined) {
          program.error(`error: unknown command '${command}'`);
        }
        await run(undefined, opts);
      })
  );

  // Examples block.
  program.addHelpText(
    'after',
    `
Examples:
  $ npx dxai-cli                                     # interactive menu
  $ npx dxai-cli system                              # interactive system setup
  $ npx dxai-cli project --yes                       # accept defaults, no prompts
  $ npx dxai-cli system -y --agents cursor,claude-code --mcp github,playwright
  $ npx dxai-cli project -y --stack react,node --features agents-md,cursor-commands
  $ CI=true npx dxai-cli system --agents cursor      # non-interactive, JSON output
  $ npx dxai-cli save-profile myteam --agents cursor --mcp github,playwright
  $ npx dxai-cli add github playwright               # add MCP servers to detected agents
  $ npx dxai-cli add context7 --agents cursor,codex  # target specific agents
  $ npx dxai-cli add io.github.upstash/context7      # any server from the official MCP Registry
  $ npx dxai-cli remove github --dry-run             # preview an MCP removal
  $ npx dxai-cli apply myteam                        # run setup from a saved profile
  $ npx dxai-cli apply --dry-run                     # auto-load ./.dxai/profile.json
  $ npx dxai-cli profiles                            # list saved profiles
  $ npx dxai-cli cleanup                             # remove dxai-managed configs
  $ npx dxai-cli rollback --list                     # show restorable .bak backups
  $ npx dxai-cli rollback --dry-run                  # preview a restore, write nothing

Profiles are auto-loaded from (in order):
  ./.dxai/profile.json   (project-local)
  ~/.dxai/config.json    (user-level)
  ~/.dxairc(.json)
Pass --no-profile to skip auto-discovery, or --profile <nameOrPath> to override.

Environment:
  CI=true                  Non-interactive, with JSON output (same as --yes --json)
  NO_COLOR=1               Disable colored output
  DXAI_DRY_RUN=1           Equivalent to --dry-run
  DXAI_NO_AUTO_UPDATE=1    Disable the periodic catalog refresh (same as --no-update)
  DXAI_UPDATE_TTL_DAYS=N   Days between catalog refresh checks (default 7)
  DXAI_UPDATE_TIMEOUT_MS=N Network timeout for the background refresh (default 4000)
  DXAI_REGISTRY_URL=<url>  Override the registry base URL (host a fork)
  DXAI_MCP_REGISTRY_URL=<url>  Override the official MCP Registry base URL
`
  );

  return program;
}

// Only parse argv when invoked as the entry script (not when imported).
const invokedDirectly = (() => {
  try {
    if (!process.argv[1]) return false;
    const selfPath = realpathSync(fileURLToPath(import.meta.url));
    const argvPath = realpathSync(process.argv[1]);
    return selfPath === argvPath;
  } catch {
    return false;
  }
})();

if (invokedDirectly) {
  buildProgram().parseAsync(process.argv).catch((err) => {
    // Expected failures (unknown id, missing profile, no TTY, ...) are thrown
    // with a message meant for the user; a stack trace only obscures it. Set
    // DXAI_DEBUG=1 to see where it came from.
    const message = err?.message || String(err);
    console.error(process.env.DXAI_DEBUG ? (err.stack || message) : `Error: ${message}`);
    process.exit(1);
  });
}
