# Magpie Link

**English** · [简体中文](README.zh-CN.md)

[![Test and package](https://github.com/superfur/magpie-link/actions/workflows/build.yml/badge.svg)](https://github.com/superfur/magpie-link/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/superfur/magpie-link)](https://github.com/superfur/magpie-link/releases/latest)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-informational)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

Use your own remote [Magpie](docs/server.md) gateway from any computer through one SSH tunnel. Magpie Link keeps the tunnel alive, reconnects on its own, and ships a local panel that shows the remaining quota and lets you reconnect with one click. A single binary for macOS, Linux and Windows; it only listens on the IPv4 loopback address.

![How Magpie Link works](docs/images/workflow.png)

## What you get

- **One tunnel per computer.** Every project and every Anthropic- or OpenAI-compatible client shares `http://127.0.0.1:13425`.
- **A panel in your browser.** `magpie-link ui` shows the tunnel state, the remaining quota of each window with its reset time, 30-day usage, recent requests, the model list and the tunnel event log. English and Chinese, light and dark.
- **Stays connected.** SSH keepalives, automatic reconnect with backoff, an idle probe for SSH entries that drop quiet sessions, and a reason logged for every interruption.
- **Careful with secrets.** The SSH password and the gateway token live in the system keychain; the host key is pinned to the fingerprint you verified.

![The panel](docs/images/panel.png)

## Quick start

1. On the server, start Magpie, make sure the model list answers, and get the ED25519 fingerprint of the SSH entry. See [Server setup](docs/server.md).
2. Download the ZIP for your system and CPU from [Releases](https://github.com/superfur/magpie-link/releases/latest) and unpack it. Intel / AMD is `amd64`; Apple silicon and ARM devices are `arm64`.
3. In the unpacked folder (on Windows PowerShell, replace `./magpie-link` with `.\magpie-link.exe`):

   ```sh
   ./magpie-link init     # prints the path of your new configuration file
   ```

   Open that JSON file and fill in the SSH address, user, fingerprint and model IDs. Then:

   ```sh
   ./magpie-link setup    # stores the SSH password in the system keychain
   ./magpie-link ui       # starts the tunnel and opens the panel
   ```

4. From a project folder, start Claude Code through the tunnel:

   ```sh
   /path/to/magpie-link claude
   ```

To start the tunnel at every login, run `sh install.sh` (macOS / Linux) or double-click `install.cmd` (Windows). Details are in the [Client guide](docs/client.md).

## Commands

| Command | What it does |
|---|---|
| `init` | Create the configuration template and print its path |
| `setup` | Store the SSH password, and the gateway token if the configuration asks for one |
| `run` | Run the tunnel and the panel in the foreground |
| `ui` | Open the panel in a browser; starts the tunnel first if it is not running |
| `status` | Print the tunnel state, the gateway check and the remaining quota |
| `reconnect` | Make the running instance open a new SSH session now |
| `password` / `token` | Replace a stored credential |
| `claude [args...]` | Start Claude Code in the current folder, pointed at the tunnel |
| `version` | Print the version |

Output is English by default. Set `"language": "zh"` in the configuration, or `MAGPIE_LINK_LANG=zh`, for Chinese. The panel has its own switch.

## Documentation

- [Client guide](docs/client.md): configuration, the panel, background service, troubleshooting
- [Server setup](docs/server.md): Magpie, SSH entry requirements, an OpenSSH example
- [Releasing](docs/release.md): versions, tags and checksums
- [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

## Development

```sh
go vet ./... && go test ./...     # tests start their own SSH server on loopback
go run . run                      # uses your own configuration
python3 scripts/package.py        # six ZIPs and SHA256SUMS in dist/
python3 scripts/diagram.py        # regenerate the workflow diagram
```

`config.go` holds the configuration, `credentials.go` talks to the system keychain, `tunnel.go` verifies the host, keeps SSH alive and forwards TCP, `panel.go` and `ui/index.html` are the panel, `lang.go` holds the version and the language switch, and `main.go` is the command line. Personal connection settings and credentials always stay outside the repository.

## License

[MIT](LICENSE). Third-party components are listed in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
