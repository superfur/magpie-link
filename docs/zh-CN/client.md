# 客户端指南

点击面板「断开连接」或执行 `magpie-link disconnect` 会关闭 SSH 及正在转发的会话。网页面板仍可访问，点击「连接」或执行 `magpie-link reconnect` 即可恢复。如果本地实例已经退出，`reconnect` 会先在后台启动它。每份配置独立记住断开状态，直到你主动重连。

[English](../client.md) · **简体中文**

## 配置位置和凭据

`magpie-link setup` 首次运行时会询问所需信息、测试登录并写好个人配置；还没有配置时，`start`、`ui`、`claude` 和安装脚本也会这样做。不在 `known_hosts` 里的主机，要等你核对过指纹才会接受。之后要修改下面的字段，直接编辑这个文件，再运行 `magpie-link stop` 和 `magpie-link start`。想从头手写配置，可用 `magpie-link init` 创建模板并打印路径。macOS 默认在 `~/Library/Application Support/magpie-link`，Linux 在 `~/.config/magpie-link`（支持 `XDG_CONFIG_HOME`），Windows 在 `%AppData%\magpie-link`。已有文件不会被覆盖。要再开一条隧道，`magpie-link -p work <命令>` 会使用同一目录下的 `work.json`（记得换一个 `local_port`）；`MAGPIE_LINK_CONFIG` 可以指向任意位置的配置文件。

