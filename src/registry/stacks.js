// ── Tech Stack Registry ──

export const TECH_STACKS = [
  { id: 'react', name: 'React', label: 'React / Next.js / TypeScript' },
  { id: 'vue', name: 'Vue', label: 'Vue / Nuxt' },
  { id: 'svelte', name: 'Svelte', label: 'Svelte / SvelteKit' },
  { id: 'python', name: 'Python', label: 'Python / FastAPI / Django' },
  { id: 'node', name: 'Node.js', label: 'Node.js / Express' },
  { id: 'go', name: 'Go', label: 'Go / Gin / Echo' },
  { id: 'rust', name: 'Rust', label: 'Rust' },
  { id: 'mobile', name: 'Mobile', label: 'React Native / Flutter' },
];

// Cursor commands templates
export const CURSOR_COMMANDS = {
  pr: `# Create Pull Request

1. Look at all staged and unstaged changes with \`git diff\`
2. Write a clear commit message following conventional commits format
3. Stage all changes and commit
4. Push to the current branch
5. Use \`gh pr create\` to open a PR with a descriptive title and body
6. Return the PR URL when done
`,

  'fix-issue': `# Fix GitHub Issue

1. Accept an issue number as input
2. Fetch the issue details using \`gh issue view\`
3. Analyze the issue description and any linked code
4. Find the relevant files in the codebase
5. Implement the fix following project conventions
6. Write tests for the fix
7. Run the test suite to verify
8. Create a PR that references the issue with "Fixes #<number>"
`,

  review: `# Code Review

1. Run the linter on all changed files
2. Run the full test suite
3. Check for common issues:
   - Unused imports or variables
   - Missing error handling
   - Missing TypeScript types
   - Hardcoded values that should be config
   - Console.log statements that should be removed
   - Missing tests for new functionality
4. Summarize findings with severity levels (critical, warning, suggestion)
`,

  'test-all': `# Run All Tests

1. Detect the test framework being used (jest, vitest, pytest, go test, etc.)
2. Run the full test suite
3. If any tests fail, analyze the failures
4. Suggest fixes for failing tests
5. Provide a summary of test results
`,

  refactor: `# Refactor Module

1. Accept a file or directory path as input
2. Analyze the current code structure
3. Identify code smells: duplication, long functions, deep nesting, etc.
4. Propose a refactoring plan
5. Wait for approval before proceeding
6. Implement the refactoring step by step
7. Run tests after each step to ensure nothing breaks
8. Provide a before/after summary
`,
};

// ── Generated instruction files ──
//
// These builders write AGENTS.md / CLAUDE.md / GEMINI.md into *other people's*
// repos, so they state only what dxai verified in that repo (src/detect-project.js):
// declared framework versions, runtime and module settings, the package manager,
// the commands the repo defines, and the tools it has configured. No style rules,
// no framework advice, no "maturity" guesses — those were generic, often wrong for
// the repo at hand (Svelte 5 runes in a Svelte 4 app, ESM in a CommonJS codebase),
// and every agent already knows the generic advice. AGENTS.md is the one file with
// content, read natively by most agents; an agent that needs its own file gets
// one that imports AGENTS.md (see writeProjectInstructions), so nothing drifts.

const COMMAND_LABELS = {
  dev: 'Dev server', test: 'Test', build: 'Build', lint: 'Lint', format: 'Format', typecheck: 'Type check',
};

const code = (s) => '`' + s + '`';

function stackNames(selectedStacks) {
  return selectedStacks.map((id) => TECH_STACKS.find((s) => s.id === id)?.name || id);
}

// The facts body shared by AGENTS.md and the fallback CLAUDE.md / GEMINI.md.
export function projectFacts(selectedStacks = [], profile = null) {
  const project = [];
  const stacks = stackNames(selectedStacks);
  if (stacks.length) project.push(`- Stack: ${stacks.join(', ')}`);
  const frameworks = profile?.language?.frameworks || [];
  if (frameworks.length) project.push(`- Declared versions: ${frameworks.map((f) => `${f.name} ${code(f.version)}`).join(', ')}`);
  for (const fact of profile?.language?.runtime || []) project.push(`- ${fact}`);
  if (profile?.tooling?.packageManager) project.push(`- Package manager: ${profile.tooling.packageManager}`);
  if (profile?.monorepo?.detected) project.push(`- Monorepo: ${profile.monorepo.type}`);

  const commands = Object.entries(profile?.commands || {})
    .filter(([key]) => COMMAND_LABELS[key])
    .sort(([a], [b]) => Object.keys(COMMAND_LABELS).indexOf(a) - Object.keys(COMMAND_LABELS).indexOf(b))
    .map(([key, cmd]) => `- ${COMMAND_LABELS[key]}: ${code(cmd)}`);

  const tooling = [];
  const t = profile?.tooling || {};
  if (t.linter) tooling.push(`- Linter: ${t.linter.type} (${code(t.linter.configFile)})`);
  if (t.formatter) tooling.push(`- Formatter: ${t.formatter.type} (${code(t.formatter.configFile)})`);
  if (t.testFramework) tooling.push(`- Test framework: ${t.testFramework.type}`);
  if (t.typeChecker) tooling.push(`- Type checker: ${t.typeChecker.type} (${code(t.typeChecker.configFile)})`);
  if (t.ci) tooling.push(`- CI: ${t.ci.type} (${code(t.ci.path)})`);

  const sections = [];
  if (project.length) sections.push(`## Project\n\n${project.join('\n')}`);
  if (commands.length) sections.push(`## Commands\n\n${commands.join('\n')}`);
  if (tooling.length) sections.push(`## Tooling\n\n${tooling.join('\n')}`);
  if (sections.length === 0) {
    sections.push('## Project\n\nNothing detected yet: no manifest, lockfile or tool config was found when this file was generated.');
  }
  return sections.join('\n\n');
}

const EDIT_NOTE = [
  '<!--',
  '  Generated by dxai-cli from what it could verify in this repo. dxai never',
  '  overwrites this file, so it is yours: add what an agent cannot infer from',
  '  the code — architecture, conventions, gotchas, where secrets live.',
  '-->',
].join('\n');

export function buildAgentsMd(selectedStacks, profile = null) {
  return `# AGENTS.md\n\n${EDIT_NOTE}\n\n${projectFacts(selectedStacks, profile)}\n`;
}

// An agent's own instruction file (`instructionFile` in src/detect.js: CLAUDE.md,
// GEMINI.md), written only for agents that don't read AGENTS.md themselves.
// With an AGENTS.md in the project it is a one-line import of it, so the facts
// live in one place; without one it carries the facts itself.
export function buildInstructionFile({ name, importLine }, agentName, selectedStacks, profile = null, { importAgentsMd = false } = {}) {
  if (!importAgentsMd) return `# ${name}\n\n${EDIT_NOTE}\n\n${projectFacts(selectedStacks, profile)}\n`;
  return [
    `# ${name}`,
    '',
    importLine,
    '',
    `<!-- Project facts live in AGENTS.md (imported above), shared by every agent. Add ${agentName}-specific instructions below. -->`,
    '',
  ].join('\n');
}
