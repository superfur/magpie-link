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
- **Careful with secrets.** Passwords, key passphrases and the gateway token live in the system keychain; the host key is pinned to a fingerprint you verified or checked against `known_hosts`.

![The panel](docs/images/panel.png)

## Quick start

1. On the server, start the gateway and make sure its model list answers on the loopback address. See [Server setup](docs/server.md).
2. Download the ZIP for your system and CPU from [Releases](https://github.com/superfur/magpie-link/releases/latest) and unpack it. Intel / AMD is `amd64`; Apple silicon and ARM devices are `arm64`. There are two editions of the same program: `magpie-link-cli-…` for the terminal, and `magpie-link-gui-…`, whose installer also sets up the [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) desktop app. With Homebrew:

   ```sh
   brew tap superfur/magpie-link https://github.com/superfur/magpie-link
   brew install magpie-link
   ```

3. In the unpacked folder (on Windows PowerShell, replace `./magpie-link` with `.\magpie-link.exe`):

   ```sh
   ./magpie-link init     # prints the path of your new configuration file
   ```

   Open that JSON file and fill in the SSH address, user, fingerprint and model IDs. If you already connect with `ssh myserver`, this is enough for the SSH part: `"ssh_address": "myserver", "ssh_auth": "agent"` (or `"key"`). Then:

   ```sh
   ./magpie-link setup    # stores the SSH password or key passphrase in the system keychain
   ./magpie-link ui       # starts the tunnel and opens the panel
   ```

4. From a project folder, start Claude Code through the tunnel:

   ```sh
   /path/to/magpie-link claude
   ```

To start the tunnel at every login, run `sh install.sh` (macOS / Linux) or double-click `install.cmd` (Windows). After installation, open a new terminal on any system and use `ml` to start Claude Code or `ml-reconnect` to restore the tunnel. In the GUI edition, run `sh install-gui.sh` or double-click `install-gui.cmd` instead: it does the same, then installs CC GUI and connects it to the tunnel, so you can chat in a window right away. Details are in the [Client guide](docs/client.md).

## Commands

| Command | What it does |
|---|---|
| `init` | Create the configuration template and print its path |
| `setup` | Store what the login needs: SSH password or key passphrase, and the gateway token if the configuration asks for one |
| `run` | Run the tunnel and the panel in the foreground |
| `ui` | Open the panel in a browser; starts the tunnel first if it is not running |
| `tray` | Show a tray icon for the running instance: state, open the panel, reconnect |
| `status` | Print the tunnel state, the gateway check and the remaining quota |
| `reconnect` | Open a new SSH session now, starting the local instance if needed |
| `password` / `token` | Replace a stored credential |
| `env` | Print the environment variables that point Anthropic- and OpenAI-compatible tools at the tunnel |
| `claude [args...]` | Start Claude Code in the current folder, pointed at the tunnel |
| `ccgui` | Add the tunnel to [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) as its Claude Code channel and select it; `ccgui remove` takes it out |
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
python3 scripts/package.py        # twelve ZIPs (cli and gui), SHA256SUMS and the release notes in dist/
python3 scripts/diagram.py        # regenerate the workflow diagram
```

`config.go` holds the configuration, `credentials.go` talks to the system keychain, `ssh.go` resolves the route (ssh config, jump hosts), the login method and the host key check, `tunnel.go` keeps SSH alive and forwards TCP, `panel.go` and `ui/index.html` are the panel, `tray.go` and `notify.go` are the tray icon and the notifications, `lang.go` holds the version and the language switch, and `main.go` is the command line. The macOS tray icon needs cgo; every other build is pure Go. Personal connection settings and credentials always stay outside the repository.

## License

[MIT](LICENSE). Third-party components are listed in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
