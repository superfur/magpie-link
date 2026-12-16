# Magpie Link

[English](README.md) · **简体中文**

[![Test and package](https://github.com/superfur/magpie-link/actions/workflows/build.yml/badge.svg)](https://github.com/superfur/magpie-link/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/superfur/magpie-link)](https://github.com/superfur/magpie-link/releases/latest)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-informational)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

通过一条 SSH 隧道，在任何电脑上使用运行在你自己服务器上的大模型网关。网关可以是任何在服务器回环地址上提供 Anthropic 或 OpenAI 接口的服务；如果是 [Magpie](docs/zh-CN/server.md)，面板还会显示额度和用量。Magpie Link 负责保持隧道、断线自动重连，并自带本地图形面板和托盘图标。macOS、Linux、Windows 都是单个可执行文件，只监听本机 IPv4 回环地址。

![Magpie Link 的工作方式](docs/images/workflow.zh-CN.png)

## 能做什么

- **每台电脑一条隧道。** 所有项目、所有兼容 Anthropic 或 OpenAI 接口的客户端共用 `http://127.0.0.1:13425`。
- **浏览器里的图形面板。** `magpie-link ui` 显示隧道状态、每个额度窗口的剩余量和重置时间、近 30 天用量、最近请求、模型列表和隧道事件。支持中英文和明暗主题。
- **保持在线。** SSH 保活、带退避的自动重连、针对"空闲就断开"的 SSH 入口的空闲探测，每次中断都记录原因。托盘图标显示当前状态，隧道长时间中断或恢复时发系统通知。
- **沿用你已有的登录方式。** 密码、私钥或 `ssh-agent`；读取 `~/.ssh/config` 里的主机别名、密钥和 `ProxyJump`；支持跳板机；网关之外还能加额外的端口转发。
- **妥善保管凭据。** 密码、密钥口令和网关 token 保存在系统密码库；系统没有密码库时，经你同意才存入仅本账号可读的文件；主机密钥固定为你核实过的指纹，或按 `known_hosts` 校验。

![图形面板](docs/images/panel.zh-CN.png)

## 快速开始

1. 在服务器启动网关，确认它的模型列表在回环地址上可用。见[服务器准备](docs/zh-CN/server.md)。
2. 用一行命令安装，各系统体验相同，有没有桌面都可以：

   ```sh
   # macOS 和 Linux
   curl -fsSL https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.sh | sh
   ```

   ```powershell
   # Windows，在 PowerShell 里
   irm https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.ps1 | iex
   ```

   它会下载最新版本，按 `SHA256SUMS` 校验，然后运行 `magpie-link install`。第一次运行时会询问 SSH 服务器（`user@host:port`、`~/.ssh/config` 里的别名，或你平时用的整条 `ssh` 命令）、登录方式，并让你核对主机指纹；然后实际登录一次，让你选模型，自动写好配置。电脑上没有 Claude Code 时，会询问是否运行官方安装命令。

3. 在项目目录打开一个新终端，通过隧道启动 Claude Code：

   ```sh
   ml
   ```

隧道在后台运行，每次登录系统自动启动，不需要一直开着终端。升级时再运行一次同样的命令，卸载用 `magpie-link uninstall`。Magpie Link 本身只有一个文件，不需要 Go、Node.js、Python，也不需要 `ssh` 程序。

**其他安装方式**

- **下载安装包。** 在 [Releases](https://github.com/superfur/magpie-link/releases/latest) 下载对应系统的 ZIP（Intel / AMD 选 `amd64`，Apple 芯片和 ARM 选 `arm64`）并解压，Windows 双击 `install.cmd`，macOS 双击 `install.command`，或运行 `sh install.sh`。macOS 版没有 Apple 签名：双击被拦下时，到"系统设置 → 隐私与安全性"里允许，或改用上面的一行命令，它不受影响。
- **带桌面客户端。** `magpie-link-gui-…` 这个 ZIP 多一个 `install-gui`，会一并安装 [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) 并接到隧道上。`magpie-link install --gui` 效果相同。
- **Homebrew。** 运行 `brew tap superfur/magpie-link https://github.com/superfur/magpie-link && brew install magpie-link`，再运行 `magpie-link setup` 和 `brew services start magpie-link`。

详见[客户端指南](docs/zh-CN/client.md)。

## 命令

| 命令 | 作用 |
|---|---|
| `install` / `uninstall` | 为当前用户装好一切，也用于升级 / 卸载并保留配置。`--gui` 同时安装 CC GUI，`--no-service` 不设登录自启动 |
| `setup` | 首次运行：询问服务器信息、测试登录并写好配置。之后：补录缺少的凭据 |
| `start` / `stop` | 在后台启动隧道 / 停止隧道 |
| `ui` | 在浏览器打开面板；隧道没运行时先在后台启动。不带命令运行时也是这个效果 |
| `tray` | 为正在运行的实例显示托盘图标：状态、打开面板、重连 |
| `status` | 输出隧道状态、网关检查结果和剩余额度 |
| `logs [-f]` | 打印日志末尾；`-f` 持续输出 |
| `reconnect` | 立即重新建立 SSH 会话，必要时启动本地实例 |
| `password` / `token` | 更新已保存的凭据 |
| `env` | 打印让 Anthropic / OpenAI 兼容工具指向隧道的环境变量 |
| `claude [参数...]` | 在当前目录启动指向隧道的 Claude Code；隧道没运行时先启动 |
| `ccgui` | 把隧道加为 [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) 的 Claude Code 渠道并选用；`ccgui remove` 移除 |
| `init` | 只写出供手动编辑的配置模板，并打印路径 |
| `run` | 前台运行隧道，供服务管理器和调试使用 |
| `version` | 打印版本号 |

`magpie-link -p work <命令>` 使用配置目录下的 `work.json` 而不是 `config.json`，用于再开一条隧道。默认输出英文。在配置里写 `"language": "zh"`，或设置 `MAGPIE_LINK_LANG=zh` 即可切换为中文。面板右上角有独立的语言切换。

## 文档

- [客户端指南](docs/zh-CN/client.md)：配置、登录方式、跳板机、图形面板、托盘图标、后台服务、排查问题
- [服务器准备](docs/zh-CN/server.md)：网关、SSH 入口要求、OpenSSH 配置示例
- [发布手册](docs/zh-CN/release.md)：版本、标签和校验
- [更新日志](CHANGELOG.md) · [参与贡献](CONTRIBUTING.md) · [安全说明](SECURITY.md)

## 开发

```sh
go vet ./... && go test ./...     # 测试自建回环上的临时 SSH 服务
go run . run                      # 使用你自己的配置
python3 scripts/package.py        # 在 dist/ 生成十二个 ZIP（cli 和 gui）、四个 tar.gz、SHA256SUMS 和发布说明
python3 scripts/diagram.py        # 重新生成流程图
```

`config.go` 管理配置，`setup.go` 是首次设置，`start.go` 启动和停止后台实例，`install.go` 是各系统共用的安装流程（各系统特有的部分在 `package/platform.sh` 和 `platform.ps1`，内嵌在程序里），`credentials.go` 访问系统密码库，`ssh.go` 解析连接路线（ssh config、跳板机）、登录方式和主机密钥校验，`tunnel.go` 负责 SSH 保活和 TCP 转发，`panel.go` 与 `ui/index.html` 是图形面板，`tray.go` 和 `notify.go` 是托盘图标和系统通知，`lang.go` 存放版本号和语言切换，`main.go` 是命令入口。macOS 的托盘图标需要 cgo，其余构建都是纯 Go。个人连接参数和凭据始终保存在仓库之外。

## 许可证

[MIT](LICENSE)。第三方组件见 [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)。
