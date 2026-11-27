# Magpie Link

在 Windows、Linux 和 macOS 上，通过 SSH 使用自己的远程 Magpie 网关。每台电脑只需维护一个连接，多个项目可同时使用。程序只监听本地 IPv4 回环地址。

## 五分钟开始

1. 在服务器启动已登录模型服务商的 Magpie，确认模型列表可用，并从管理控制台或管理员取得 SSH 入口的 ED25519 指纹。具体权限和检查命令见 [服务器配置](docs/server.md)。
2. 在 GitHub Releases 下载对应系统和 CPU 的 ZIP 并解压。Intel / AMD 选 amd64，Apple 芯片和 ARM 设备选 arm64。
3. macOS / Linux 在解压目录执行以下命令。Windows PowerShell 把命令中的 `./magpie-link` 换成 `.\magpie-link.exe`。

```sh
./magpie-link init
```

打开输出路径中的 JSON，填写 SSH 地址、用户名、指纹和模型 ID。然后依次运行：

```sh
./magpie-link setup
./magpie-link run
```

4. 保留这个窗口，在另一窗口执行 `./magpie-link status`。看到模型数量后即可使用本机的 `http://127.0.0.1:13425`。从项目目录用程序的完整路径加 `claude` 启动本机 Claude Code。后台安装、密码更新、升级和卸载见 [客户端指南](docs/client.md)。

## 开发与发布

- `config.go` 管理配置，`credentials.go` 访问系统密码库，`tunnel.go` 负责主机验证、SSH 保活和 TCP 转发，`main.go` 提供命令入口。
- 按 `go.mod` 的 Go 版本构建。执行 `go test ./...`、`go vet ./...`，再用 `python3 scripts/package.py` 生成六个压缩包和 SHA256SUMS。集成测试自建临时 SSH 服务，只用回环网络。
- GitHub Actions 在三个系统上测试，通过后打包。手动运行可下载 Actions artifact；向仓库推送如 `v0.1.0` 的新标签会创建公开仓库可下载的 Release。只需要 GitHub 自动提供的工作流令牌，仓库须允许发布任务创建 Release。
- 新功能请同时更新命令帮助、配置模板、测试和对应指南。发布包由文件清单生成；个人连接参数和凭据应始终保存在仓库外。

版本标签、下载校验和发布权限见 [发布手册](docs/release.md)。
