---
title: Cursor, VS Code, Antigravity and Devin
description: Put your setup into apps that dxai cannot start, and take it out again.
---

These apps read their servers and skills from fixed files, so dxai writes there, but only when you ask.

```bash
dxai apply cursor --explain     # show what would change
dxai apply cursor               # also: vscode, antigravity, devin
dxai undo cursor
```

Restart the app afterwards.

| App | Servers go into | Skills go into |
|---|---|---|
| `cursor`, now called Grok Build | `~/.cursor/mcp.json` | `~/.cursor/skills` |
| `vscode` | `~/.copilot/mcp-config.json` | `~/.copilot/skills` |
| `antigravity` | `~/.gemini/config/mcp_config.json` | `~/.gemini/config/skills` |
| `devin` | `~/.config/devin/mcp_config.json` | `~/.config/devin/skills` |

Copilot CLI reads the same files as VS Code. In VS Code, choose Copilot as the session target.

## What dxai does to your files

- It adds its own entries and keeps yours. If you already have an entry with the same name or address, yours stays.
- It saves a copy of the file first and prints where.
- `undo` takes out only what dxai added. Anything you edited since then stays.
- It does not touch a file that has comments, because it would lose them. Add the entries by hand in that case.

## Keep it up to date

An app has a copy of your setup, so it does not follow later changes. After `dxai add`, `remove` or `update`, run `dxai apply` again. dxai reminds you.

Only your own choices are applied, not a project's, because these files count for every project. The apps also keep their own safety settings.
