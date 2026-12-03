# Changelog · 更新日志

## 1.1.2 — 2026-12-03

- `ml` and CC GUI no longer fail with "bin executable does not exist on disk" when Claude Code was installed with bun. That error comes from Claude Code's own self-update, which moves the running program aside and sometimes never writes the new one. Magpie Link now puts the moved-aside copy back before starting Claude Code, and the tunnel instance does the same for CC GUI. For a bun install it also turns that self-update off (`DISABLE_AUTOUPDATER=1`); update with `bun add -g @anthropic-ai/claude-code`.
  用 bun 安装 Claude Code 时，`ml` 和 CC GUI 不再报 "bin executable does not exist on disk"。该错误来自 Claude Code 的自动更新：它把正在运行的程序改名移开，有时却没写入新版本。现在 Magpie Link 启动 Claude Code 前会把移开的副本恢复回去，隧道实例也会为 CC GUI 做同样的检查；对 bun 安装同时关闭这一自动更新（`DISABLE_AUTOUPDATER=1`），更新请运行 `bun add -g @anthropic-ai/claude-code`。

## 1.1.1 — 2026-12-03

- The Windows installer now upgrades while Magpie Link is in use. It stops a tunnel that was started by `ml-reconnect` instead of leaving the old version on the port, and no longer fails with "file in use" when an `ml` session is open.
  Windows 安装程序可以在 Magpie Link 使用中升级：由 `ml-reconnect` 启动的隧道会被停止，不再让旧版本继续占用端口；有 `ml` 会话开着时也不再因"文件被占用"而失败。

## 1.1.0 — 2026-12-03

- Releases now come in two editions of the same program. `magpie-link-cli-…` sets up the tunnel and the terminal commands. `magpie-link-gui-…` adds `install-gui`, which also installs CC GUI 1.2.7 (checked against a pinned SHA-256) and connects it to the tunnel.
  发布包分为同一程序的两种版本。`magpie-link-cli-…` 安装隧道和终端命令。`magpie-link-gui-…` 多一个 `install-gui`，会一并安装 CC GUI 1.2.7（按固定的 SHA-256 校验）并接到隧道上。
- `ml` and `ml-reconnect` now exist on macOS and Linux as well, installed by `install.sh` and by Homebrew, so the same two commands start Claude Code and restore the tunnel on every system.
  macOS 和 Linux 上也有了 `ml` 和 `ml-reconnect`，由 `install.sh` 和 Homebrew 安装；三个系统用同样的两个命令启动 Claude Code 和恢复隧道。
- The notes of a GitHub Release are now the matching section of this changelog, and a tag without such a section is not packaged.
  GitHub Release 的说明改为取自本文件中对应版本的章节；没有对应章节的标签不会打包。
- With [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) installed, the tunnel instance adds and maintains a **Magpie Link** channel for Claude Code there, so chatting in CC GUI goes through the tunnel without any setup. `magpie-link ccgui` and `ccgui remove` do it by hand; `"ccgui": false` turns it off.
  装有 [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) 时，隧道实例会在其中加入并维护 Claude Code 的 **Magpie Link** 渠道，无需配置即可在 CC GUI 里经隧道聊天。`magpie-link ccgui` 和 `ccgui remove` 可手动操作；配置 `"ccgui": false` 关闭。

## 1.0.2 — 2026-12-02

- `magpie-link reconnect` now starts a local instance in the background when the previous instance is gone.
  本地实例已退出时，`magpie-link reconnect` 会启动后台实例并重新建立 SSH 连接。
- The Windows installer adds `ml` to start Claude Code and `ml-reconnect` to restore SSH, including from VS Code's PowerShell terminal.
  Windows 安装程序添加 `ml` 和 `ml-reconnect`，可在 VS Code 的 PowerShell 终端启动 Claude Code 或恢复 SSH 连接。

## 1.0.1 — 2026-12-02

- Disconnect SSH from the panel or with `magpie-link disconnect`. The local panel stays available. Reconnect explicitly to resume, including after restarting the app.
- 网页面板和命令行均支持主动断开。断开后面板仍可访问，重启后也保持断开，点击「连接」即可恢复。

## 1.0.0 — 2026-11-28

Existing configurations keep working unchanged. · 现有配置无需修改即可继续使用。

### Added · 新增

