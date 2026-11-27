# Security · 安全说明

## Reporting · 报告方式

Please report vulnerabilities privately through GitHub's **Security → Report a vulnerability** on this repository instead of a public issue. Leave out real passwords, tokens and server addresses.
请通过本仓库的 **Security → Report a vulnerability** 私下报告漏洞，不要开公开 Issue。报告中不要包含真实的密码、token 和服务器地址。

## What the tool protects · 设计上的保护

- The forwarding port and the panel listen on `127.0.0.1` only. · 转发端口和面板只监听 `127.0.0.1`。
- The SSH host key is pinned to the ED25519 fingerprint in the configuration; a mismatch stops the tunnel. · SSH 主机密钥固定为配置里的 ED25519 指纹，不匹配时隧道停止。
- The SSH password and the gateway token are stored in the system keychain, never in the configuration file or the logs. · SSH 密码和网关 token 存在系统密码库，不写入配置文件和日志。
- The panel rejects requests with a foreign `Host` or `Origin`, requires a custom header for state-changing calls, and never returns credentials or the fingerprint. · 面板拒绝 `Host` 或 `Origin` 不符的请求，改变状态的调用必须带自定义请求头，且从不返回凭据和指纹。

## Out of scope · 不在保护范围内

Other programs running under your own user account can reach the loopback ports, exactly as they can reach the gateway through the tunnel. Do not run the tunnel on a computer whose local users you do not trust.
以你的账号运行的其他程序可以访问回环端口，正如它们可以通过隧道访问网关。不要在本机用户不可信的电脑上运行隧道。
