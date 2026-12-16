# Magpie Link

**English** · [简体中文](README.zh-CN.md)

[![Test and package](https://github.com/superfur/magpie-link/actions/workflows/build.yml/badge.svg)](https://github.com/superfur/magpie-link/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/superfur/magpie-link)](https://github.com/superfur/magpie-link/releases/latest)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-informational)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

Use an LLM gateway that runs on your own server from any computer, through one SSH tunnel. The gateway can be anything that speaks the Anthropic or the OpenAI API on the server's loopback address; with [Magpie](docs/server.md) the panel also shows quota and usage. Magpie Link keeps the tunnel alive, reconnects on its own, and ships a local panel and a tray icon. A single binary for macOS, Linux and Windows; it only listens on the IPv4 loopback address.

![How Magpie Link works](docs/images/workflow.png)

## What you get

- **One tunnel per computer.** Every project and every Anthropic- or OpenAI-compatible client shares `http://127.0.0.1:13425`.
- **A panel in your browser.** `magpie-link ui` shows the tunnel state, the remaining quota of each window with its reset time, 30-day usage, recent requests, the model list and the tunnel event log. English and Chinese, light and dark.
- **Stays connected.** SSH keepalives, automatic reconnect with backoff, an idle probe for SSH entries that drop quiet sessions, and a reason logged for every interruption. A tray icon shows the state, and a system notification tells you when the tunnel stays down or comes back.
- **Logs in the way you already do.** Password, private key or `ssh-agent`; host aliases, keys and `ProxyJump` from `~/.ssh/config`; jump hosts; extra port forwards next to the gateway.
- **Careful with secrets.** Passwords, key passphrases and the gateway token live in the system keychain; on a system without one they go to a file only your account can read, and only if you agree. The host key is pinned to a fingerprint you verified or checked against `known_hosts`.

![The panel](docs/images/panel.png)

## Quick start

1. On the server, start the gateway and make sure its model list answers on the loopback address. See [Server setup](docs/server.md).
2. Install with one line. It is the same on every system, with or without a desktop:

   ```sh
   # macOS and Linux
   curl -fsSL https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.sh | sh
   ```

   ```powershell
   # Windows, in PowerShell
   irm https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.ps1 | iex
   ```

   It downloads the latest release, checks it against `SHA256SUMS` and runs `magpie-link install`. The first time, that asks for the SSH server (`user@host:port`, an alias from `~/.ssh/config`, or your whole `ssh` command), how to log in and the host fingerprint. It logs in once, lets you pick the models and writes the configuration for you. If Claude Code is missing, it offers to run the official installer.

3. Open a new terminal in a project folder and start Claude Code through the tunnel:

   ```sh
   ml
   ```

The tunnel runs in the background and starts at every login; no terminal has to stay open. Run the same line again to upgrade, and `magpie-link uninstall` to remove it. Magpie Link is one file: it needs no Go, Node.js, Python or `ssh` program.

**Other ways to install**

- **Download.** Take the ZIP for your system from [Releases](https://github.com/superfur/magpie-link/releases/latest) (Intel / AMD is `amd64`; Apple silicon and ARM are `arm64`), unpack it, and double-click `install.cmd` on Windows or `install.command` on macOS, or run `sh install.sh`. The macOS build is not signed by Apple: if macOS blocks the double-click, allow it under System Settings → Privacy & Security, or use the line above, which is not affected.
- **With a desktop app.** The `magpie-link-gui-…` ZIP has `install-gui` as well, which also installs [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) and connects it to the tunnel. `magpie-link install --gui` does the same.
- **Homebrew.** `brew tap superfur/magpie-link https://github.com/superfur/magpie-link && brew install magpie-link`, then `magpie-link setup` and `brew services start magpie-link`.

Details are in the [Client guide](docs/client.md).

## Commands

| Command | What it does |
|---|---|
| `install` / `uninstall` | Set everything up for this user, also for upgrades / remove it again and keep the configuration. `--gui` adds CC GUI, `--no-service` skips starting at login |
| `setup` | First run: ask for the server, test the login and write the configuration. Later: store missing credentials |
| `start` / `stop` | Start the tunnel in the background / stop it |
| `ui` | Open the panel in a browser; starts the tunnel in the background first if it is not running. Also the default without a command |
| `tray` | Show a tray icon for the running instance: state, open the panel, reconnect |
| `status` | Print the tunnel state, the gateway check and the remaining quota |
| `logs [-f]` | Print the end of the log; `-f` keeps following it |
| `reconnect` | Open a new SSH session now, starting the local instance if needed |
| `password` / `token` | Replace a stored credential |
| `env` | Print the environment variables that point Anthropic- and OpenAI-compatible tools at the tunnel |
| `claude [args...]` | Start Claude Code in the current folder, pointed at the tunnel; starts the tunnel if needed |
| `ccgui` | Add the tunnel to [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) as its Claude Code channel and select it; `ccgui remove` takes it out |
| `init` | Only write a configuration template to edit by hand, and print its path |
| `run` | Run the tunnel in the foreground, for service managers and debugging |
| `version` | Print the version |

`magpie-link -p work <command>` uses `work.json` in the configuration folder instead of `config.json`, for a second tunnel. Output is English by default. Set `"language": "zh"` in the configuration, or `MAGPIE_LINK_LANG=zh`, for Chinese. The panel has its own switch.

## Documentation

- [Client guide](docs/client.md): configuration, login methods, jump hosts, the panel, tray icon, background service, troubleshooting
- [Server setup](docs/server.md): the gateway, SSH entry requirements, an OpenSSH example
- [Releasing](docs/release.md): versions, tags and checksums
- [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

## Development

```sh
go vet ./... && go test ./...     # tests start their own SSH server on loopback
go run . run                      # uses your own configuration
python3 scripts/package.py        # twelve ZIPs (cli and gui), four tar.gz, SHA256SUMS and the release notes in dist/
python3 scripts/diagram.py        # regenerate the workflow diagram
```

`config.go` holds the configuration, `setup.go` is the first-run setup, `start.go` starts and stops the background instance, `install.go` is the installation shared by all systems (what differs per system is in `package/platform.sh` and `platform.ps1`, built into the program), `credentials.go` talks to the system keychain, `ssh.go` resolves the route (ssh config, jump hosts), the login method and the host key check, `tunnel.go` keeps SSH alive and forwards TCP, `panel.go` and `ui/index.html` are the panel, `tray.go` and `notify.go` are the tray icon and the notifications, `lang.go` holds the version and the language switch, and `main.go` is the command line. The macOS tray icon needs cgo; every other build is pure Go. Personal connection settings and credentials always stay outside the repository.

## License

[MIT](LICENSE). Third-party components are listed in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
