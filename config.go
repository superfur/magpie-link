package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed config.example.json
var example []byte

type Profile struct {
	Address              string `json:"ssh_address"`
	User                 string `json:"ssh_user"`
	Fingerprint          string `json:"ssh_host_fingerprint"`
	LocalPort            int    `json:"local_port"`
	RemotePort           int    `json:"remote_port"`
	Model                string `json:"model"`
	SmallModel           string `json:"small_model"`
	GatewayRequiresToken bool   `json:"gateway_requires_token"`
	PanelPort            int    `json:"panel_port"` // 图形面板端口，省略时为 local_port+1
	Language             string `json:"language"`   // en（默认）或 zh

	Auth          string    `json:"ssh_auth"`          // password（默认）、key 或 agent
	Identity      string    `json:"ssh_identity_file"` // ssh_auth 为 key 时使用的私钥；省略时取 ssh config 或默认密钥
	Jump          []Hop     `json:"ssh_jump"`          // 依次经过的跳板机
	Forwards      []Forward `json:"forwards"`          // 网关之外的额外端口转发
	Notifications *bool     `json:"notifications"`     // 断线和恢复时的系统通知，默认开启
	Ccgui         *bool     `json:"ccgui"`             // 自动维护 CC GUI 里的 Claude Code 渠道，默认开启
}

// Forward 把本机回环端口转发到从 SSH 目标主机看到的 remote 地址。
type Forward struct {
	LocalPort int    `json:"local_port"`
	Remote    string `json:"remote"`
}

func (p Profile) notifications() bool { return p.Notifications == nil || *p.Notifications }

func (p Profile) panelPort() int {
	if p.PanelPort != 0 {
		return p.PanelPort
	}
	if p.LocalPort == 65535 {
		return p.LocalPort - 1
	}
	return p.LocalPort + 1
}

func configPath() (string, error) {
	if path := os.Getenv("MAGPIE_LINK_CONFIG"); path != "" {
		return filepath.Abs(path)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	name := "config"
	if profileName != "" {
		name = profileName
	}
	return filepath.Join(dir, "magpie-link", name+".json"), nil
}
func initialize(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(example)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func loadProfile(path string) (Profile, error) {
	var p Profile
	data, err := os.ReadFile(path)
	if err != nil {
		return p, fmt.Errorf(tr("cannot read the configuration, run magpie-link setup in a terminal first: %w", "读取配置失败，请先在终端运行 magpie-link setup：%w"), err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&p); err != nil {
		return p, err
	}
	setLanguage(p.Language)
	if err = d.Decode(new(any)); err != io.EOF {
		return p, errors.New(tr("the configuration file must contain exactly one JSON object", "配置文件应只有一个 JSON 对象"))
	}
	if p.Auth != "" && p.Auth != "password" && p.Auth != "key" && p.Auth != "agent" {
		return p, errors.New(tr("ssh_auth must be password, key or agent", "ssh_auth 只能是 password、key 或 agent"))
	}
	for i, h := range append([]Hop{{p.Address, p.User, p.Fingerprint}}, p.Jump...) {
		name := "ssh_address"
		if i > 0 {
			name = "ssh_jump address"
		}
		// 地址写成 主机:端口，或写 ~/.ssh/config 里的主机别名（账号、端口、密钥、ProxyJump 从那里读取）。
		if isAlias(h.Address) {
			if h.Address == "" || strings.ContainsAny(h.Address, " \t/@") {
				return p, fmt.Errorf(tr("fill in %s as host:port or as a Host alias from ~/.ssh/config", "请把 %s 填成 主机:端口，或 ~/.ssh/config 里的 Host 别名"), name)
			}
		} else {
			host, port, _ := net.SplitHostPort(h.Address)
			n, numErr := strconv.Atoi(port)
			if host == "" || numErr != nil || n < 1 || n > 65535 || strings.TrimSpace(h.User) == "" {
				return p, fmt.Errorf(tr("fill in %s (host:port) and its user", "请填写 %s（主机:端口）和对应的账号"), name)
			}
		}
		// 指纹可以省略：省略时按 ~/.ssh/known_hosts 校验主机密钥。
		if h.Fingerprint != "" {
			hash, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(h.Fingerprint, "SHA256:"))
			if !strings.HasPrefix(h.Fingerprint, "SHA256:") || err != nil || len(hash) != 32 {
				return p, errors.New(tr("the host fingerprint must be the ED25519 SHA256 fingerprint (SHA256:…); leave it out to use known_hosts", "主机指纹应为 ED25519 的 SHA256 指纹（SHA256:…）；省略则使用 known_hosts"))
			}
		}
	}
	if p.LocalPort < 1 || p.LocalPort > 65535 || p.RemotePort < 1 || p.RemotePort > 65535 {
		return p, errors.New(tr("ports must be within 1–65535", "端口范围为 1–65535"))
	}
	if p.PanelPort < 0 || p.PanelPort > 65535 || p.panelPort() == p.LocalPort {
		return p, errors.New(tr("panel_port must be within 1–65535 and differ from local_port", "panel_port 范围为 1–65535，且不能与 local_port 相同"))
	}
	used := map[int]bool{p.LocalPort: true, p.panelPort(): true}
	for _, f := range p.Forwards {
		host, port, err := net.SplitHostPort(f.Remote)
		n, numErr := strconv.Atoi(port)
		if f.LocalPort < 1 || f.LocalPort > 65535 || used[f.LocalPort] || err != nil || host == "" || numErr != nil || n < 1 || n > 65535 {
			return p, errors.New(tr("each entry in forwards needs a free local_port and a remote host:port", "forwards 的每一项需要一个未被占用的 local_port 和 remote（主机:端口）"))
		}
		used[f.LocalPort] = true
	}
	if p.Language != "" && p.Language != "en" && p.Language != "zh" {
		return p, errors.New(tr("language must be en or zh", "language 只能是 en 或 zh"))
	}
	return p, nil
}
func loopback(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }
func (p Profile) credentialID(kind string) string {
	return credentialKey(kind, p.Address+"\x00"+p.User+"\x00"+p.Fingerprint)
}
func credentialKey(kind, scope string) string {
	return fmt.Sprintf("%s-%x", kind, sha256.Sum256([]byte(scope)))
}

// profileName 来自 -p：选用配置目录下的 <名字>.json。
var profileName string
