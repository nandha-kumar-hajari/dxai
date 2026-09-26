---
title: Profile Schema
description: Fields a dxai profile JSON file may contain. 8 keys.
---
<!--
AUTO-GENERATED — do not edit by hand.
Regenerate via: npm run docs:generate
Source: src/profile.js (PROFILE_KEYS) — generator: scripts/docs/gen-profile-schema.mjs
-->

A profile is a JSON file capturing what `dxai-cli system` / `dxai-cli project` should install. CLI flags always beat profile values.

Auto-discovery: `./.dxai/profile.json` → `~/.dxai/config.json` → `~/.dxairc`. Override with `--profile <nameOrPath>`. See [Guide / Profiles](/guide/profiles/) for usage.

## Fields

| Key | Type | Description |
| --- | --- | --- |
| `mode` | `"system"` \| `"project"` \| `"both"` | Default mode `dxai-cli apply` runs when this profile is active. |
| `agents` | `string[]` | Agent IDs to configure — see [Supported Agents](/reference/agents/) for the list; former ids (e.g. windsurf) are accepted. |
| `mcp` | `string[]` | MCP server IDs to install. See [Registry / MCP servers](/registry/mcp-servers/). |
| `skills` | `string[]` | Skill IDs to install. See [Registry / Skills](/registry/skills/). |
| `tools` | `string[]` | Automation tools to install globally with npm (`agent-browser`, `agent-device`). Opt-in: none are installed unless listed here or passed with `--tools`. |
| `features` | `string[]` | Project features to generate (agents-md, agent-instructions, cursor-commands, editorconfig, etc.). `cursor-rules` is retired and accepted as a no-op. |
| `stack` | `string[]` | Tech stack IDs. See [Registry / Stacks](/registry/stacks/). |
| `mcpInputs` | `object` | Per-server input values, keyed by server ID. Saved with the profile but **not yet applied** by setup: required inputs still come from the prompt, or their defaults with `--yes`. |

## Example

```json
{
  "mode": "both",
  "agents": [
    "cursor",
    "claude-code"
  ],
  "mcp": [
    "playwright",
    "context7"
  ],
  "skills": [
    "frontend-design"
  ],
  "tools": [
    "agent-browser"
  ],
  "features": [
    "agents-md",
    "agent-instructions",
    "editorconfig"
  ],
  "stack": [
    "react",
    "node"
  ]
}
```

## Forward compatibility

Unknown keys are silently dropped when the profile is read. New keys can be added in future dxai releases without breaking existing profiles.
