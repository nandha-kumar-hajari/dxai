---
title: Safety
description: What dxai protects you from, what each safety level does in each agent, and what it cannot do.
---

## What dxai does

- **Verified publishers only.** Every item comes from the publisher's own repository, and the publisher's own website links to that repository. Items are checked for hidden text and risky commands. A new version waits 7 days before it can enter the catalogue.
- **Exact copies.** Each item has a fixed version and a fingerprint of every file. An altered copy is not used.
- **Trust for projects.** Hooks, servers and skills from a cloned project stay out until you approve them.
- **Hooks are off** in plugins until you allow that exact version.
- **Local servers are not handed your keys.** They start without your environment variables. On macOS, and on Linux with bubblewrap, they also cannot read `~/.ssh`, `~/.aws` and similar places. Browser servers such as Playwright bring their own sandbox and are the exception.
- **Signed updates.** `dxai update` installs only a release signed with dxai's key, and never an older one.

"From a verified publisher" tells you who made something. It does not promise that it is free of mistakes.

## Safety levels

Set `level` under `[safety]` in [`dxai.toml`](/start/your-setup/#the-file).

- `relaxed` leaves the agent's own rules as they are.
- `standard`, the default, keeps the agent away from credential files such as `~/.ssh`, `~/.aws` and `~/.npmrc`.
- `strict` also covers `.env` files, and turns on the agent's sandbox where that can be done for one session.

Agents differ in what they can enforce:

| Agent | `standard` | `strict` |
|---|---|---|
| Claude Code | Blocks its file reader and commands it recognises, such as `cat`. A script could still read them | Adds `.env` files, and a sandbox that covers scripts too |
| Codex | Blocked by the system for every command | Adds `.env` files |
| Grok Build | Blocks its file reader and commands it recognises | Adds `.env` files |
| OpenCode | Blocks its file reader, and asks before each command | Adds `.env` files |
| Copilot CLI | Asks before reading outside the project, but does not block | Turns on its sandbox, which blocks credential files but not `.env` |
| Gemini CLI | Keeps its own rules: it asks before commands, but does not block | The same |

If you set your own sandbox or permission rules in Codex or OpenCode, those count instead, and dxai tells you. `dxai <agent> --explain` shows what applies.

## What it cannot do

- Find every hidden instruction, or see changes inside servers that others host.
- Protect an agent that you start without dxai.
- Keep local servers from reading your files on Windows, which has no tool for it.
- Hide keys in your environment from a local server that goes looking for them. On macOS and Windows, and on Linux without bubblewrap, a program can read the variables of the agent that started it. Hosted servers have no such access.

## Check your computer

```bash
dxai audit
```

This lists everything your agents can load, including what other tools installed, and what to fix first. It only reads, and nothing leaves your computer.

## Privacy

dxai needs no account and sends no usage data. It goes online to download what you chose and to look for updates.

## Report a problem

Please report security problems [privately on GitHub](https://github.com/nandha-kumar-hajari/dxai/security/advisories/new), not in a public issue.
