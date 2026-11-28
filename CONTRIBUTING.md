# Contributing · 参与贡献

Thanks for helping. Issues and pull requests are welcome in English or Chinese.
感谢参与。Issue 和 PR 用中文或英文都可以。

## Before you open a pull request · 提交 PR 之前

```sh
gofmt -l .                 # must print nothing · 不应有输出
go vet ./...
go test -race ./...
```

- Keep the tool a single dependency-light binary: the panel is one embedded HTML file without a build step or external requests. Only the macOS tray icon uses cgo; everything must still build and pass with `CGO_ENABLED=0`.
  保持单文件、少依赖：面板是一个内嵌的 HTML 文件，没有构建步骤，也不请求外部资源。只有 macOS 托盘图标用到 cgo，`CGO_ENABLED=0` 下也必须能编译并通过测试。
- Every user-facing string needs both languages: `tr("English", "中文")` in Go, the `T.en` / `T.zh` tables in `ui/index.html`.
  所有面向用户的文案都要有两种语言：Go 里用 `tr("English", "中文")`，面板里是 `ui/index.html` 的 `T.en` / `T.zh`。
- A new command or configuration field also needs the help text, `config.example.json`, a test, and both language versions of the guide.
  新命令或新配置项要同时更新帮助文本、`config.example.json`、测试和两种语言的指南。
- Never commit a real SSH address, account, fingerprint, password or token. Screenshots use sample data.
  不要提交真实的 SSH 地址、账号、指纹、密码或 token。截图使用示例数据。

## Reporting a problem · 报告问题

Include the output of `magpie-link version`, your operating system, and the relevant lines of the tunnel event log with addresses and account names removed.
请附上 `magpie-link version` 的输出、操作系统，以及隐去地址和账号后的隧道事件日志。
