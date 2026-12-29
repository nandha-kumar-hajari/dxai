---
title: Changelog
description: "Auto-generated from git history. Grouped by conventional-commit type."
---
<!--
AUTO-GENERATED — do not edit by hand.
Regenerate via: npm run docs:generate
Source: git log (generator: scripts/docs/gen-changelog.mjs)
-->

Auto-generated from git history. Conventional-commit prefixes (`feat:`, `fix:`, `chore:`, etc.) are grouped; everything else lands under "Other changes".

## Unreleased

### Documentation

- say that version 2 can be installed ([`7a7fe2e`](https://github.com/nandha-kumar-hajari/dxai/commit/7a7fe2e099c40122567c3abaf73ad7a4516c4fac))

### CI / build

- run the Go tests on every pull request ([`0f8f56b`](https://github.com/nandha-kumar-hajari/dxai/commit/0f8f56b3961530fa6cdf8cb6c7b75da3b098c93a))

### Other changes

- Merge pull request #10 from nandha-kumar-hajari/next ([`c778f1a`](https://github.com/nandha-kumar-hajari/dxai/commit/c778f1a16bf27a4d435dfb54b0331a25c5495fd4))
- Merge pull request #9 from nandha-kumar-hajari/next ([`324155a`](https://github.com/nandha-kumar-hajari/dxai/commit/324155a2826785816ff17bc567fda06d1fe85c07))

## v2.0.0 — 2026-12-27

### Features

- add a dev mode that leaves real settings alone ([`554bbfb`](https://github.com/nandha-kumar-hajari/dxai/commit/554bbfb44ae8111c2581313c9d4a28e040698952))
- import choices from dxai 1.x ([`cc5f3cb`](https://github.com/nandha-kumar-hajari/dxai/commit/cc5f3cb6994b4771c876c7b86ce910b1cb099d8c))
- signed releases, installers and self-update ([`bd4e8eb`](https://github.com/nandha-kumar-hajari/dxai/commit/bd4e8eb3ed47647f9dd38dc86e96f7401fa87a57))
- keep credential files from local servers on Linux ([`f153b06`](https://github.com/nandha-kumar-hajari/dxai/commit/f153b06fff7d269148f5dcf198f41e3b7a1341b9))
- apply a Setup to editors, and undo it ([`48c6c9b`](https://github.com/nandha-kumar-hajari/dxai/commit/48c6c9b8e9ddcce4df1e4e658db6635a59006312))
- add plugins to a Setup, with hooks off until allowed ([`8b8306f`](https://github.com/nandha-kumar-hajari/dxai/commit/8b8306fb9b92421d72d013e4e6ad6d2792dcb06e))
- grow the catalogue to 18 publishers and add plugins ([`d3ba06d`](https://github.com/nandha-kumar-hajari/dxai/commit/d3ba06dc300adb514b9275392c945ef020eeab9b))
- start Copilot, Gemini, Grok Build and OpenCode ([`9152a7d`](https://github.com/nandha-kumar-hajari/dxai/commit/9152a7d5f8898c2854bb5598a4edee006fb75a03))
- add the dxai commands and audit ([`6ae08bc`](https://github.com/nandha-kumar-hajari/dxai/commit/6ae08bcfa2bae0f9a6374b2d372ef5a371287b53))
- start Claude Code and Codex with a session-only setup ([`79786cb`](https://github.com/nandha-kumar-hajari/dxai/commit/79786cb7d840e419e5c27977e663db3fef096440))
- add the verified-publisher catalogue and store ([`65f9d26`](https://github.com/nandha-kumar-hajari/dxai/commit/65f9d260c6f4a10b00e30aa7c34bbfed4e85c19d))
- read dxai.toml layers and check skill files ([`921c381`](https://github.com/nandha-kumar-hajari/dxai/commit/921c381685127d1281f1f8f7b8b7dd59fc8c9e19))

### Bug fixes

- explain a Setup whose plugin is not downloaded yet ([`54a4b28`](https://github.com/nandha-kumar-hajari/dxai/commit/54a4b288cce3ccf6f5c7cf87f8e50db9f5bb8b76))
- close the gaps found in review ([`db834be`](https://github.com/nandha-kumar-hajari/dxai/commit/db834be60342f922ba65d0767ee113c0a31a10bb))
- remove find-skills from the catalogue ([`4a495da`](https://github.com/nandha-kumar-hajari/dxai/commit/4a495da2a385d764e34fba5cbc200f5b0cf6e147))

### Documentation

- give the site a landing page of its own ([`bcb2b15`](https://github.com/nandha-kumar-hajari/dxai/commit/bcb2b15fee35dd503df45752f342e499ed375af6))
- build from main, and test every push to it ([`35a650a`](https://github.com/nandha-kumar-hajari/dxai/commit/35a650aed427db32d255a984f0f4cd3dbcb6869e))
- replace the site's guide with one for the new dxai ([`0eab5a2`](https://github.com/nandha-kumar-hajari/dxai/commit/0eab5a2b255ec2a18f0bd9ef7122ba4aa0d9ac59))
- describe the new dxai ([`eb820e8`](https://github.com/nandha-kumar-hajari/dxai/commit/eb820e80b57897061071cce563e4fbaf0576d99b))
- regenerate changelog for v1.1.0 ([`7b667f9`](https://github.com/nandha-kumar-hajari/dxai/commit/7b667f97e902acc10247d3075e98a1a574fbed29))

### CI / build

- do not fail a release rehearsal on its own cleanup ([`429343e`](https://github.com/nandha-kumar-hajari/dxai/commit/429343ee53eeb8bb6485401735d6370a32fe269e))
- stop runs that a newer push replaced ([`32cea68`](https://github.com/nandha-kumar-hajari/dxai/commit/32cea68b456d97fabd97eda62d0bbcad8fa15e05))
- retry dropped connections when building the catalogue ([`181db4e`](https://github.com/nandha-kumar-hajari/dxai/commit/181db4eb1bda5999da5ee5a96d47c634cf050df7))
- rehearse releases next to the tests ([`c2b9f6d`](https://github.com/nandha-kumar-hajari/dxai/commit/c2b9f6d4005acfa04249a959cc7c8fd3098edb44))
- propose a catalogue update every week ([`8d6cb06`](https://github.com/nandha-kumar-hajari/dxai/commit/8d6cb0687fa0f5ebb767c17afff4fb142a255540))

### Chores

- add the key that signs releases ([`ad95dbf`](https://github.com/nandha-kumar-hajari/dxai/commit/ad95dbfb97f8fd35400579fc2ce2eb445f37ad49))

### Other changes

- Merge pull request #8 from nandha-kumar-hajari/next ([`3e852c1`](https://github.com/nandha-kumar-hajari/dxai/commit/3e852c1e8130dd7388064dcc90026b26208ec8d2))
- Merge pull request #7 from nandha-kumar-hajari/next ([`adb5816`](https://github.com/nandha-kumar-hajari/dxai/commit/adb581696d3a2d7249b2267968547d0c7dce03d8))

## v1.1.0 — 2026-12-27

### Features

- accept official MCP Registry names in `dxai add` ([`f5fc6eb`](https://github.com/nandha-kumar-hajari/dxai/commit/f5fc6eb37432132bdbf91a13d1bbcfc767476938))
- re-resolve registry-linked servers live from the MCP Registry ([`497dad1`](https://github.com/nandha-kumar-hajari/dxai/commit/497dad1f386161c97a83fde819fe7b12c6a8dc85))
- sync the bundled catalogue from the MCP Registry ([`4cd82a0`](https://github.com/nandha-kumar-hajari/dxai/commit/4cd82a042e895d2a67d3824e90fb2e9b317a01b0))
- resolver for the official MCP Registry ([`aac8918`](https://github.com/nandha-kumar-hajari/dxai/commit/aac8918f6918494a53d0815880dc828e4a9a9086))
- add fast-path `dxai add`/`remove` commands and `init` alias ([`fb775cb`](https://github.com/nandha-kumar-hajari/dxai/commit/fb775cb30dcbf3de5e19103ac32a3a18e5025f23))
- add dxai rollback to restore config backups ([`d9ce31f`](https://github.com/nandha-kumar-hajari/dxai/commit/d9ce31fd7595c9abe51981dc1821bb0228dc2e53))
- centralize network timeout + retry/backoff in src/net.js ([`dc486bd`](https://github.com/nandha-kumar-hajari/dxai/commit/dc486bd5318f2e79ef0b85d4426f8976d7afb6e2))

### Bug fixes

- expand backslash paths in MCP inputs on Windows ([`72d90c2`](https://github.com/nandha-kumar-hajari/dxai/commit/72d90c2e53981f9eab40ddf753f83abf1020d9a1))
- read the bundled catalogue, not ~/.dxai cache, in tests and scripts ([`42d9517`](https://github.com/nandha-kumar-hajari/dxai/commit/42d9517b344155d0c87546141f13180c9598ff81))
- make syntax check portable to Windows ([`a66b947`](https://github.com/nandha-kumar-hajari/dxai/commit/a66b947a886e691630e802e9bd63d7b6cb935972))
- portable test runner; exclude changelog from docs drift gate ([`f427835`](https://github.com/nandha-kumar-hajari/dxai/commit/f427835caeec130fe54863edb626a81121071d16))

### Refactor

- rename CLI tool from dxai to dxai-cli ([`35de8b3`](https://github.com/nandha-kumar-hajari/dxai/commit/35de8b3a1cdeb2a2c7358fa29cc3c6d5d451b521))
- collapse duplicated system/project paths into shared helpers ([`ea6a30e`](https://github.com/nandha-kumar-hajari/dxai/commit/ea6a30e8ff9aabb036c68a71b94134fad734cbff))
- replace curl shell-out with native fetch in installSkills ([`1389bab`](https://github.com/nandha-kumar-hajari/dxai/commit/1389bab6c326b0cf3ee86d383abd975bd68b1aca))

### Documentation

- update AGENTS.md and related documentation for Node.js version upgrade and CLI enhancements ([`ecc9531`](https://github.com/nandha-kumar-hajari/dxai/commit/ecc95315bc0fe7bb71217f4de6d8124baca7c318))
- update AGENTS.md and related documentation for agent enhancements and CLI improvements ([`ac05f22`](https://github.com/nandha-kumar-hajari/dxai/commit/ac05f22866786df0b96ecd6e221e4ef7e7961ee8))
- update README and CLI references to use dxai-cli ([`fa4de19`](https://github.com/nandha-kumar-hajari/dxai/commit/fa4de197f1c7d45c891b2de9f17ba31bb193cde8))
- update references to dxai to dxai-cli across documentation ([`1b12e22`](https://github.com/nandha-kumar-hajari/dxai/commit/1b12e2226ee976e57a942c11afc151f66e065916))
- update AGENTS.md and related documentation for agent renaming and enhancements ([`93d464c`](https://github.com/nandha-kumar-hajari/dxai/commit/93d464c4e11c18c63a69c2ab6b389a37fc89abaa))
- describe the MCP Registry integration ([`ca917eb`](https://github.com/nandha-kumar-hajari/dxai/commit/ca917eb03602e1d762e104adf0daf9d95cd12cb1))
- serve site at apex domain dxai.dev ([`649491e`](https://github.com/nandha-kumar-hajari/dxai/commit/649491eb4f1fc7081cbb2924adda456262b7387f))
- document add/remove/init fast-path commands ([`956d9f3`](https://github.com/nandha-kumar-hajari/dxai/commit/956d9f39aee3b48ac6eafb3700c3133d9029dde7))
- mark security & robustness items shipped; add rollback docs ([`29e390c`](https://github.com/nandha-kumar-hajari/dxai/commit/29e390c5502071c42c9409120151444d17f8fe18))

### Tests

- make path and file mode assertions pass on Windows ([`8359b90`](https://github.com/nandha-kumar-hajari/dxai/commit/8359b90d7cdef0d5b7ac61bc2c67bd188f39371c))
- cover installSkills fetch fallback; tighten SKILL.md guard ([`608f5fb`](https://github.com/nandha-kumar-hajari/dxai/commit/608f5fb8299e7cbe58a2cf07a591d1101f5defc1))

### Chores

- update version to 1.1.0 and enhance release documentation ([`b0a5180`](https://github.com/nandha-kumar-hajari/dxai/commit/b0a5180ae860ba8a599808c64ce68bd311a9565c))
- bump version to 1.0.1 in package.json and package-lock.json ([`6607096`](https://github.com/nandha-kumar-hajari/dxai/commit/6607096bf1d188c73329fc6cdaac28b45bad0d4b))
- sync package description and roadmap with current state ([`524326d`](https://github.com/nandha-kumar-hajari/dxai/commit/524326df8dbda91f4f8286a8ecb97803ea21f242))

### Other changes

- Merge pull request #6 from nandha-kumar-hajari/chore/release-1.1.0 ([`addef87`](https://github.com/nandha-kumar-hajari/dxai/commit/addef8764f73a2058ce349cb13d098a540761b5e))
- Merge pull request #5 from nandha-kumar-hajari/fix/audit-2026-09 ([`daa808c`](https://github.com/nandha-kumar-hajari/dxai/commit/daa808ccdbec89bedff2aea0f2e21f2db16c5bb3))
- publishing npm updates ([`377aa9d`](https://github.com/nandha-kumar-hajari/dxai/commit/377aa9dc1c27c13e32eb892590865f082022a8d1))
- Merge pull request #4 from nandha-kumar-hajari/sfixesfable-docs-and-landing-updates ([`f99b370`](https://github.com/nandha-kumar-hajari/dxai/commit/f99b370dadebe4b3011b11a2253a5a7c42acf5ad))
- Update AGENTS.md with architecture and command enhancements; add ESLint configuration and CI linting job. Introduce new automation tools catalog and improve cleanup command options. Revise README for clarity and update documentation components. ([`a9809c1`](https://github.com/nandha-kumar-hajari/dxai/commit/a9809c12a29dcb0b6310715f1b8e4d5f093f54ac))
- Merge pull request #3 from nandha-kumar-hajari/audit-fixes ([`99ee582`](https://github.com/nandha-kumar-hajari/dxai/commit/99ee58275175ab6158de12f0cef17507c2db298d))
- Refactor registry for security  handling and enhance validation. Introduce atomic file write operations for safer config and manifest updates. Implement comprehensive validation for registry data to prevent command injection and ensure safe execution. Update AGENTS.md to document new features and clarify registry data handling. Improve cleanup processes to maintain accurate system and project manifests. Enhance tests for atomic file operations and registry validation. ([`5228ef2`](https://github.com/nandha-kumar-hajari/dxai/commit/5228ef26365ddf0d337a921e222503bcfd56781f))
- Update AGENTS.md and ROADMAP.md to reflect new features and improvements. Enhance testing coverage from 42 to 81 tests, add release/versioning guidelines, and document the new periodic catalog auto-refresh feature. Update CLI options for registry versioning and handshake testing, and improve agent definitions for better transport handling. Modify config writer to support version pinning for package specifications. ([`562ae4a`](https://github.com/nandha-kumar-hajari/dxai/commit/562ae4abd2c0ecf93d341441d221bc9f757cc3dd))
- Add automation tool detection and installation features. Introduce new CLI option for automation tools, enhance runtime to handle tool selection, and implement installation logic for agent-browser and agent-device. Update manifest to record installed tools and modify related files for improved project structure. ([`4484b38`](https://github.com/nandha-kumar-hajari/dxai/commit/4484b3871f9b70e5622af383650bf023b93d36d1))
- Added Agent Rules ([`2ce8e15`](https://github.com/nandha-kumar-hajari/dxai/commit/2ce8e15b525771ef27434126a10784ad165a6dce))
- Enhance CLI and agent detection features. Update agent definitions to include new Antigravity IDE and CLI applications. Improve command detection logic to check for both command-line tools and installed applications on macOS. Modify CLI options to reflect updated agent IDs. ([`465390c`](https://github.com/nandha-kumar-hajari/dxai/commit/465390cecfb118e99a6f959951c9833ef9610a22))
- Merge pull request #1 from nandha-kumar-hajari/astro-docs ([`ab67d49`](https://github.com/nandha-kumar-hajari/dxai/commit/ab67d490e23482e7b233da31b66166039ffd5c61))
- Update documentation and references to reflect project name change to 'dxai'. Modify links in README.md, guide, and reference documents to point to the new repository. Enhance .gitignore to exclude Playwright test runner outputs and cache files. Update configuration files for consistency with the new project structure. ([`5779cf3`](https://github.com/nandha-kumar-hajari/dxai/commit/5779cf3d73fc8db6e7ec995b4bd21e3d6c449657))
- Update project structure and documentation. Enhance .gitignore to exclude build artifacts and Playwright session files. Modify package.json and package-lock.json to reflect project name change to 'dxai' and add new scripts for documentation management. Improve README.md with detailed CLI usage instructions and features. Introduce CI workflow for documentation drift checks. ([`fb85580`](https://github.com/nandha-kumar-hajari/dxai/commit/fb85580c6df03d6024cbceea7b7cc7f34dbdb1a8))
- Enhance CLI functionality and documentation. Introduce new commands for managing profiles, introspection, and registry updates. Update package.json with new scripts and dependencies. Add a roadmap for future development and implement CI workflow for testing and validation. ([`e64b034`](https://github.com/nandha-kumar-hajari/dxai/commit/e64b0345b1226b085561a2e46b80c00dc177136a))
- Enhance project configuration and detection features. Introduce project detection logic to identify tech stacks, tooling, and Git info. Update cursor rules and project instruction writers to support optional profile injection. Refactor AGENTS.md and CLAUDE.md generation to utilize new detection capabilities. ([`cf3b495`](https://github.com/nandha-kumar-hajari/dxai/commit/cf3b495c9031856c20707d5ae9b787eb59d08deb))
- Rename project, updating all references in package.json, README.md, CLI, and source files to reflect the new name. Adjust branding and cleanup messages accordingly. ([`204555b`](https://github.com/nandha-kumar-hajari/dxai/commit/204555be32fe858247e1209aa58d92389914c09b))
- Implement CLI cleanup command and local development instructions; add .gitignore and package-lock.json files, remove deprecated cli.js and skills.js files. ([`ba7d085`](https://github.com/nandha-kumar-hajari/dxai/commit/ba7d085d2f2457c5fa848e4859d7aa8f68738b82))
- Add interactive CLI for AI-powered development environment setup, including branding, configuration writing, OS detection, agent management, and MCP server integration. ([`b64f5c1`](https://github.com/nandha-kumar-hajari/dxai/commit/b64f5c12850012a8b231edd96b127543d03a744b))
