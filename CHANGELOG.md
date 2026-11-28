# Changelog · 更新日志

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
