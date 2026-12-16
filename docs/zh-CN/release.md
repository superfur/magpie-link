# 发布手册

[English](../release.md) · **简体中文**

1. 将本项目目录作为仓库根目录。第一次提交前运行 `git status --short`，确认只包含项目文件。个人配置由 `init` 建在系统用户目录中。`dist/` 是本地生成物，工作流会重新构建。
2. 新版本号要在三处保持一致：`lang.go` 里的 `version`、`CHANGELOG.md` 里的新章节、即将创建的标签。用户能察觉的每一处改动，都要在该章节里用两种语言各写一行；版本号确定之前先记在 `## Unreleased` 下。标签与 `lang.go` 不一致，或该版本在更新日志里没有章节时，工作流会拒绝打包。
3. 推送代码后，打开 Actions → Test and package。三个平台的测试通过后，`package` 任务会上传 `release-files`，可从对应运行页面下载。也可以在 Actions 页手动选择 Run workflow。
4. 确认要发布的提交在远端可见，再给它打标签：

   ```sh
   git tag v1.0.0
   git push origin v1.0.0
   ```

5. `release` 任务会校验十二个包（每种系统和处理器各有 `cli` 和 `gui` 两种）和四个 `tar.gz`（供 macOS 和 Linux 的一行安装使用），创建同名 GitHub Release，以更新日志中该版本的章节作为发布说明，并附上 ZIP 和 `SHA256SUMS`。用户可以在 Releases 页选择系统和处理器。发布权限来自工作流的 `contents: write`，若组织禁用写权限，请由仓库管理员调整。
6. 更新 `main` 上的 Homebrew 配方：把 `Formula/magpie-link.rb` 里的 `url` 改成新标签，`sha256` 改成该源码包的校验值（`curl -sL <url> | shasum -a 256`），提交并推送。本仓库同时就是 tap，`brew upgrade` 会读到它。
7. 下载后可将 `SHA256SUMS` 中对应文件的一行与本机计算值比较。macOS 用 `shasum -a 256`，Linux 用 `sha256sum`，Windows PowerShell 用 `Get-FileHash -Algorithm SHA256`。

`package` 任务在 macOS 上运行，因为 macOS 的程序要用 cgo 构建托盘图标；Linux 和 Windows 的程序在同一台机器上以纯 Go 交叉编译。安装包按 `scripts/package.py` 里的清单收录程序、安装脚本（`gui` 版另有 `install-gui`，会一并安装 CC GUI；固定的版本号和校验和写在 `package/platform.ps1` 与 `package/platform.sh` 里）、中英文文档、示例配置和第三方许可。项目本身以 MIT 许可证发布（见 `LICENSE`）。

## 更新图片

`python3 scripts/diagram.py` 生成 `docs/images/workflow.svg` 和 `workflow.zh-CN.svg`。README 使用的 PNG 是把这两个 SVG 在浏览器里按 1280×800 渲染得到的。面板截图用真实页面加示例数据截取，因此不会包含个人账号或服务器地址。