| 字段 | 填写内容 |
|---|---|
| `ssh_address` | 客户端可达的 SSH 主机，形如 `ssh.example.org:22`，或 `~/.ssh/config` 里的 `Host` 别名 |
| `ssh_user` | 该主机使用的账号，SSH 网关场景可包含目标路由。使用别名时可省略 |
| `ssh_host_fingerprint` | 管理员核实过的 ED25519 主机指纹，含 `SHA256:` 前缀。省略时改为按 `~/.ssh/known_hosts` 校验主机 |
| `ssh_auth` | 可选。`password`（默认）、`key` 或 `agent`。见[登录方式](#登录方式) |
| `ssh_identity_file` | 可选，配合 `"ssh_auth": "key"`。要使用的私钥，例如 `~/.ssh/id_ed25519` |
| `ssh_jump` | 可选。依次经过的跳板机。见[跳板机](#跳板机) |
| `local_port` / `remote_port` | 本机应用连接的端口 / 服务器上网关的回环端口 |
| `forwards` | 可选。额外的端口转发，例如 `[{"local_port": 15432, "remote": "127.0.0.1:5432"}]`；`remote` 在 SSH 服务器上解析 |
| `model` / `small_model` | 网关公布的主模型和快速模型 ID，空字符串表示沿用已有环境 |
| `gateway_requires_token` | 网关需要 Bearer token 时填 `true`，并执行 `magpie-link token` |
| `panel_port` | 可选。图形面板端口，省略时为 `local_port + 1` |
| `language` | 可选。`en`（默认）或 `zh`，决定命令行输出和隧道事件的语言 |
| `notifications` | 可选。填 `false` 关闭"隧道长时间中断 / 恢复"的系统通知 |
| `ccgui` | 可选。填 `false` 后不再维护 CC GUI 里的渠道。见[配合 CC GUI 使用](#配合-cc-gui-使用) |

已有配置时，`setup` 交互式录入登录所需的凭据：SSH 密码（每台跳板机各一个）或加密私钥的口令，配置要求时再录入网关 token。它们保存在 macOS 钥匙串、Windows 凭据管理器或 Linux Secret Service，按 SSH 地址、账号和指纹隔离。换电脑需要重新录入。`password` 和 `token` 分别更新对应凭据。Linux 桌面需要已解锁的 Secret Service；没有密码库时见[没有桌面的 Linux](#没有桌面的-linux)。

## 登录方式

| `ssh_auth` | 怎么登录 | `setup` 会问什么 |
|---|---|---|
| `password` | 用保存的密码，也能应答只问一个问题的 keyboard-interactive | 密码 |
| `key` | `ssh_identity_file`；没有则用 `~/.ssh/config` 的 `IdentityFile`；再没有则用 `~/.ssh/id_ed25519`、`id_ecdsa`、`id_rsa` | 口令，仅当私钥加密时 |
| `agent` | 正在运行的 `ssh-agent` 里的密钥：`~/.ssh/config` 的 `IdentityAgent`，否则 `SSH_AUTH_SOCK`，Windows 上否则用 OpenSSH agent 管道 | 不需要 |

`ssh_address` 没有写端口时，会当作 `~/.ssh/config` 里的 `Host` 别名去查，并从那里读取 `HostName`、`Port`、`User`、`IdentityFile`、`IdentityAgent` 和 `ProxyJump`。Magpie Link 配置里写了的值优先于 `~/.ssh/config`。所以如果 `ssh myserver` 已经能登录，SSH 部分这样写就够了：

```json
"ssh_address": "myserver",
"ssh_auth": "agent",
```

没有填 `ssh_host_fingerprint` 时，主机密钥必须已经在 `~/.ssh/known_hosts` 里：先用 `ssh` 连接一次并在那里核实指纹。遇到未知主机或密钥变化，隧道会停下而不是询问。

后台服务只能用到登录会话提供的 agent。macOS 上是这样的；Linux 上请确认用户服务能拿到 `SSH_AUTH_SOCK`，否则改用 `key`。

## 跳板机

`~/.ssh/config` 里的 `ProxyJump` 会自动沿用，包括多级。也可以直接在这里配置：

```json
"ssh_jump": [
  {"address": "bastion.example.org:22", "user": "me", "host_fingerprint": "SHA256:…"}
],
```

每一项的 `address` 同样可以写别名，`host_fingerprint` 同样可以省略。跳板机使用与目标主机相同的 `ssh_auth`；密码登录时 `setup` 会逐台询问。面板会显示路径上的每一跳。

## 图形面板

`magpie-link ui` 会在浏览器打开 `http://127.0.0.1:13426/`。如果隧道还没运行，这个命令会先在后台启动它，终端可以关掉。停止请运行 `magpie-link stop`。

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

额度和用量来自 Magpie 的 `/v1/magpie/quotas` 和 `/v1/magpie/usage` 接口。换成其他网关时，面板仍然显示隧道状态、连接路径和模型列表（`/v1/models`）。语言切换在右上角；明暗主题跟随系统外观。

面板只监听 `127.0.0.1`，拒绝不是以该地址访问的请求，也不会返回密码、token 或指纹。终端里用 `magpie-link status` 能看到同样的信息。

## 托盘图标和系统通知

`magpie-link tray` 为已经在运行的实例在菜单栏或系统托盘显示一个图标：已连接为绿色，连接中或等待重试为黄色，已停止为红色，没有实例在运行为灰色。菜单里可以打开面板和重连，实例没在运行时重连会先启动它。托盘是一个只读取状态的独立小进程，关掉它不会影响隧道。安装脚本会让它随登录启动。

隧道中断超过 20 秒、之后恢复，以及因为登录被拒或主机密钥问题而停止时，隧道进程会发一条系统通知；很快重连成功的短暂中断不打扰。配置 `"notifications": false` 可以关闭。macOS 用 `osascript`，Linux 用 `notify-send`，Windows 用 PowerShell 弹出通知。

macOS 的托盘图标包含在发布包和 Homebrew 构建里；用 `CGO_ENABLED=0` 自行编译的版本没有托盘。

## 安装、升级和卸载

`magpie-link install` 在 Windows、macOS 和 Linux 上做的事相同；一行安装命令和安装包里的 `install` 脚本都只是调用它。它会询问缺少的信息，复制程序，添加 `ml` 和 `ml-reconnect`，设置登录后自动启动，检查连接；没有 Claude Code 时询问是否运行官方安装命令。所有内容只属于当前账号，不需要管理员权限。升级时再运行一次它或一行安装命令即可：配置保留，已打开的 `ml` 会话不受影响。

| 要做的事 | 所有系统 |
|---|---|
| 启动、停止 | `magpie-link start`、`magpie-link stop` |
| 检查 | `magpie-link status` |
| 日志 | `magpie-link logs`，持续查看用 `logs -f` |
| 卸载 | `magpie-link uninstall`，配置和已保存的凭据会保留 |
| 安装但不随登录启动 | `magpie-link install --no-service`，之后由 `ml` 按需启动隧道 |

只有这些细节不同：

| 系统 | 程序位置 | 登录自启动方式 | 日志文件 |
|---|---|---|---|
| Windows | `%LocalAppData%\MagpieLink` | 计划任务 `MagpieLink` 和 `MagpieLinkTray` | `%LocalAppData%\MagpieLink\forward.log` |
| macOS | `~/.local/bin` | LaunchAgent `local.magpie-link` 和 `local.magpie-link.tray` | `~/Library/Logs/MagpieLink/forward.log` |
| Linux | `~/.local/bin` | systemd 用户服务 `magpie-link` | `~/.cache/MagpieLink/forward.log` |

用 Homebrew 安装的，用 `brew services start magpie-link` 代替 `install`，二选一，否则两者会争抢同一个端口。用 `-p 名字` 选择的隧道不会随登录启动，请运行 `magpie-link -p 名字 start`。如果有旧隧道占用同一端口，请先结束它。

### 没有桌面的 Linux

服务器、容器或 SSH 会话里用法相同，从一行安装到 `ml` 都一样。不同之处：

- **面板。** `magpie-link ui` 会在终端里显示状态，并给出 `ssh -L` 命令，让你在自己电脑的浏览器里打开面板。
- **凭据。** 没有 Secret Service 时，`setup` 会询问是否把密码或 token 不加密地保存在 `~/.config/magpie-link/credentials`，仅你的账号可读。使用 `"ssh_auth": "key"` 且私钥没有口令，或使用 `agent` 时，不需要保存密码。
- **退出登录后。** `install` 会为你的账号打开 linger（`loginctl enable-linger`），没有人登录时隧道也会运行。`uninstall` 不会关掉它，因为别的服务可能也在用；需要时运行 `loginctl disable-linger`。
- **没有 systemd。** 不会随登录启动，由 `ml` 和 `magpie-link start` 按需启动隧道。

## 隧道如何保持在线

- 每 15 秒发送一次 SSH 保活，10 秒内没有回应即判定会话失效。
- 中断后 1 秒重连；持续失败时等待时间翻倍，最长 30 秒。
- 重连期间，新请求最多等待 10 秒而不是立刻失败。会话断开时正在进行的请求需要由应用重新发起。
- 有些 SSH 入口会断开几分钟内没有数据的会话。隧道完全空闲满两分钟时，客户端会向网关发一个很小的请求，让会话保持使用状态。
- 登录被拒、主机未知或主机密钥不匹配时停止重试，因为重复尝试无济于事，还可能锁定账号。处理好原因（运行 `magpie-link setup` 或 `password`，检查密钥、`known_hosts`，或修改配置里的指纹后重启），再点 **重连**。

## 从项目启动 Claude Code

电脑上没有 Claude Code 时，`ml` 会显示官方安装命令，你同意后才运行。`magpie-link install` 和 Homebrew 在每个系统上提供同样的两个命令。在项目目录打开一个新终端，也可以使用 VS Code 的集成终端，然后运行：

```sh
ml             # 经隧道启动 Claude Code
ml-reconnect   # 重新建立 SSH 连接
```

macOS 和 Linux 上这两个命令是 `~/.local/bin` 里的小脚本；这个目录不在 `PATH` 里时，`install` 会把它写进 shell 的启动文件（`~/.zshrc`、`~/.bash_profile` 或 `~/.bashrc`，其他情况写 `~/.profile`）。不安装时，`/path/to/magpie-link claude` 与 `ml` 等效。隧道没在运行时，两者都会先启动它；你手动断开的隧道会保持断开，直到运行 `ml-reconnect`。

断线时运行 `ml-reconnect` 发起重连。用 `magpie-link status` 检查连接情况，再运行 `ml` 启动 Claude Code。

`claude` 之后的参数会原样传递，退出码就是 Claude Code 自己的退出码。其他支持 Anthropic 接口的客户端，基础地址填 `http://127.0.0.1:13425`；支持 OpenAI 兼容接口的通常要加 `/v1`。端口按实际的 `local_port` 调整。`magpie-link env` 会把这些打印成环境变量，`eval "$(magpie-link env)"` 即可为当前终端设置好（PowerShell 用 `magpie-link env | Invoke-Expression`）。

## 配合 CC GUI 使用

[CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) 是 Claude Code 的桌面客户端。两个工具都装好后不需要再配置：隧道实例运行期间，会在 CC GUI 的 Claude Code 渠道里加入一个名为 **Magpie Link** 的渠道，在 CC GUI 里聊天就走这条隧道。先装哪个都可以；CC GUI 第一次启动后半分钟内渠道就会出现。CC GUI 当时开着又没显示渠道时，重启一次。

- 只有第一次加入、且 CC GUI 还在用官方配置时才会自动选中这个渠道。你自己选好的渠道不会被替换。
- `local_port`、`model` 和 `small_model` 跟随配置自动更新。你在 CC GUI 里改的名称和其他设置会保留。
- `magpie-link ccgui` 立即加入并选用这个渠道。`magpie-link ccgui remove` 移除它，后台实例不再自动加回。在 CC GUI 里直接删除渠道效果相同。
- 配置里写 `"ccgui": false` 关闭自动维护。
- CC GUI 把渠道密钥明文存在 `~/.ccgui-next/config.json`。不需要 token 的网关只会写入一个占位值。`gateway_requires_token` 为 `true` 时，在你运行 `magpie-link ccgui --with-token` 之前什么都不写；之后 token 会保持同步。
- 用 `-p work` 选择的配置有自己的渠道 **Magpie Link (work)**。

### 图形版安装包

`magpie-link-gui-…` 这个 ZIP 多一个安装脚本：Windows 上是 `install-gui.cmd`，macOS 上是 `install-gui.command`，Linux 上是 `sh install-gui.sh`。`magpie-link install --gui` 效果相同。它先完成普通安装（登录后自动启动隧道、`ml`、`ml-reconnect`），再下载 CC GUI 1.2.7，用程序内置的 SHA-256 校验和核对后为当前用户安装，启动一次，然后运行 `magpie-link ccgui`。已经装有 CC GUI 的电脑保留原有版本。之后 CC GUI 自行更新。

CC GUI 提供 Windows x64、macOS（Apple 芯片和 Intel）和 Linux x86_64（AppImage，放在 `~/.local/bin/cc-gui`）的安装包；其他系统上安装脚本会提示，需要自行安装 CC GUI。它的 Windows 安装包没有代码签名，校验和是唯一的核对手段。macOS 上应用装在 `~/Applications`。

目前只配置 Claude Code。CC GUI 使用便携模式时，把 `MAGPIE_LINK_CCGUI_HOME` 指向它的数据目录。

## 排查问题

| 现象 | 检查什么 |
|---|---|
| 提示监听 `127.0.0.1:13425` 失败 | 已经有实例在运行，直接用 `magpie-link ui` 或 `status`，或用 `magpie-link stop` 结束它；从 0.1 升级后要重新执行安装脚本，让后台服务换成新程序 |
| 面板显示"已停止" | 看红色提示：更新密码、检查密钥或 agent，或核实主机密钥，然后点重连 |
| "known_hosts 里没有这台 SSH 主机" | 先用 `ssh` 连接一次记录主机密钥，或填写 `ssh_host_fingerprint` |
| 后台服务报"没有找到 ssh-agent" | 服务拿不到 `SSH_AUTH_SOCK`；改用 `"ssh_auth": "key"`，或把这个变量提供给用户服务 |
| 隧道已连接但网关检查失败 | SSH 入口的转发权限、网关所在主机和端口、token。见[服务器准备](server.md#4-故障定位) |
| 频繁出现"服务器关闭了连接" | SSH 入口有会话时长或空闲限制，事件列表能看出每次会话持续了多久 |
| 面板里没有额度 | 网关没有提供 `/v1/magpie/quotas`，这个视图是 Magpie 特有的 |
