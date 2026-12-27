---
title: Install
description: Get dxai on macOS, Linux or Windows, update it, and remove it again.
---

:::note[Not released yet]
Version 2 has no published release. The installers below work once 2.0.0 is out. Until then, [build it from source](#build-from-source).
:::

## macOS and Linux

```bash
curl -fsSL https://github.com/nandha-kumar-hajari/dxai/releases/latest/download/install.sh | sh
```

This puts one program in `~/.local/bin`. To use another folder, set `DXAI_INSTALL_DIR`.

## Windows

```powershell
irm https://github.com/nandha-kumar-hajari/dxai/releases/latest/download/install.ps1 | iex
```

This puts `dxai.exe` in `%LOCALAPPDATA%\Programs\dxai` and adds that folder to your PATH. Open a new terminal afterwards.

## Build from source

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
git clone --branch next https://github.com/nandha-kumar-hajari/dxai
cd dxai
mkdir -p ~/.local/bin
go build -o ~/.local/bin/dxai ./cmd/dxai
dxai version
```

It prints `dxai dev`. A copy you built yourself does not update itself: pull the code and build again.

If the terminal says `command not found`, `~/.local/bin` is not on your PATH. For zsh:

```bash
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && exec zsh
```

## What else you need

- **At least one coding agent.** dxai starts the agent you have; it does not install one. `dxai status` shows which it found, and where to get the others.
- **Node.js**, only for servers that run on your computer, such as Playwright.
- **bubblewrap**, only on Linux, to keep those servers away from your credential files.

## Update

```bash
dxai update
```

This installs the newest signed release, then downloads the versions in its catalogue that you use. dxai looks for a new version once a day in the background and tells you on the next start. To turn that off, set `DXAI_NO_UPDATE_CHECK=1`.

## Remove

```bash
dxai undo cursor        # first, for each app you used "dxai apply" on
rm ~/.local/bin/dxai
rm -r ~/.config/dxai ~/.local/share/dxai ~/.local/state/dxai ~/.cache/dxai
```

`~/.config/dxai` holds your own choices, so keep it if you may come back. On Windows the folders are `%APPDATA%\dxai` and `%LOCALAPPDATA%\dxai`.
