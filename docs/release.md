# 在 GitHub 上分发

1. 将本项目目录作为仓库根目录。第一次提交前运行 `git status --short`，确认只包含项目文件。个人配置由 init 建在系统用户目录中。dist/ 是本地生成物，工作流会重新构建。
2. 推送代码后，打开 Actions → Test and package。在三个平台的测试通过后，package 任务会上传 release-files，可从对应运行页面下载。在 Actions 页也可手动选择 Run workflow。
3. 确认要发布的提交在远端可见，再给该提交打一个新版本标签。例如：

```sh
git tag v0.1.0
git push origin v0.1.0
```

4. release 任务会校验六个包，创建同名 GitHub Release，并附上 ZIP 和 SHA256SUMS。用户可以在 Releases 页选择系统和处理器。后续版本使用新标签。发布权限来自工作流的 contents: write，若组织禁用写权限，请由仓库管理员调整。
5. 下载后可将 SHA256SUMS 中对应文件的一行与本机计算值比较。macOS 用 shasum -a 256，Linux 用 sha256sum，Windows PowerShell 用 Get-FileHash -Algorithm SHA256。

安装包按清单收录程序、安装脚本、文档、示例配置和第三方许可。应用自身的开源许可证由仓库所有者在公开分发前选择。
