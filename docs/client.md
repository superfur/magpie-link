# 客户端运行手册

## 配置位置和凭据

运行 init 会打印个人配置路径并在首次运行时创建模板。macOS 默认在 ~/Library/Application Support/magpie-link，Linux 在 ~/.config/magpie-link（支持 XDG_CONFIG_HOME），Windows 在 %AppData%\magpie-link。已有文件会被保留。安装服务前先在本机运行 init 并完成编辑。

| 字段 | 填写内容 |
|---|---|
| ssh_address | 客户端可达的 SSH 入口，形如 ssh.example.org:22 |
| ssh_user | 入口使用的账号，网关场景可包含目标路由 |
| ssh_host_fingerprint | 管理员核实的 ED25519 主机指纹，含 SHA256: 前缀 |
| local_port / remote_port | 本机应用连接的端口 / 目标服务器回环端口 |
| model / small_model | 网关公布的主模型和快速模型 ID，空字符串表示沿用已有环境 |
| gateway_requires_token | 网关需要 Bearer token 时填 true，并执行 token 命令 |

setup 交互式录入 SSH 密码，按配置提示录入网关 token。密码保存在 macOS 钥匙串、Windows 凭据管理器或 Linux Secret Service，按 SSH 地址、账号和指纹隔离。升级自旧专用版时，新版首次需要重新录入。换电脑时也需重新录入。password 和 token 可分别更新对应凭据；改 SSH 密码后重启服务。Linux 桌面需有已解锁的 Secret Service，前台 run 在密码库无法保存 SSH 密码时可用内存保存至本次退出。

## 安装后台服务

先结束前台实例或占用同一端口的旧隧道，并保留项目自己的连接设置。macOS/Linux 在解压目录运行 sh install.sh；Windows 在解压目录双击 install.cmd。使用登录后自启动。程序每 15 秒探测 SSH，保活响应超时 10 秒后重连；连续失败时从 1 秒退避到最多 30 秒。认证或指纹校验失败会停止。SSH 会话恢复后，应用需要重新提交中断的请求。

| 系统 | 检查或重启 | 日志与卸载 |
|---|---|---|
| macOS | `launchctl kickstart -k gui/$(id -u)/local.magpie-link` | 日志 ~/Library/Logs/magpie-link.log；先执行 `launchctl bootout gui/$(id -u)/local.magpie-link`，再移除 ~/Library/LaunchAgents/local.magpie-link.plist 和 ~/.local/bin/magpie-link |
| Linux | `systemctl --user restart magpie-link` | `journalctl --user -u magpie-link`；卸载时先 `systemctl --user disable --now magpie-link`，移除用户服务目录的 magpie-link.service 和 ~/.local/bin/magpie-link，再执行 `systemctl --user daemon-reload` |
| Windows | 在任务计划程序运行 MagpieLink | 日志 %LocalAppData%\MagpieLink\forward.log；结束并删除同名计划任务，再移除 %LocalAppData%\MagpieLink 中的程序 |

升级时用新版安装包重新执行安装脚本。私人配置独立保存。Windows 安装程序如提示文件正在使用，请在任务计划程序结束该任务后重试。

## 从项目启动 Claude Code

本机先安装 Claude Code，确保终端能运行 claude。在项目目录运行：

```sh
~/.local/bin/magpie-link claude
```

Windows PowerShell：

```powershell
& "$env:LOCALAPPDATA\MagpieLink\magpie-link.exe" claude
```

每台电脑可在多个项目共用代理。平时用 status 检查网关的模型列表。其他客户端支持 Anthropic 接口时基础地址填写 http://127.0.0.1:13425，支持 OpenAI 兼容接口时通常带 /v1，按实际 local_port 调整。
