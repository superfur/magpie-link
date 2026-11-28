# Server setup

**English** · [简体中文](zh-CN/server.md)

The path is "your app → loopback port on your computer → SSH entry → the gateway on the target Linux host". The gateway can be any service that answers the Anthropic or the OpenAI API, including `/v1/models`, on the loopback address; this page uses Magpie as the example, which additionally gives the panel its quota and usage views. The client opens the SSH connection, so the server only needs its existing SSH entry to be reachable. Magpie listens on `127.0.0.1` of the target host only. No domain name, no HTTPS endpoint and no connection back to the client are needed.

![How Magpie Link works](images/workflow.png)

## 1. Check the model service

Install the Magpie version your organisation uses under the service account on the target Linux host, then configure it and sign in to the model provider as that version's instructions describe. With the Claude Code provider, make sure Claude Code is signed in under the same account. Magpie needs outbound access to the provider. If it runs in a container, make sure the SSH forwarding target shares the loopback address with the gateway, or publish the container port to the host loopback only.

With a configuration that uses port 3425, sign in to the target host and run:

```sh
ss -lnt 'sport = :3425'
curl --noproxy '*' --fail --max-time 10 http://127.0.0.1:3425/v1/models
curl --noproxy '*' --fail --max-time 10 http://127.0.0.1:3425/v1/magpie/quotas
```

The listening address should be `127.0.0.1:3425` and the model response should contain a non-empty `data` array; put the real model IDs into the client configuration. The third command is what the panel reads for the remaining quota. It is optional: a gateway without it still works, the panel just shows no quota. If the gateway requires a bearer token, supply it for these checks as the gateway is configured, set `gateway_requires_token` on the client and enter it with the interactive `token` command. The tool supports gateways whose model list uses that authentication or none.

If Magpie is installed as the user-level `magpie.service`, enable and check it as follows. Other installations use their own service manager.

```sh
systemctl --user enable --now magpie.service
systemctl --user status magpie.service
journalctl --user -u magpie.service -n 50
```

To keep a user service running without an interactive login, an administrator can enable linger for the service account according to your organisation's policy: `loginctl enable-linger USERNAME`, with the real Linux account in place of `USERNAME`. Verify the model list again after a reboot.

## 2. SSH entry requirements

A directly reachable OpenSSH server works, and so does an SSH gateway that routes by user name. The client logs in with a password, a private key or `ssh-agent`, and uses `direct-tcpip` local forwarding. A fingerprint pinned in the client configuration must belong to an ED25519 host key; without one the client checks the host against `known_hosts` and accepts the key types recorded there. Jump hosts (`ProxyJump`) are supported. Entries that only offer an interactive host menu or mandatory MFA need a compatible managed connection from the platform.

With a jump gateway, use the full routing user name it supports and confirm that its forwarding requests end up on the target host. The fingerprint in the client configuration belongs to the entry that the network connection reaches first. For a direct connection, an administrator can read it on a trusted console:

```sh
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub -E sha256
```

If SSH terminates at a gateway, ask its administrator for the entry fingerprint. When the fingerprint is rotated, verify the new one through a trusted channel first, then update the client configuration and enter the password for that connection again.

Some entries close sessions that carried no data for a few minutes, regardless of SSH keepalives. The client handles this with a small request whenever the tunnel was idle for two minutes; a hard limit on session duration simply shows up as a short reconnect.

## 3. Example for a self-managed OpenSSH

The following example is meant to be merged at the end of an existing sshd configuration; replace `example-user` with the dedicated account. A platform gateway should use the platform's own authorisation settings, and an organisation that requires multi-factor authentication should keep its policy.

```text
Match User example-user
    PasswordAuthentication yes
    AllowTcpForwarding local
    PermitOpen 127.0.0.1:3425
Match all
```

Check that `AuthenticationMethods` and `DisableForwarding` in the effective rules allow this connection. Validate the syntax with `sshd -t`, reload `ssh` or `sshd` as your distribution requires, and keep the current administrative session open until a second connection has been verified. [OpenSSH configuration reference](https://man.openbsd.org/sshd_config)

## 4. Troubleshooting

| Symptom | Where to look |
|---|---|
| SSH connection refused or handshake timeout | Network from the client to the SSH entry, port, firewall and the platform's access policy |
| Host fingerprint mismatch | The gateway's identity and its key rotation record |
| Login rejected | User name at the SSH entry, routing, the authentication methods it allows, and the password, key or agent the client uses |
| SSH connected, `status` fails | Forwarding permission at the gateway, the host the target service runs on, the model endpoint's port and the token |
| Drops with "no request was answered by the remote gateway" | The gateway is not running or not listening on the forwarded port of the host the SSH entry forwards to; run the checks from section 1 on that host |
| Sessions closed by the server at regular intervals | Idle or session limits at the SSH entry; the panel's event log shows the reason and timing |
| Stops working after you log out of the server | State of the Magpie user service, linger and how long the provider sign-in stays valid |
