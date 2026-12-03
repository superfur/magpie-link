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
- **凭据不落盘。** 密码、密钥口令和网关 token 保存在系统密码库；主机密钥固定为你核实过的指纹，或按 `known_hosts` 校验。

![图形面板](docs/images/panel.zh-CN.png)

## 快速开始

1. 在服务器启动网关，确认它的模型列表在回环地址上可用。见[服务器准备](docs/zh-CN/server.md)。
2. 在 [Releases](https://github.com/superfur/magpie-link/releases/latest) 下载对应系统和 CPU 的 ZIP 并解压。Intel / AMD 选 `amd64`，Apple 芯片和 ARM 设备选 `arm64`。同一个程序有两种安装包：`magpie-link-cli-…` 是命令行版；`magpie-link-gui-…` 是图形版，安装时会一并装好桌面客户端 [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui)。用 Homebrew 安装：

   ```sh
   brew tap superfur/magpie-link https://github.com/superfur/magpie-link
   brew install magpie-link
   ```

3. 在解压目录执行（Windows PowerShell 把 `./magpie-link` 换成 `.\magpie-link.exe`）：

   ```sh
   ./magpie-link init     # 打印新建配置文件的路径
   ```

   打开这个 JSON，填写 SSH 地址、账号、指纹和模型 ID，并加上 `"language": "zh"` 让命令行输出中文。如果你平时已经能用 `ssh myserver` 登录，SSH 部分只需要写 `"ssh_address": "myserver", "ssh_auth": "agent"`（或 `"key"`）。然后：

   ```sh
   ./magpie-link setup    # 把 SSH 密码或密钥口令存入系统密码库
   ./magpie-link ui       # 启动隧道并打开图形面板
   ```

4. 在项目目录里通过隧道启动 Claude Code：

   ```sh
   /path/to/magpie-link claude
   ```

想让隧道登录后自动启动，运行 `sh install.sh`（macOS / Linux）或双击 `install.cmd`（Windows）。安装完成后，在任意系统的新终端输入 `ml` 启动 Claude Code，或输入 `ml-reconnect` 恢复隧道。图形版改为运行 `sh install-gui.sh` 或双击 `install-gui.cmd`：它做同样的事，然后安装 CC GUI 并接到隧道上，装完就能在窗口里对话。详见[客户端指南](docs/zh-CN/client.md)。

## 命令

| 命令 | 作用 |
|---|---|
| `init` | 创建配置模板并打印路径 |
| `setup` | 录入登录所需的凭据：SSH 密码或密钥口令；配置要求时同时录入网关 token |
| `run` | 前台运行隧道和面板 |
| `ui` | 在浏览器打开面板；隧道没运行时先启动 |
| `tray` | 为正在运行的实例显示托盘图标：状态、打开面板、重连 |
| `status` | 输出隧道状态、网关检查结果和剩余额度 |
| `reconnect` | 立即重新建立 SSH 会话，必要时启动本地实例 |
| `password` / `token` | 更新已保存的凭据 |
| `env` | 打印让 Anthropic / OpenAI 兼容工具指向隧道的环境变量 |
| `claude [参数...]` | 在当前目录启动指向隧道的 Claude Code |
| `ccgui` | 把隧道加为 [CC GUI](https://github.com/zhukunpenglinyutong/desktop-cc-gui) 的 Claude Code 渠道并选用；`ccgui remove` 移除 |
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
python3 scripts/package.py        # 在 dist/ 生成十二个 ZIP（cli 和 gui）、SHA256SUMS 和发布说明
python3 scripts/diagram.py        # 重新生成流程图
```

`config.go` 管理配置，`credentials.go` 访问系统密码库，`ssh.go` 解析连接路线（ssh config、跳板机）、登录方式和主机密钥校验，`tunnel.go` 负责 SSH 保活和 TCP 转发，`panel.go` 与 `ui/index.html` 是图形面板，`tray.go` 和 `notify.go` 是托盘图标和系统通知，`lang.go` 存放版本号和语言切换，`main.go` 是命令入口。macOS 的托盘图标需要 cgo，其余构建都是纯 Go。个人连接参数和凭据始终保存在仓库之外。

## 许可证

[MIT](LICENSE)。第三方组件见 [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)。
