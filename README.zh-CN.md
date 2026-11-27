# Magpie Link

[English](README.md) · **简体中文**

[![Test and package](https://github.com/superfur/magpie-link/actions/workflows/build.yml/badge.svg)](https://github.com/superfur/magpie-link/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/superfur/magpie-link)](https://github.com/superfur/magpie-link/releases/latest)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-informational)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

通过一条 SSH 隧道，在任何电脑上使用你自己的远程 [Magpie](docs/zh-CN/server.md) 网关。Magpie Link 负责保持隧道、断线自动重连，并自带一个本地图形面板，可以查看剩余额度、一键重连。macOS、Linux、Windows 都是单个可执行文件，只监听本机 IPv4 回环地址。

![Magpie Link 的工作方式](docs/images/workflow.zh-CN.png)

## 能做什么

- **每台电脑一条隧道。** 所有项目、所有兼容 Anthropic 或 OpenAI 接口的客户端共用 `http://127.0.0.1:13425`。
- **浏览器里的图形面板。** `magpie-link ui` 显示隧道状态、每个额度窗口的剩余量和重置时间、近 30 天用量、最近请求、模型列表和隧道事件。支持中英文和明暗主题。
- **保持在线。** SSH 保活、带退避的自动重连、针对"空闲就断开"的 SSH 入口的空闲探测，每次中断都记录原因。
- **凭据不落盘。** SSH 密码和网关 token 保存在系统密码库，主机密钥固定为你核实过的指纹。

![图形面板](docs/images/panel.zh-CN.png)

## 快速开始

1. 在服务器启动 Magpie，确认模型列表可用，并取得 SSH 入口的 ED25519 指纹。见[服务器准备](docs/zh-CN/server.md)。
2. 在 [Releases](https://github.com/superfur/magpie-link/releases/latest) 下载对应系统和 CPU 的 ZIP 并解压。Intel / AMD 选 `amd64`，Apple 芯片和 ARM 设备选 `arm64`。
3. 在解压目录执行（Windows PowerShell 把 `./magpie-link` 换成 `.\magpie-link.exe`）：

   ```sh
   ./magpie-link init     # 打印新建配置文件的路径
   ```

   打开这个 JSON，填写 SSH 地址、账号、指纹和模型 ID，并加上 `"language": "zh"` 让命令行输出中文。然后：

   ```sh
   ./magpie-link setup    # 把 SSH 密码存入系统密码库
   ./magpie-link ui       # 启动隧道并打开图形面板
   ```

4. 在项目目录里通过隧道启动 Claude Code：

   ```sh
   /path/to/magpie-link claude
   ```

想让隧道登录后自动启动，运行 `sh install.sh`（macOS / Linux）或双击 `install.cmd`（Windows）。详见[客户端指南](docs/zh-CN/client.md)。

## 命令

| 命令 | 作用 |
|---|---|
| `init` | 创建配置模板并打印路径 |
| `setup` | 录入 SSH 密码；配置要求时同时录入网关 token |
| `run` | 前台运行隧道和面板 |
| `ui` | 在浏览器打开面板；隧道没运行时先启动 |
| `status` | 输出隧道状态、网关检查结果和剩余额度 |
| `reconnect` | 让正在运行的实例立即重新建立 SSH 会话 |
| `password` / `token` | 更新已保存的凭据 |
| `claude [参数...]` | 在当前目录启动指向隧道的 Claude Code |
| `version` | 打印版本号 |

默认输出英文。在配置里写 `"language": "zh"`，或设置 `MAGPIE_LINK_LANG=zh` 即可切换为中文。面板右上角有独立的语言切换。

## 文档

- [客户端指南](docs/zh-CN/client.md)：配置、图形面板、后台服务、排查问题
- [服务器准备](docs/zh-CN/server.md)：Magpie、SSH 入口要求、OpenSSH 配置示例
- [发布手册](docs/zh-CN/release.md)：版本、标签和校验
- [更新日志](CHANGELOG.md) · [参与贡献](CONTRIBUTING.md) · [安全说明](SECURITY.md)

## 开发

```sh
go vet ./... && go test ./...     # 测试自建回环上的临时 SSH 服务
go run . run                      # 使用你自己的配置
python3 scripts/package.py        # 在 dist/ 生成六个 ZIP 和 SHA256SUMS
python3 scripts/diagram.py        # 重新生成流程图
```

`config.go` 管理配置，`credentials.go` 访问系统密码库，`tunnel.go` 负责主机验证、SSH 保活和 TCP 转发，`panel.go` 与 `ui/index.html` 是图形面板，`lang.go` 存放版本号和语言切换，`main.go` 是命令入口。个人连接参数和凭据始终保存在仓库之外。

## 许可证

[MIT](LICENSE)。第三方组件见 [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)。
