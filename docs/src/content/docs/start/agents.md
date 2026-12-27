---
title: Supported agents
description: Which agents dxai can start, and what each one gets.
---

## Started by dxai

| Agent | Command | Skills | Servers | Plugins |
|---|---|---|---|---|
| [Claude Code](https://code.claude.com/docs/en/setup) | `dxai claude` | yes | yes | yes |
| [Codex](https://learn.chatgpt.com/docs/codex/cli) | `dxai codex` | yes | yes | skills and hosted servers |
| [GitHub Copilot CLI](https://docs.github.com/en/copilot/how-tos/copilot-cli/install-copilot-cli) | `dxai copilot` | yes | yes | skills and hosted servers |
| [Grok Build](https://docs.grok.com/build/overview) | `dxai grok` | yes | yes | skills and hosted servers |
| [OpenCode](https://opencode.ai/docs/) | `dxai opencode` | yes | yes | skills and hosted servers |
| [Gemini CLI](https://geminicli.com/docs/get-started/installation/) | `dxai gemini` | no | yes | hosted servers |

Gemini CLI has no way to add skills for one session.

An agent is on this list only while dxai's test with the real program passes. What each one can enforce is under [Safety levels](/start/safety/#safety-levels).

If you already set up a server with the same name in the agent, yours is used.

## Set up with `dxai apply`

Cursor (now Grok Build), VS Code, Antigravity and Devin. See [Cursor, VS Code, Antigravity and Devin](/start/editors/).
