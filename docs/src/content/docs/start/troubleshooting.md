---
title: Troubleshooting
description: What dxai's messages mean and what to do.
---

Start with these two. Neither changes anything:

```bash
dxai status
dxai claude --explain
```

| Message | What to do |
|---|---|
| `... is not installed. Get it from: ...` | Install the agent from that page. If you have it, make sure its folder is on your PATH |
| `leaving out what this project adds, because it is not trusted yet` | Run `dxai trust` in a terminal |
| `... already trusts this project, so ... cannot be left out` | The agent trusts the folder, so dxai cannot hold back the named file. Review it with `dxai trust`, or remove it |
| `leaving out "...": ... does not match its verified copy` | A file in dxai's copy changed. Get a clean one with `dxai update` |
| `needs Node.js, which is not installed` | Install [Node.js](https://nodejs.org), or remove that server |
| `leaving out ...: it is not in the catalogue` | The name is wrong or no longer offered. Look for it with `dxai search`, or run `dxai remove` |
| `unknown setting "..."` | There is a typo in the named `dxai.toml` |
| `cannot change ...: it has comments, which would be lost` | Add the entries to that file by hand. `dxai apply APP --explain` shows which |
| `... your own entry stays as it is` | You already have a server with that name. Remove yours if you want dxai's |
| `could not look for a newer dxai` | You may be offline. If it says the release is not signed, do not install it, and please report it |

## A server does not show up

- Hosted servers may need you to sign in: use `/mcp` in Claude Code, or the agent's own command.
- If you already have a server with the same name in the agent, yours is used.
- To run a local server by hand and see its errors: `dxai mcp run playwright`. It waits for input; stop it with Ctrl-C.

## Rule dxai out

`dxai claude --plain` starts the agent without dxai's setup. If the problem is still there, it is not dxai's.

## Report a bug

[Open an issue](https://github.com/nandha-kumar-hajari/dxai/issues) with the output of `dxai version`, your system, and the message. Read through `--explain` output before you paste it, because it shows folder names.
