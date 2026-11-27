# 客户端指南

[English](../client.md) · **简体中文**

## 配置位置和凭据

`magpie-link init` 会打印个人配置的路径，并在首次运行时创建模板。macOS 默认在 `~/Library/Application Support/magpie-link`，Linux 在 `~/.config/magpie-link`（支持 `XDG_CONFIG_HOME`），Windows 在 `%AppData%\magpie-link`。已有文件不会被覆盖。设置 `MAGPIE_LINK_CONFIG` 可以改用别处的配置文件，比如再开一条隧道。

| 字段 | 填写内容 |
|---|---|
| `ssh_address` | 客户端可达的 SSH 入口，形如 `ssh.example.org:22` |
| `ssh_user` | 入口使用的账号，网关场景可包含目标路由 |
| `ssh_host_fingerprint` | 管理员核实过的 ED25519 主机指纹，含 `SHA256:` 前缀 |
| `local_port` / `remote_port` | 本机应用连接的端口 / 服务器上 Magpie 的回环端口 |
| `model` / `small_model` | 网关公布的主模型和快速模型 ID，空字符串表示沿用已有环境 |
| `gateway_requires_token` | 网关需要 Bearer token 时填 `true`，并执行 `magpie-link token` |
| `panel_port` | 可选。图形面板端口，省略时为 `local_port + 1` |
| `language` | 可选。`en`（默认）或 `zh`，决定命令行输出和隧道事件的语言 |

`setup` 交互式录入 SSH 密码，配置要求时再录入网关 token。两者保存在 macOS 钥匙串、Windows 凭据管理器或 Linux Secret Service，按 SSH 地址、账号和指纹隔离。换电脑需要重新录入。`password` 和 `token` 分别更新对应凭据。Linux 桌面需要已解锁的 Secret Service；密码库不可用时，前台 `run` 可以把 SSH 密码留在内存里直到退出。

## 图形面板

`magpie-link ui` 会在浏览器打开 `http://127.0.0.1:13426/`。如果隧道还没运行，这个命令会先在前台启动它。

![图形面板](../images/panel.zh-CN.png)

| 区域 | 内容 |
|---|---|
| 连接状态 | SSH 会话状态、从本机到网关的路径、网关延迟、进行中的请求、流量，以及会话重建的次数 |
| 重连 | 立即建立新的 SSH 会话。密码被拒或指纹不匹配时隧道会暂停，处理好原因后点这个按钮 |
| 剩余额度 | 网关上报的每个额度窗口：剩余百分比、已用百分比和重置时间。低于 30% 进度条变黄，低于 10% 变红 |
| 用量 | 近 30 天的请求数、估算费用和 token，以及每天的费用 |
| 最近请求 | 网关最近处理的请求 |
| 开始使用 | 可一键复制的接口地址和命令；网关提供的模型，配置中使用的会高亮 |
| 隧道事件 | 最近 200 条连接事件，每次中断都带原因 |

额度和用量来自 Magpie 的 `/v1/magpie/quotas` 和 `/v1/magpie/usage` 接口。网关没有这些接口时，面板仍然显示隧道状态和模型列表。语言切换在右上角；明暗主题跟随系统外观。

面板只监听 `127.0.0.1`，拒绝不是以该地址访问的请求，也不会返回密码、token 或指纹。终端里用 `magpie-link status` 能看到同样的信息，`magpie-link reconnect` 等同于点击重连按钮。

## 安装后台服务

先完成 `init` 和配置，并结束前台实例或占用同一端口的旧隧道。macOS / Linux 在解压目录运行 `sh install.sh`，Windows 双击 `install.cmd`。之后隧道会在登录后自动启动，崩溃时自动拉起。

| 系统 | 检查或重启 | 日志与卸载 |
|---|---|---|
| macOS | `launchctl kickstart -k gui/$(id -u)/local.magpie-link` | 日志在 `~/Library/Logs/magpie-link.log`。卸载：先执行 `launchctl bootout gui/$(id -u)/local.magpie-link`，再删除 `~/Library/LaunchAgents/local.magpie-link.plist` 和 `~/.local/bin/magpie-link` |
| Linux | `systemctl --user restart magpie-link` | `journalctl --user -u magpie-link`。卸载：先 `systemctl --user disable --now magpie-link`，删除用户服务目录里的 `magpie-link.service` 和 `~/.local/bin/magpie-link`，再执行 `systemctl --user daemon-reload` |
| Windows | 在任务计划程序运行 `MagpieLink` | 日志在 `%LocalAppData%\MagpieLink\forward.log`。卸载：结束并删除该计划任务，再删除 `%LocalAppData%\MagpieLink` 中的程序 |

升级时用新版安装包重新执行安装脚本。个人配置单独保存，不受影响。Windows 如果提示文件正在使用，请在任务计划程序结束该任务后重试。

## 隧道如何保持在线

- 每 15 秒发送一次 SSH 保活，10 秒内没有回应即判定会话失效。
- 中断后 1 秒重连；持续失败时等待时间翻倍，最长 30 秒。
- 重连期间，新请求最多等待 10 秒而不是立刻失败。会话断开时正在进行的请求需要由应用重新发起。
- 有些 SSH 入口会断开几分钟内没有数据的会话。隧道完全空闲满两分钟时，客户端会向网关发一个很小的请求，让会话保持使用状态。
- 密码被拒或指纹不匹配时停止重试，因为重复尝试无济于事，还可能锁定账号。处理好原因（运行 `magpie-link password`，或修改配置里的指纹后重启），再点 **重连**。

## 从项目启动 Claude Code

本机先安装 Claude Code，确保终端能运行 `claude`。在项目目录运行：

```sh
~/.local/bin/magpie-link claude
```

Windows PowerShell：

```powershell
& "$env:LOCALAPPDATA\MagpieLink\magpie-link.exe" claude
```

`claude` 之后的参数会原样传递，退出码就是 Claude Code 自己的退出码。其他支持 Anthropic 接口的客户端，基础地址填 `http://127.0.0.1:13425`；支持 OpenAI 兼容接口的通常要加 `/v1`。端口按实际的 `local_port` 调整。

## 排查问题

| 现象 | 检查什么 |
|---|---|
| 提示监听 `127.0.0.1:13425` 失败 | 已经有实例在运行，直接用 `magpie-link ui` 或 `status`；从 0.1 升级后要重新执行安装脚本，让后台服务换成新程序 |
| 面板显示"已停止" | 看红色提示：更新密码或核实指纹，然后点重连 |
| 隧道已连接但网关检查失败 | SSH 入口的转发权限、Magpie 所在主机和端口、token。见[服务器准备](server.md#4-故障定位) |
| 频繁出现"服务器关闭了连接" | SSH 入口有会话时长或空闲限制，事件列表能看出每次会话持续了多久 |
| 面板里没有额度 | 网关没有提供 `/v1/magpie/quotas`，请升级 Magpie |