- Log in with a private key (`"ssh_auth": "key"`, optional `ssh_identity_file`; an encrypted key's passphrase goes to the system keychain) or with `ssh-agent` (`"ssh_auth": "agent"`), next to the password login.
  除密码外，支持私钥登录（`"ssh_auth": "key"`，可选 `ssh_identity_file`；加密私钥的口令存入系统密码库）和 `ssh-agent` 登录（`"ssh_auth": "agent"`）。
- `ssh_address` may be a `Host` alias from `~/.ssh/config`; `HostName`, `Port`, `User`, `IdentityFile`, `IdentityAgent` and `ProxyJump` are read from there.
  `ssh_address` 可以写 `~/.ssh/config` 里的 `Host` 别名，并从那里读取 `HostName`、`Port`、`User`、`IdentityFile`、`IdentityAgent` 和 `ProxyJump`。
- `ssh_host_fingerprint` is optional: without it the host key is checked against `known_hosts`. An unknown host stops the tunnel instead of being trusted.
  `ssh_host_fingerprint` 改为可选：省略时按 `known_hosts` 校验主机密钥。未知主机会让隧道停下，而不是直接信任。
- Jump hosts: `ProxyJump` chains from `~/.ssh/config`, or `ssh_jump` in the configuration. The panel shows every hop.
  跳板机：沿用 `~/.ssh/config` 的 `ProxyJump`（含多级），或在配置里写 `ssh_jump`。面板显示每一跳。
- `forwards` adds extra port forwards next to the gateway; `-p NAME` selects another configuration file for a second tunnel.
  `forwards` 在网关之外增加额外的端口转发；`-p 名字` 选用另一份配置文件来开第二条隧道。
- `magpie-link tray`: a tray icon with the tunnel state, "Open panel" and "Reconnect". The install scripts start it at login.
  `magpie-link tray`：显示隧道状态的托盘图标，带"打开面板"和"重连"。安装脚本会让它随登录启动。
- System notifications when the tunnel stays down for more than 20 seconds, comes back, or stops; `"notifications": false` turns them off.
  隧道中断超过 20 秒、恢复或停止时发系统通知；`"notifications": false` 可关闭。
- `magpie-link env` prints the environment variables for Anthropic- and OpenAI-compatible tools.
  `magpie-link env` 打印供 Anthropic / OpenAI 兼容工具使用的环境变量。
- Homebrew formula in this repository: `brew tap superfur/magpie-link https://github.com/superfur/magpie-link && brew install magpie-link`.
  本仓库内提供 Homebrew 配方：`brew tap superfur/magpie-link https://github.com/superfur/magpie-link && brew install magpie-link`。

### Changed · 变化

- The tool is described and worded for any Anthropic- or OpenAI-compatible gateway; quota and usage remain an extra for Magpie. The gateway token is sent as both `Authorization: Bearer` and `x-api-key`.
  文案和文档改为面向任何 Anthropic / OpenAI 兼容网关，额度和用量仍是 Magpie 的附加视图。网关 token 同时以 `Authorization: Bearer` 和 `x-api-key` 发送。
- Password login also answers a single keyboard-interactive prompt.
  密码登录也能应答只问一个问题的 keyboard-interactive。
- macOS release binaries are built with cgo (needed for the tray icon) and require macOS 13 or later.
  macOS 发布包改用 cgo 构建（托盘图标需要），要求 macOS 13 及以上。

## 0.2.2 — 2026-11-28

### Fixed · 修复

- When the SSH entry cannot reach the remote Magpie it may close the whole session instead of refusing the request, which looked like an unexplained drop every two minutes on an idle tunnel. The interruption now says that no request was answered by the remote Magpie, and the idle check logs when the gateway stops and resumes answering.
  SSH 入口连不上远端 Magpie 时，可能直接断开整条会话而不是拒绝请求，空闲隧道上表现为每两分钟一次原因不明的中断。现在中断原因会指出"没有请求得到远端 Magpie 的应答"，空闲探测也会在网关停止应答和恢复应答时各记一条事件。
- A session that stays connected but no longer opens channels is replaced after three timeouts in a row instead of hanging until the server closes it.
  会话还连着却开不了通道时，连续三次超时后自动更换会话，不再一直挂到服务器断开。
- The Reconnect button no longer waits behind a gateway request that is stuck on the dead session, and a failed gateway reading is not cached, so the panel shows fresh data right after a reconnect.
  「重连」按钮不再被卡在失效会话上的网关请求挡住；读取网关失败的结果不再缓存，重连后面板立刻显示新数据。
- The panel only redraws what changed: selected text, scroll positions and the "Copied" hint survive the two-second refresh. It no longer flashes "Panel offline" while loading, and Reconnect stays busy until a new SSH session is actually up.
  面板只重绘有变化的部分：选中的文字、滚动位置和"已复制"提示不会被每两秒一次的刷新冲掉；加载时不再闪现"面板离线"；「重连」会保持忙碌状态直到新的 SSH 会话真正建立。

## 0.2.1 — 2026-11-27

### Fixed · 修复

- `magpie-link ui` run right after the install script could start a second, foreground tunnel that took the port from the background service. `ui` now waits for the instance that already holds the port, and the install scripts return only once the service answers.
  安装脚本刚结束就运行 `magpie-link ui`，可能另起一个前台隧道并抢走后台服务的端口。现在 `ui` 会等待已占用端口的实例，安装脚本也会等服务就绪后再返回。

## 0.2.0 — 2026-11-27

### Added · 新增

- A local panel in the browser (`magpie-link ui`): tunnel state, remaining quota per window with reset time, 30-day usage, recent requests, models, tunnel events, and a Reconnect button. English and Chinese, light and dark.
  浏览器里的本地图形面板（`magpie-link ui`）：隧道状态、各额度窗口的剩余量与重置时间、近 30 天用量、最近请求、模型、隧道事件，以及重连按钮。支持中英文和明暗主题。
- `reconnect` and `version` commands; `status` now also prints the tunnel state and the remaining quota.
  新增 `reconnect`、`version` 命令；`status` 现在还会输出隧道状态和剩余额度。
- English output by default, Chinese with `"language": "zh"` or `MAGPIE_LINK_LANG=zh`. New optional configuration fields `language` and `panel_port`; `MAGPIE_LINK_CONFIG` selects another configuration file.
  默认输出英文，`"language": "zh"` 或 `MAGPIE_LINK_LANG=zh` 切换中文。新增可选配置项 `language`、`panel_port`；`MAGPIE_LINK_CONFIG` 可指定其他配置文件。
- Documentation in English and Chinese with a workflow diagram and panel screenshots; issue and pull request templates.
  中英文文档、使用流程图和面板截图；Issue 与 PR 模板。

- The project is now released under the MIT License.
  项目以 MIT 许可证发布。

### Changed · 变化

- Every interruption is logged with its reason (server closed the session, keepalive timeout, …).
  每次中断都会记录原因（服务器关闭会话、保活超时等）。
- An idle tunnel sends a small request every two minutes, so SSH entries that drop quiet sessions no longer cause a reconnect every few minutes.
  隧道空闲时每两分钟发一个小请求，不再被"空闲即断开"的 SSH 入口每隔几分钟踢掉一次。
- While reconnecting, new requests wait up to 10 seconds instead of failing immediately.
  重连期间新请求最多等待 10 秒，而不是立刻失败。
- A rejected password or a fingerprint mismatch pauses the tunnel instead of ending the process; fix it and press Reconnect.
  密码被拒或指纹不匹配时隧道暂停而不是退出进程，处理后点重连即可。
- The background service restarts after a crash (launchd `KeepAlive`, systemd `Restart=on-failure`) and shuts down cleanly on SIGTERM.
  后台服务崩溃后自动拉起（launchd `KeepAlive`、systemd `Restart=on-failure`），收到 SIGTERM 时正常收尾。
- `magpie-link claude` returns Claude Code's own exit code and leaves Ctrl-C to it.
  `magpie-link claude` 原样返回 Claude Code 的退出码，并把 Ctrl-C 交给它处理。

### Upgrading · 升级

Run the install script of the new package again so the background service uses the new program. Existing configuration files keep working unchanged.
用新版安装包重新执行安装脚本，让后台服务换成新程序。已有配置文件无需修改。

## 0.1.0

First release: cross-platform SSH forwarding with host key pinning, keychain-stored credentials and automatic reconnect.
首个版本：跨平台 SSH 转发，固定主机指纹，凭据存入系统密码库，自动重连。
