# Client guide

**English** · [简体中文](zh-CN/client.md)

## Configuration and credentials

`magpie-link init` prints the path of your personal configuration and creates the template on first run. The default location is `~/Library/Application Support/magpie-link` on macOS, `~/.config/magpie-link` on Linux (`XDG_CONFIG_HOME` is honoured) and `%AppData%\magpie-link` on Windows. An existing file is never overwritten. Set `MAGPIE_LINK_CONFIG` to use a file somewhere else, for example to run a second tunnel.

| Field | What to enter |
|---|---|
| `ssh_address` | The SSH entry the client can reach, such as `ssh.example.org:22` |
| `ssh_user` | The account at that entry; with a gateway it may include the routing target |
| `ssh_host_fingerprint` | The ED25519 host fingerprint your administrator verified, including the `SHA256:` prefix |
| `local_port` / `remote_port` | The port your apps connect to / the loopback port of Magpie on the server |
| `model` / `small_model` | The main and the fast model ID published by the gateway; an empty string keeps your environment as it is |
| `gateway_requires_token` | `true` when the gateway wants a Bearer token; then run `magpie-link token` |
| `panel_port` | Optional. Port of the panel, `local_port + 1` when omitted |
| `language` | Optional. `en` (default) or `zh` for command-line output and tunnel events |

`setup` asks for the SSH password and, when the configuration requires it, the gateway token. Both are stored in the macOS Keychain, the Windows Credential Manager or the Linux Secret Service, scoped by SSH address, account and fingerprint. A new computer needs them entered again. `password` and `token` replace one credential each. On a Linux desktop the Secret Service must be unlocked; a foreground `run` can keep the SSH password in memory until it exits when nothing can store it.

## The panel

`magpie-link ui` opens `http://127.0.0.1:13426/` in your browser. If the tunnel is not running yet, the command starts it in the foreground first.

![The panel](images/panel.png)

| Area | What it shows |
|---|---|
| Connection | State of the SSH session, the path from your computer to the gateway, gateway latency, open requests, traffic, and how often the session was re-established |
| Reconnect | Opens a new SSH session immediately. After a rejected password or a fingerprint mismatch the tunnel pauses; fix the cause, then press this button |
| Remaining quota | Every quota window the gateway reports: percent left, percent used and the reset time. The bar turns amber below 30 % and red below 10 % |
| Usage | Requests, estimated cost and tokens of the last 30 days, with the cost per day |
| Recent requests | The latest requests the gateway served |
| Use it | The base URL and commands, ready to copy; the models the gateway offers, with the configured ones highlighted |
| Tunnel events | The last 200 connection events with the reason for each interruption |

Quota and usage come from Magpie's `/v1/magpie/quotas` and `/v1/magpie/usage` endpoints. With a gateway that lacks them, the panel still shows the tunnel and the model list. The language switch is in the top right corner; the panel follows your system's light or dark appearance.

The panel listens only on `127.0.0.1`, rejects requests that do not address it by that name, and never returns the password, the token or the fingerprint. The same information is available in a terminal with `magpie-link status`, and `magpie-link reconnect` does what the button does.

## Background service

Finish `init` and the configuration first, and stop any foreground instance or older tunnel using the same port. Then run `sh install.sh` in the unpacked folder on macOS or Linux, or double-click `install.cmd` on Windows. The tunnel then starts at login and restarts if it crashes.

| System | Check or restart | Logs and removal |
|---|---|---|
| macOS | `launchctl kickstart -k gui/$(id -u)/local.magpie-link` | Log in `~/Library/Logs/magpie-link.log`. To remove: `launchctl bootout gui/$(id -u)/local.magpie-link`, then delete `~/Library/LaunchAgents/local.magpie-link.plist` and `~/.local/bin/magpie-link` |
| Linux | `systemctl --user restart magpie-link` | `journalctl --user -u magpie-link`. To remove: `systemctl --user disable --now magpie-link`, delete `magpie-link.service` from the user unit folder and `~/.local/bin/magpie-link`, then `systemctl --user daemon-reload` |
| Windows | Run the `MagpieLink` task in Task Scheduler | Log in `%LocalAppData%\MagpieLink\forward.log`. To remove: end and delete the task, then delete the program in `%LocalAppData%\MagpieLink` |

To upgrade, run the install script of the new package again. Your configuration is stored separately and is kept. If Windows reports that the file is in use, end the task in Task Scheduler and try again.

## How the tunnel stays up

- Every 15 seconds the client sends an SSH keepalive; no reply within 10 seconds counts as a dead session.
- After an interruption it reconnects after 1 second, doubling the wait up to 30 seconds while attempts keep failing.
- While it reconnects, new requests wait up to 10 seconds instead of failing at once. Requests that were in flight when the session died must be sent again by the application.
- Some SSH entries close sessions that carried no data for a few minutes. When the tunnel was completely idle for two minutes, the client sends one small request to the gateway to keep the session in use.
- A rejected password or a fingerprint mismatch stops the retries, because repeating them cannot help and may lock the account. Fix the cause (`magpie-link password`, or the fingerprint in the configuration followed by a restart), then press **Reconnect**.

## Starting Claude Code from a project

Install Claude Code so that `claude` works in your terminal, then run this in the project folder:

```sh
~/.local/bin/magpie-link claude
```

Windows PowerShell:

```powershell
& "$env:LOCALAPPDATA\MagpieLink\magpie-link.exe" claude
```

Arguments after `claude` are passed on, and the exit code is Claude Code's own. Other clients that speak the Anthropic API use the base URL `http://127.0.0.1:13425`; clients that speak the OpenAI-compatible API usually need `/v1` appended. Adjust the port to your `local_port`.

## Troubleshooting

| Symptom | What to check |
|---|---|
| `cannot listen on 127.0.0.1:13425` | Another instance already runs. Use `magpie-link ui` or `status`; after upgrading from 0.1 run the install script again so the service uses the new program |
| The panel says "Stopped" | Read the red message: update the password or verify the fingerprint, then press Reconnect |
| The tunnel is connected but the gateway check fails | Forwarding permission at the SSH entry, the host and port Magpie listens on, and the token. See [Server setup](server.md#4-troubleshooting) |
| Frequent "the server closed the connection" events | The SSH entry enforces a session or idle limit. The event log shows how long each session lasted |
| No quota in the panel | The gateway does not expose `/v1/magpie/quotas`; upgrade Magpie |
