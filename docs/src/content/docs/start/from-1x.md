---
title: Coming from dxai-cli 1.x
description: Move your choices from the npm version, and clean up what it wrote.
---

Version 2 is a new program. It is not on npm, and it starts your agents with a setup instead of writing one into their settings.

```bash
dxai import                          # 1. carry over your skills and servers
npx dxai-cli@1.1.0 cleanup system    # 2. take the old entries out of your agents' settings
npm uninstall -g dxai-cli            # 3. if you had installed it
```

Do the import first: the cleanup empties the list that it reads.

`import` names what it could not carry over. Those are items that no verified publisher offers, such as `filesystem`, `memory` and `sequential-thinking`.

| In 1.x | In version 2 |
|---|---|
| `dxai-cli system` | `dxai add NAME`, then `dxai claude` |
| `dxai-cli project` | `dxai add NAME --project`. It no longer writes an `AGENTS.md` for you |
| `dxai-cli apply PROFILE` | `dxai.toml` in the project. `dxai apply` now means [something else](/start/editors/) |
| `dxai-cli status`, `doctor` | `dxai status`, `dxai audit` |
| `dxai-cli rollback`, `cleanup` | Not needed for agents that dxai starts. `dxai undo` for apps |

The 1.x pages are still in the menu, under "dxai-cli 1.x".
