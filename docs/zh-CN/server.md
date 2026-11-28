# 服务器准备

[English](../server.md) · **简体中文**

连接路径为「本机应用 → 本机回环端口 → SSH 入口 → 目标 Linux 上的网关」。网关可以是任何在回环地址上提供 Anthropic 或 OpenAI 接口（含 `/v1/models`）的服务；本页以 Magpie 为例，它还能为面板提供额度和用量视图。客户端主动发起 SSH，服务器只需开放已有 SSH 入口。Magpie 只监听目标机的 127.0.0.1。无需域名、HTTPS 入口，也无需服务器回连客户端。

![Magpie Link 的工作方式](../images/workflow.zh-CN.png)

## 1. 确认模型服务

在目标 Linux 的服务账号下安装组织选用的 Magpie 版本，按该版本说明配置并登录模型提供方。使用 Claude Code 提供方时，应在同一个账号下确认 Claude Code 已登录。Magpie 需要能出站访问提供方。若使用容器，确认 SSH 转发的目标与网关共享回环地址，或将容器端口仅发布到宿主机回环。

在使用 3425 端口的配置下，登录目标机执行：

```sh
ss -lnt 'sport = :3425'
curl --noproxy '*' --fail --max-time 10 http://127.0.0.1:3425/v1/models
curl --noproxy '*' --fail --max-time 10 http://127.0.0.1:3425/v1/magpie/quotas
```

预期监听地址为 127.0.0.1:3425，模型响应包含非空 data 数组。将实际模型 ID 填入客户端。第三条命令是图形面板读取剩余额度用的接口，属于可选项：网关没有它也能正常使用，只是面板不显示额度。如果网关要求 bearer token，按网关配置为检查请求提供凭据，在客户端启用 gateway_requires_token，并通过交互式 token 命令录入。此工具只支持模型列表接口使用该认证方式或免认证的网关。

如果 Magpie 已安装用户级 magpie.service，可通过以下命令启用并检查。其他安装方式使用相应服务管理器。

```sh
systemctl --user enable --now magpie.service
systemctl --user status magpie.service
journalctl --user -u magpie.service -n 50
```

需要在没有交互登录时继续运行用户服务，可由管理员按组织策略为服务账号启用 linger。管理员执行 `loginctl enable-linger USERNAME`，将 USERNAME 替换为实际 Linux 账号。重新启动服务器后再次验证模型列表。

## 2. SSH 入口要求

支持直接连接的 OpenSSH 或能将用户名路由到目标的 SSH 网关。客户端用密码、私钥或 `ssh-agent` 登录，使用 direct-tcpip 本地转发。在客户端配置里固定的指纹必须属于 ED25519 主机密钥；不填指纹时按 `known_hosts` 校验，接受那里登记过的密钥类型。支持跳板机（`ProxyJump`）。只支持交互式选机菜单或强制 MFA 的入口需要平台提供兼容的受管连接方式。

使用跳板网关时，请提供它支持的完整路由用户名，确认其转发请求落在目标机。客户端配置的指纹属于网络连接首先握手的入口。直连时管理员可在可信控制台执行：

```sh
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub -E sha256
```

若 SSH 在网关终止，请向网关管理员索取入口指纹。指纹轮换时先从可信渠道核验，再更新客户端配置并重新录入该连接的密码。

有些入口会断开几分钟内没有数据的会话，SSH 保活对它不起作用。客户端在隧道空闲满两分钟时会发一个很小的请求来应对；如果入口限制的是会话总时长，表现为一次很短的重连。

## 3. 自管 OpenSSH 的配置示例

以下示例供管理员合并到现有 sshd 配置末尾，example-user 换成专用账号。已有平台网关应使用平台的授权设置。若组织要求多因素认证，请沿用组织策略。

```text
Match User example-user
    PasswordAuthentication yes
    AllowTcpForwarding local
    PermitOpen 127.0.0.1:3425
Match all
```

检查生效规则中的 AuthenticationMethods 和 DisableForwarding 是否允许该连接。管理员用 `sshd -t` 验证语法，按发行版重载 ssh 或 sshd 服务，保留当前管理会话直至另开连接验证成功。[OpenSSH 配置参考](https://man.openbsd.org/sshd_config)

## 4. 故障定位

| 现象 | 检查位置 |
|---|---|
| SSH 连接被拒绝或握手超时 | 客户端到 SSH 入口的网络、端口、防火墙及平台访问策略 |
| 主机指纹不匹配 | 核实网关身份和密钥轮换记录 |
| 登录被拒绝 | SSH 入口用户名、路由、入口允许的认证方式，以及客户端使用的密码、密钥或 agent |
| SSH 已连接，status 失败 | 网关转发权限、目标服务所在主机、模型接口端口和 token |
| 中断原因是"没有请求得到远端网关的应答" | 网关没有运行，或没有监听 SSH 入口转发到的那台主机的对应端口；在该主机上执行第 1 节的检查 |
| 服务器按固定间隔关闭会话 | SSH 入口的空闲或会话时长限制；面板的事件列表会显示原因和时间 |
| 退出服务器后失效 | Magpie 用户服务状态、linger 和提供方登录有效期 |
