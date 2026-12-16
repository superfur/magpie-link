package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kevinburke/ssh_config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	wrongHost   error = &message{"the SSH host key does not match, verify it with the server operator", "SSH 主机密钥不匹配，请向服务器提供方核实"}
	unknownHost error = &message{"the SSH host is not in known_hosts; connect to it once with ssh, or set its fingerprint in the configuration", "known_hosts 里没有这台 SSH 主机；先用 ssh 连接一次，或在配置里填写它的指纹"}
	wrongLogin  error = &message{"the server rejected the login; check the SSH user and the configured password, key or agent (magpie-link setup stores them again)", "服务器拒绝登录，请检查 SSH 账号以及配置的密码、密钥或 agent（可运行 magpie-link setup 重新录入）"}
)

// Hop 是配置里的一台跳板机；认证方式与目标主机相同。
type Hop struct {
	Address     string `json:"address"`
	User        string `json:"user"`
	Fingerprint string `json:"host_fingerprint"`
}

// sshHome 返回 ~/.ssh；测试里会替换。
var sshHome = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ssh")
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return filepath.Join(filepath.Dir(sshHome()), path[1:])
	}
	return path
}

// isAlias 判断地址是不是 ~/.ssh/config 里的主机别名（没有写端口）。
func isAlias(address string) bool {
	_, _, e := net.SplitHostPort(address)
	return e != nil
}

// resolved 是解析完 ssh config 之后的一跳。
type resolved struct {
	raw        Hop
	address    string
	user       string
	identities []string // 来自 ssh config 的 IdentityFile
	agent      string   // 来自 ssh config 的 IdentityAgent
	jumps      []Hop    // 来自 ssh config 的 ProxyJump
}

func loadSSHConfig() *ssh_config.Config {
	f, e := os.Open(filepath.Join(sshHome(), "config"))
	if e != nil {
		return nil
	}
	defer f.Close()
	cfg, e := ssh_config.Decode(f)
	if e != nil {
		return nil
	}
	return cfg
}

func resolve(raw Hop, cfg *ssh_config.Config) (resolved, error) {
	r := resolved{raw: raw, address: raw.Address, user: raw.User}
	if !isAlias(raw.Address) {
		if r.user == "" {
			return r, fmt.Errorf(tr("%s needs a user", "%s 缺少账号"), raw.Address)
		}
		return r, nil
	}
	get := func(key string) string {
		if cfg == nil {
			return ""
		}
		v, _ := cfg.Get(raw.Address, key)
		return v
	}
	host, port := get("HostName"), get("Port")
	if host == "" {
		host = raw.Address
	}
	if port == "" {
		port = "22"
	}
	r.address = net.JoinHostPort(host, port)
	if r.user == "" {
		r.user = get("User")
	}
	if r.user == "" {
		if u, e := user.Current(); e == nil {
			r.user = u.Username
		}
	}
	if r.user == "" {
		return r, fmt.Errorf(tr("%s needs a user", "%s 缺少账号"), raw.Address)
	}
	if cfg != nil {
		files, _ := cfg.GetAll(raw.Address, "IdentityFile")
		for _, f := range files {
			r.identities = append(r.identities, expandHome(f))
		}
	}
	r.agent = get("IdentityAgent")
	if jump := get("ProxyJump"); jump != "" && !strings.EqualFold(jump, "none") {
		for _, spec := range strings.Split(jump, ",") {
			spec = strings.TrimSpace(spec)
			h := Hop{Address: spec}
			if at := strings.LastIndex(spec, "@"); at >= 0 {
				h.User, h.Address = spec[:at], spec[at+1:]
			}
			r.jumps = append(r.jumps, h)
		}
	}
	return r, nil
}

// path 返回按连接顺序排列的各跳：跳板机在前，目标主机最后。
func (p Profile) path() ([]resolved, error) {
	cfg := loadSSHConfig()
	target, e := resolve(Hop{p.Address, p.User, p.Fingerprint}, cfg)
	if e != nil {
		return nil, e
	}
	jumps := p.Jump
	if len(jumps) == 0 {
		jumps = target.jumps
	}
	var out []resolved
	var add func(h Hop, depth int) error
	add = func(h Hop, depth int) error {
		r, e := resolve(h, cfg)
		if e != nil {
			return e
		}
		if depth > 8 {
			return errors.New(tr("ProxyJump is nested too deeply", "ProxyJump 嵌套层数过多"))
		}
		for _, j := range r.jumps { // 跳板机自己的 ProxyJump 排在它前面
			if e := add(j, depth+1); e != nil {
				return e
			}
		}
		out = append(out, r)
		return nil
	}
	for _, j := range jumps {
		if e := add(j, 0); e != nil {
			return nil, e
		}
	}
	return append(out, target), nil
}

