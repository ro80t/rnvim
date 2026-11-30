# rnvim

A Go CLI for quickly connecting nvim to a devcontainer, docker, podman, or ssh target.

## Install

```sh
go install github.com/ro80t/rnvim@latest
```

## Usage

```
rnvim connect devcontainer [workspace]   [--feature <ref>] [--strategy auto|install|push] [--config <dir>] [--nvim-bin <path>] [-- nvim args...]
rnvim connect docker <container>         [--strategy auto|install|push] [--config <dir>] [--nvim-bin <path>] [-- nvim args...]
rnvim connect podman <container>         [--strategy auto|install|push] [--config <dir>] [--nvim-bin <path>] [-- nvim args...]
rnvim connect ssh <[user@]host>          [--strategy auto|install|push] [--config <dir>] [--nvim-bin <path>] [-p port] [-i identity] [-- nvim args...]
```

- Anything after `--` is passed to the remote nvim (e.g. `-- src/main.go`).

- `--config` defaults to the local `$XDG_CONFIG_HOME/nvim` (`%LOCALAPPDATA%\nvim` on Windows).
- `devcontainer` runs `devcontainer up` without touching `devcontainer.json`, then provisions
  nvim in the container the same way as `docker` (`--strategy`), and runs it as the
  devcontainer's `remoteUser` in its workspace folder. `--feature <ref>` optionally
  adds a feature via `--additional-features` (e.g. `ghcr.io/devcontainers-extra/features/neovim-apt-get:1`).
  Requires the `devcontainer` CLI (`npm i -g @devcontainers/cli`).

## nvim provisioning strategy (`--strategy`)

- `auto` (default): try installing `nvim` over the network first, using the target's package
  manager (apt/dnf/apk/pacman/brew). If that fails, or the target's nvim is older than v0.9,
  automatically fall back to pushing the local `nvim` binary + runtime to `~/.rnvim` on the target.
- `install`: network install only. Exits with an error if it fails (no fallback).
- `push`: always push the local `nvim` binary + config.

Since `push` copies the local `nvim` binary as-is, **the local and remote OS/CPU architecture
must match** (e.g. you can't push directly from a Windows host into a Linux target — run rnvim
from WSL instead, or point `--nvim-bin` at a binary built for the target's architecture).

## What rnvim leaves alone on the target

nvim runs with `NVIM_APPNAME=rnvim` and `-u <your init file>`, so your config is copied to the
target's `~/.config/rnvim` and plugins/state go to `~/.local/share/rnvim` etc. The target's own
`~/.config/nvim`, system-wide `sysinit.vim`/site plugins and `$VIMINIT` are not loaded, and no
`XDG_*` variable is overridden, so git, LSP servers and `:terminal` shells started from nvim keep
seeing the target's normal environment. This needs nvim v0.9+ on the target (or pushed).

## How connecting works

docker/podman use `exec -it` (`-i` only when stdin isn't a terminal) and ssh uses `ssh -t` to attach a PTY straight to the remote nvim
TUI. There's no RPC-based remote UI client (`nvim --server`/`--remote-ui`) — building a real
terminal UI client was out of scope for the effort involved.

## Requirements

- Locally: the `docker`/`podman` CLI, or an OpenSSH client (`ssh`/`scp`). The `devcontainer` CLI
  if you use the `devcontainer` subcommand.
- For the `push` strategy, a local nvim install with the standard layout
  (`<prefix>/bin/nvim` + `<prefix>/share/nvim/runtime`).

## Contributing

See [.github/CONTRIBUTING.md](.github/CONTRIBUTING.md) for development setup and guidelines.
