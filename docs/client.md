# Client guide

Use `magpie-link disconnect` or **Disconnect** in the panel to close SSH and all forwarded sessions. The local panel stays available. Use **Connect** or `magpie-link reconnect` to resume. If the local instance has exited, `reconnect` starts it in the background first. Manual disconnect persists per profile until you explicitly reconnect.

**English** · [简体中文](zh-CN/client.md)

## Configuration and credentials

`magpie-link setup` asks for everything on first run, tests the login and writes your personal configuration; `start`, `ui`, `claude` and the install scripts do the same when there is no configuration yet. A host that is not in `known_hosts` is only accepted after you compare its fingerprint. Change the fields below by editing the file, then run `magpie-link stop` and `magpie-link start`. To write the file by hand from the beginning, `magpie-link init` creates a template and prints its path. The default location is `~/Library/Application Support/magpie-link` on macOS, `~/.config/magpie-link` on Linux (`XDG_CONFIG_HOME` is honoured) and `%AppData%\magpie-link` on Windows. An existing file is never overwritten. For a second tunnel, `magpie-link -p work <command>` uses `work.json` in the same folder (give it its own `local_port`), and `MAGPIE_LINK_CONFIG` points at a file anywhere else.

| Field | What to enter |
|---|---|
| `ssh_address` | The SSH host the client can reach, as `ssh.example.org:22`, or a `Host` alias from `~/.ssh/config` |
| `ssh_user` | The account at that host; with an SSH gateway it may include the routing target. Optional with an alias |
| `ssh_host_fingerprint` | The ED25519 host fingerprint your administrator verified, including the `SHA256:` prefix. Leave it out to check the host against `~/.ssh/known_hosts` instead |
| `ssh_auth` | Optional. `password` (default), `key` or `agent`. See [Logging in](#logging-in) |
| `ssh_identity_file` | Optional, with `"ssh_auth": "key"`. The private key to use, such as `~/.ssh/id_ed25519` |
| `ssh_jump` | Optional. Jump hosts to pass through, in order. See [Jump hosts](#jump-hosts) |
| `local_port` / `remote_port` | The port your apps connect to / the loopback port of the gateway on the server |
| `forwards` | Optional. Extra port forwards, such as `[{"local_port": 15432, "remote": "127.0.0.1:5432"}]`; `remote` is resolved on the SSH server |
| `model` / `small_model` | The main and the fast model ID published by the gateway; an empty string keeps your environment as it is |
| `gateway_requires_token` | `true` when the gateway wants a Bearer token; then run `magpie-link token` |
| `panel_port` | Optional. Port of the panel, `local_port + 1` when omitted |
| `language` | Optional. `en` (default) or `zh` for command-line output and tunnel events |
| `notifications` | Optional. `false` turns off the system notifications about a tunnel that stays down or comes back |
| `ccgui` | Optional. `false` stops Magpie Link from maintaining its channel in CC GUI. See [Using CC GUI](#using-cc-gui) |

With an existing configuration, `setup` asks for what the login needs: the SSH password (one per jump host as well) or the passphrase of an encrypted key, and the gateway token when the configuration requires it. They are stored in the macOS Keychain, the Windows Credential Manager or the Linux Secret Service, scoped by SSH address, account and fingerprint. A new computer needs them entered again. `password` and `token` replace one credential each. On a Linux desktop the Secret Service must be unlocked. Where there is no keychain, see [Linux without a desktop](#linux-without-a-desktop).

## Logging in

| `ssh_auth` | How it logs in | What `setup` asks for |
|---|---|---|
| `password` | The stored password, also answering a single keyboard-interactive prompt | The password |
| `key` | `ssh_identity_file`, else the `IdentityFile` lines of `~/.ssh/config`, else `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa` | The passphrase, only if the key is encrypted |
| `agent` | The keys in your running `ssh-agent`: `IdentityAgent` from `~/.ssh/config`, else `SSH_AUTH_SOCK`, else the OpenSSH agent pipe on Windows | Nothing |

When `ssh_address` has no port, it is looked up as a `Host` alias in `~/.ssh/config`, and `HostName`, `Port`, `User`, `IdentityFile`, `IdentityAgent` and `ProxyJump` are taken from there. A value in the Magpie Link configuration wins over the one from `~/.ssh/config`. So if `ssh myserver` already works, this is a complete SSH part:

```json
"ssh_address": "myserver",
"ssh_auth": "agent",
```

Without `ssh_host_fingerprint` the host key must already be in `~/.ssh/known_hosts`: connect once with `ssh` and confirm the fingerprint there. An unknown host or a changed key stops the tunnel instead of asking.

A background service only sees an agent that the login session provides. That is the case on macOS; on Linux, make sure `SSH_AUTH_SOCK` is set for user services, or use `key`.

## Jump hosts

`ProxyJump` from `~/.ssh/config` is followed automatically, including chains. To configure jump hosts here instead:

```json
"ssh_jump": [
  {"address": "bastion.example.org:22", "user": "me", "host_fingerprint": "SHA256:…"}
],
```

Each entry accepts an alias as `address` and may omit `host_fingerprint`, exactly like the target. Jump hosts log in with the same `ssh_auth` as the target; with passwords, `setup` asks for one per host. The panel shows every hop of the path.

## The panel

`magpie-link ui` opens `http://127.0.0.1:13426/` in your browser. If the tunnel is not running yet, the command starts it in the background first; the terminal can be closed. `magpie-link stop` ends it.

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

Quota and usage come from Magpie's `/v1/magpie/quotas` and `/v1/magpie/usage` endpoints. With any other gateway the panel still shows the tunnel, the path and the model list (`/v1/models`). The language switch is in the top right corner; the panel follows your system's light or dark appearance.

The panel listens only on `127.0.0.1`, rejects requests that do not address it by that name, and never returns the password, the token or the fingerprint. The same information is available in a terminal with `magpie-link status`.

## Tray icon and notifications

`magpie-link tray` shows an icon in the menu bar or system tray for the instance that is already running: green when connected, amber while connecting or retrying, red when stopped, grey when nothing is running. Its menu opens the panel and reconnects, starting the instance if it is not running. The tray is a separate small process that only reads the state, so closing it never touches the tunnel. The install scripts start it at login.

When the tunnel has been down for more than 20 seconds, when it comes back after that, and when it stops because of a rejected login or host key, the tunnel process sends a system notification. Short reconnects stay silent. Set `"notifications": false` to turn this off. Notifications use `osascript` on macOS, `notify-send` on Linux and a PowerShell toast on Windows.

The macOS tray icon is part of the release archives and of the Homebrew build; a binary built with `CGO_ENABLED=0` has none.

## Installing, upgrading and removing

`magpie-link install` does the same on Windows, macOS and Linux; the one-line installers and the `install` scripts in the packages only call it. It asks for whatever is missing, copies the program, adds `ml` and `ml-reconnect`, makes the tunnel start at login, checks the connection and, if Claude Code is missing, offers to run its official installer. Everything belongs to your account; no administrator rights are needed. Run it again, or run the one-line installer again, to upgrade: the configuration is kept, and open `ml` sessions continue.

| Task | On every system |
|---|---|
| Start, stop | `magpie-link start`, `magpie-link stop` |
| Check | `magpie-link status` |
| Log | `magpie-link logs`, or `logs -f` to follow it |
| Remove | `magpie-link uninstall`. The configuration and the stored credentials stay |
| Install without starting at login | `magpie-link install --no-service`; `ml` then starts the tunnel when needed |

Only these details differ:

| System | Program | Starts at login through | Log file |
|---|---|---|---|
| Windows | `%LocalAppData%\MagpieLink` | Scheduled tasks `MagpieLink` and `MagpieLinkTray` | `%LocalAppData%\MagpieLink\forward.log` |
| macOS | `~/.local/bin` | LaunchAgents `local.magpie-link` and `local.magpie-link.tray` | `~/Library/Logs/MagpieLink/forward.log` |
| Linux | `~/.local/bin` | systemd user service `magpie-link` | `~/.cache/MagpieLink/forward.log` |

With Homebrew, use `brew services start magpie-link` instead of `install`, not both, because they would compete for the same port. A tunnel selected with `-p NAME` is not started at login; run `magpie-link -p NAME start`. If an older tunnel uses the same port, stop it first.

### Linux without a desktop

A server, a container or an SSH session works the same way, from the one-line installer to `ml`. The differences:

- **Panel.** `magpie-link ui` prints the state in the terminal, and the `ssh -L` command that lets you open the panel in the browser of your own computer.
- **Credentials.** Without a Secret Service, `setup` asks whether it may keep the password or token unencrypted in `~/.config/magpie-link/credentials`, readable only by your account. With `"ssh_auth": "key"` and an unencrypted key, or with `agent`, no password has to be stored.
- **After logging out.** `install` turns on lingering for your account (`loginctl enable-linger`), so the tunnel also runs while nobody is logged in. `uninstall` leaves that setting on, because other services may use it; `loginctl disable-linger` turns it off.
- **Without systemd.** Nothing starts at login; `ml` and `magpie-link start` start the tunnel when needed.

## How the tunnel stays up

- Every 15 seconds the client sends an SSH keepalive; no reply within 10 seconds counts as a dead session.
- After an interruption it reconnects after 1 second, doubling the wait up to 30 seconds while attempts keep failing.
- While it reconnects, new requests wait up to 10 seconds instead of failing at once. Requests that were in flight when the session died must be sent again by the application.
- Some SSH entries close sessions that carried no data for a few minutes. When the tunnel was completely idle for two minutes, the client sends one small request to the gateway to keep the session in use.
- A rejected login, an unknown host or a host key mismatch stops the retries, because repeating them cannot help and may lock the account. Fix the cause (`magpie-link setup` or `password`, the key, `known_hosts`, or the fingerprint in the configuration followed by a restart), then press **Reconnect**.

## Starting Claude Code from a project

When Claude Code is missing, `ml` shows the official install command and runs it if you agree. `magpie-link install` and Homebrew provide the same two commands on every system. Open a new terminal in your project, including the integrated terminal in VS Code, and run:

```sh
ml             # start Claude Code through the tunnel
ml-reconnect   # open a fresh SSH session
```

On macOS and Linux the commands are small scripts in `~/.local/bin`; when that folder is not on your `PATH`, `install` adds it to your shell's startup file (`~/.zshrc`, `~/.bash_profile` or `~/.bashrc`, otherwise `~/.profile`). Without installing, `/path/to/magpie-link claude` does the same as `ml`. Both start the tunnel first when it is not running; a tunnel you disconnected by hand stays disconnected until `ml-reconnect`.

`ml-reconnect` requests a fresh SSH session. When the panel is already running, check the connection with `magpie-link status`, then use `ml` to start Claude Code.

Arguments after `claude` are passed on, and the exit code is Claude Code's own. Other clients that speak the Anthropic API use the base URL `http://127.0.0.1:13425`; clients that speak the OpenAI-compatible API usually need `/v1` appended. Adjust the port to your `local_port`. `magpie-link env` prints these as environment variables, so `eval "$(magpie-link env)"` prepares the current shell (`magpie-link env | Invoke-Expression` in PowerShell).

## Using CC GUI

[CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) is a desktop app for Claude Code. With both tools installed there is nothing to configure: while the tunnel instance runs, it adds a channel named **Magpie Link** to CC GUI's Claude Code channels, and you chat in CC GUI through the tunnel. The order of installation does not matter; the channel appears within half a minute of CC GUI's first start. Restart CC GUI if it was open and does not show the channel.

- The channel is selected automatically only when it is first added and CC GUI still uses its official configuration. A channel you picked yourself is never replaced.
- `local_port`, `model` and `small_model` are kept in sync with your configuration. A name or other settings you change inside CC GUI are kept.
- `magpie-link ccgui` adds the channel now and selects it. `magpie-link ccgui remove` takes it out, and the background instance does not add it again. Deleting the channel inside CC GUI has the same effect.
- `"ccgui": false` in the configuration turns the automatic part off.
- CC GUI keeps channel keys as plain text in `~/.ccgui-next/config.json`. A gateway without a token only gets a placeholder there. When `gateway_requires_token` is `true`, nothing is written until you run `magpie-link ccgui --with-token`; from then on the token is kept up to date.
- A profile selected with `-p work` gets its own channel, **Magpie Link (work)**.

### The GUI package

The `magpie-link-gui-…` ZIP has one more installer: `install-gui.cmd` on Windows, `install-gui.command` on macOS, `sh install-gui.sh` on Linux. `magpie-link install --gui` is the same. It runs the normal installation (tunnel at login, `ml`, `ml-reconnect`), then downloads CC GUI 1.2.7, checks the download against a built-in SHA-256 checksum, installs it for your account, starts it once and runs `magpie-link ccgui`. A computer that already has CC GUI keeps its version. CC GUI updates itself afterwards.

CC GUI offers packages for Windows x64, macOS (Apple silicon and Intel) and Linux x86_64 (AppImage, placed at `~/.local/bin/cc-gui`); on other systems the installer says so and you install CC GUI yourself. Its Windows installer is not code-signed, so the checksum is the only verification. On macOS the app goes to `~/Applications`.

Only Claude Code is set up. For CC GUI's portable mode, point `MAGPIE_LINK_CCGUI_HOME` at its data folder.

## Troubleshooting

| Symptom | What to check |
|---|---|
| `cannot listen on 127.0.0.1:13425` | Another instance already runs. Use `magpie-link ui` or `status`, or end it with `magpie-link stop`; after upgrading from 0.1 run the install script again so the service uses the new program |
| The panel says "Stopped" | Read the red message: update the password, check the key or the agent, or verify the host key, then press Reconnect |
| "the SSH host is not in known_hosts" | Connect once with `ssh` to record the host key, or set `ssh_host_fingerprint` |
| "no ssh-agent found" in the background service | The service does not see `SSH_AUTH_SOCK`; use `"ssh_auth": "key"` or export the variable to user services |
| The tunnel is connected but the gateway check fails | Forwarding permission at the SSH entry, the host and port the gateway listens on, and the token. See [Server setup](server.md#4-troubleshooting) |
| Frequent "the server closed the connection" events | The SSH entry enforces a session or idle limit. The event log shows how long each session lasted |
| No quota in the panel | The gateway does not expose `/v1/magpie/quotas`; that view is specific to Magpie |