func credID(kind string, parts ...string) string {
	return credentialKey(kind, strings.Join(parts, "\x00"))
}

// hostKeys 返回主机密钥校验函数和握手时接受的密钥算法。
func hostKeys(r resolved) (ssh.HostKeyCallback, []string, error) {
	if want := r.raw.Fingerprint; want != "" {
		return func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != want {
				return wrongHost
			}
			return nil
		}, []string{ssh.KeyAlgoED25519}, nil
	}
	var files []string
	for _, f := range []string{filepath.Join(sshHome(), "known_hosts"), "/etc/ssh/ssh_known_hosts"} {
		if _, e := os.Stat(f); e == nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil, nil, unknownHost
	}
	check, e := knownhosts.New(files...)
	if e != nil {
		return nil, nil, fmt.Errorf("known_hosts: %w", e)
	}
	stub := &net.TCPAddr{IP: net.IPv4zero}
	verify := func(host string, _ net.Addr, key ssh.PublicKey) error {
		e := check(host, stub, key)
		var bad *knownhosts.KeyError
		if errors.As(e, &bad) {
			if len(bad.Want) == 0 {
				return unknownHost
			}
			return wrongHost
		}
		return e
	}
	// 只协商 known_hosts 里登记过的密钥类型，否则服务器可能出示另一种密钥而被误判为不匹配。
	var algos []string
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	probe, _ := ssh.NewPublicKey(pub)
	var known *knownhosts.KeyError
	if errors.As(check(r.address, stub, probe), &known) {
		seen := map[string]bool{}
		for _, k := range known.Want {
			names := []string{k.Key.Type()}
			if k.Key.Type() == ssh.KeyAlgoRSA {
				names = []string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSA}
			}
			for _, n := range names {
				if !seen[n] {
					seen[n] = true
					algos = append(algos, n)
				}
			}
		}
	}
	return verify, algos, nil
}

// secrets 控制读取凭据时是否可以在终端提示输入。
type secrets struct {
	prompt       bool // 允许在终端询问缺少的凭据
	update       bool // 重新录入密码，即使已经保存过
	requireStore bool // 必须能写入系统密码库
}

func (s secrets) read(id, label string) (string, error) {
	if !s.prompt {
		return storedFor(id)
	}
	return secretFor(id, label, s.update, s.requireStore)
}

func (p Profile) signers(r resolved, s secrets) ([]ssh.Signer, error) {
	files, explicit := r.identities, false
	if p.Identity != "" {
		files, explicit = []string{expandHome(p.Identity)}, true
	}
	if len(files) == 0 {
		for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			files = append(files, filepath.Join(sshHome(), name))
		}
	}
	var out []ssh.Signer
	var last error
	for _, file := range files {
		data, e := os.ReadFile(file)
		if e != nil {
			if explicit {
				return nil, e
			}
			last = e
			continue
		}
		signer, e := ssh.ParsePrivateKey(data)
		var locked *ssh.PassphraseMissingError
		if errors.As(e, &locked) {
			s.update = false // 口令随密钥文件走，password 命令不重问
			var phrase string
			if phrase, e = s.read(credID("passphrase", file), tr("passphrase for ", "密钥口令 ")+file); e == nil {
				signer, e = ssh.ParsePrivateKeyWithPassphrase(data, []byte(phrase))
			}
			if errors.Is(e, x509.IncorrectPasswordError) && s.prompt { // 保存过的口令不对：重新询问，否则 setup 也改不掉它
				again := secrets{prompt: true, update: true, requireStore: s.requireStore}
				if phrase, e = again.read(credID("passphrase", file), tr("passphrase for ", "密钥口令 ")+file); e == nil {
					signer, e = ssh.ParsePrivateKeyWithPassphrase(data, []byte(phrase))
				}
			}
		}
		if e != nil {
			return nil, fmt.Errorf("%s: %w", file, e)
		}
		out = append(out, signer)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(tr("no SSH private key found (set ssh_identity_file): %v", "没有找到 SSH 私钥（可设置 ssh_identity_file）：%v"), last)
	}
	return out, nil
}

// agentSocket 返回 ssh-agent 的地址；在每次连接时解析，后台服务的环境变化也能跟上。
func agentSocket(configured string) (string, error) {
	sock := configured
	if strings.EqualFold(sock, "none") {
		sock = ""
	} else if sock == "SSH_AUTH_SOCK" || sock == "" {
		sock = os.Getenv("SSH_AUTH_SOCK")
	}
	if sock == "" && runtime.GOOS == "windows" {
		sock = `\\.\pipe\openssh-ssh-agent`
	}
	if sock == "" {
		return "", errors.New(tr("no ssh-agent found (SSH_AUTH_SOCK is not set)", "没有找到 ssh-agent（未设置 SSH_AUTH_SOCK）"))
	}
	return expandHome(sock), nil
}

func dialAgent(sock string) (io.ReadWriteCloser, error) {
	if runtime.GOOS == "windows" && strings.HasPrefix(sock, `\\.\pipe\`) {
		return os.OpenFile(sock, os.O_RDWR, 0)
	}
	return net.DialTimeout("unix", sock, 5*time.Second)
}

type routeHop struct {
	address  string
	cfg      *ssh.ClientConfig
	useAgent bool
	agent    string
}

// route 是一条可以反复建立的 SSH 链路：依次经过各跳板机到达目标主机。
type route []routeHop

func (p Profile) route(s secrets) (route, error) {
	hops, e := p.path()
	if e != nil {
		return nil, e
	}
	var out route
	for i, r := range hops {
		verify, algos, e := hostKeys(r)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", r.address, e)
		}
		h := routeHop{address: r.address, cfg: &ssh.ClientConfig{User: r.user, HostKeyCallback: verify, HostKeyAlgorithms: algos}}
		switch p.Auth {
		case "agent":
			h.useAgent, h.agent = true, r.agent
		case "key":
			keys, e := p.signers(r, s)
			if e != nil {
				return nil, e
			}
			h.cfg.Auth = []ssh.AuthMethod{ssh.PublicKeys(keys...)}
		default:
			id, label := p.credentialID("password"), "password"
			if i < len(hops)-1 {
				id, label = credID("password", r.raw.Address, r.raw.User, r.raw.Fingerprint), "password ("+r.user+"@"+r.address+")"
			}
			password, e := s.read(id, label)
			if e != nil {
				return nil, e
			}
			h.cfg.Auth = passwordAuth(password)
		}
		out = append(out, h)
	}
	return out, nil
}

// passwordAuth 同时应答 password 和只问一个隐藏问题的 keyboard-interactive。
func passwordAuth(password string) []ssh.AuthMethod {
	return []ssh.AuthMethod{ssh.Password(password), ssh.KeyboardInteractive(func(_, _ string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range questions {
			if !echos[i] {
				answers[i] = password
			}
		}
		return answers, nil
	})}
}

type dialFunc func(context.Context) (*ssh.Client, func(), error)

// connect 逐跳建立连接，返回到目标主机的会话和关闭整条链路的函数。
func (r route) connect(ctx context.Context) (*ssh.Client, func(), error) {
	var clients []*ssh.Client
	closeAll := func() {
		for i := len(clients) - 1; i >= 0; i-- {
			clients[i].Close()
		}
	}
	fail := func(h routeHop, e error) (*ssh.Client, func(), error) {
		closeAll()
		if len(r) > 1 {
			e = fmt.Errorf("%s: %w", h.address, e)
		}
		return nil, nil, e
	}
	for i, h := range r {
		var conn net.Conn
		var e error
		if i == 0 {
			d := net.Dialer{Timeout: 15 * time.Second}
			conn, e = d.DialContext(ctx, "tcp", h.address)
		} else {
			dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			conn, e = clients[i-1].DialContext(dctx, "tcp", h.address)
			cancel()
		}
		if e != nil {
			return fail(h, e)
		}
		cfg := h.cfg
		var keyring io.Closer
		if h.useAgent {
			sock, e := agentSocket(h.agent)
			if e != nil {
				conn.Close()
				return fail(h, e)
			}
			a, e := dialAgent(sock)
			if e != nil {
				conn.Close()
				return fail(h, fmt.Errorf(tr("cannot reach ssh-agent: %w", "连不上 ssh-agent：%w"), e))
			}
			keyring = a
			copied := *cfg
			copied.Auth = []ssh.AuthMethod{ssh.PublicKeysCallback(agent.NewClient(a).Signers)}
			cfg = &copied
		}
		// 经跳板机的连接不支持 SetDeadline，握手超时统一用定时关闭实现。
		timer := time.AfterFunc(25*time.Second, func() { conn.Close() })
		stopCancel := context.AfterFunc(ctx, func() { conn.Close() })
		c, ch, rq, e := ssh.NewClientConn(conn, h.address, cfg)
		stopCancel()
		expired := !timer.Stop()
		if keyring != nil {
			keyring.Close()
		}
		if e == nil && expired {
			c.Close()
			e = errors.New("handshake timeout")
		}
		if e != nil {
			conn.Close()
			if expired {
				e = fmt.Errorf(tr("SSH handshake timed out after 25s (%v)", "SSH 握手 25 秒超时（%v）"), e)
			}
			return fail(h, e)
		}
		clients = append(clients, ssh.NewClient(c, ch, rq))
	}
	return clients[len(clients)-1], closeAll, nil
}
