package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// testServer 是一台最小的 SSH 服务器：按给定方式认证，并真正执行 direct-tcpip 转发，可以当跳板机用。
type testServer struct {
	addr   string
	host   ssh.Signer
	mu     sync.Mutex
	logins []string // 登录过的账号
	dials  []string // 被要求转发到的地址
}

func (s *testServer) seen() (logins, dials []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.logins...), append([]string(nil), s.dials...)
}

func startServer(t *testing.T, password string, authorized ssh.PublicKey) *testServer {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	host, _ := ssh.NewSignerFromKey(priv)
	sc := &ssh.ServerConfig{}
	if password != "" {
		sc.PasswordCallback = func(_ ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
			if string(b) != password {
				return nil, errors.New("wrong password")
			}
			return nil, nil
		}
	}
	if authorized != nil {
		sc.PublicKeyCallback = func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) != string(authorized.Marshal()) {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		}
	}
	sc.AddHostKey(host)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	s := &testServer{addr: l.Addr().String(), host: host}
	go func() {
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			go func() {
				c, chans, reqs, e := ssh.NewServerConn(raw, sc)
				if e != nil {
					return
				}
				defer c.Close()
				s.mu.Lock()
				s.logins = append(s.logins, c.User())
				s.mu.Unlock()
				go ssh.DiscardRequests(reqs)
				for in := range chans {
					var want struct {
						Host       string
						Port       uint32
						OriginHost string
						OriginPort uint32
					}
					if in.ChannelType() != "direct-tcpip" || ssh.Unmarshal(in.ExtraData(), &want) != nil {
						in.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					target := net.JoinHostPort(want.Host, fmt.Sprint(want.Port))
					s.mu.Lock()
					s.dials = append(s.dials, target)
					s.mu.Unlock()
					out, e := net.Dial("tcp", target)
					if e != nil {
						in.Reject(ssh.ConnectionFailed, e.Error())
						continue
					}
					stream, r, e := in.Accept()
					if e != nil {
						out.Close()
						continue
					}
					go ssh.DiscardRequests(r)
					go func() { io.Copy(out, stream); out.Close() }()
					go func() { io.Copy(stream, out); stream.Close() }()
				}
			}()
		}
	}()
	return s
}

// sshFolder 建一个临时的 ~/.ssh，并让程序在测试期间使用它。
func sshFolder(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".ssh")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	old := sshHome
	sshHome = func() string { return dir }
	t.Cleanup(func() { sshHome = old })
	return dir
}

func writeKey(t *testing.T, path, passphrase string) ssh.PublicKey {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	var block *pem.Block
	var e error
	if passphrase == "" {
		block, e = ssh.MarshalPrivateKey(priv, "")
	} else {
		block, e = ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(passphrase))
	}
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, pem.EncodeToMemory(block), 0600); e != nil {
		t.Fatal(e)
	}
	signer, _ := ssh.NewSignerFromKey(priv)
	return signer.PublicKey()
}

func port(addr string) string { _, p, _ := net.SplitHostPort(addr); return p }

func mustConnect(t *testing.T, p Profile) {
	t.Helper()
	link, e := p.route(secrets{})
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, closeAll, e := link.connect(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer closeAll()
	if _, _, e = c.SendRequest("keepalive@openssh.com", true, nil); e != nil {
		t.Fatal(e)
	}
}

// 别名、账号、端口、密钥和 ProxyJump 都来自 ~/.ssh/config，主机密钥按 known_hosts 校验。
func TestKeyLoginThroughJumpFromSSHConfig(t *testing.T) {
	dir := sshFolder(t)
	key := writeKey(t, filepath.Join(dir, "work_key"), "")
	bastion, target := startServer(t, "", key), startServer(t, "", key)
	config := fmt.Sprintf("Host bastion\n  HostName 127.0.0.1\n  Port %s\n  User jump\n\nHost box\n  HostName 127.0.0.1\n  Port %s\n  User demo\n  ProxyJump bastion\n\nHost *\n  IdentityFile ~/.ssh/work_key\n", port(bastion.addr), port(target.addr))
	if e := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0600); e != nil {
		t.Fatal(e)
	}
	known := func(lines ...string) {
		if e := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(strings.Join(lines, "\n")+"\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	line := func(s *testServer) string { return knownhosts.Line([]string{s.addr}, s.host.PublicKey()) }
	known(line(bastion), line(target))
	p := Profile{Address: "box", Auth: "key"}
	mustConnect(t, p)
	if logins, dials := bastion.seen(); len(logins) != 1 || logins[0] != "jump" || len(dials) != 1 || dials[0] != target.addr {
		t.Fatalf("the bastion was not used as a jump host: %v %v", logins, dials)
	}
	if logins, _ := target.seen(); len(logins) != 1 || logins[0] != "demo" {
		t.Fatalf("unexpected login at the target: %v", logins)
	}
	fails := func(want error) {
		t.Helper()
		link, e := p.route(secrets{})
		if e == nil {
			_, _, e = link.connect(context.Background())
		}
		if !errors.Is(e, want) {
			t.Fatalf("want %v, got %v", want, e)
		}
	}
	known(line(bastion))
	fails(unknownHost)
	known(line(bastion), knownhosts.Line([]string{target.addr}, bastion.host.PublicKey()))
	fails(wrongHost)
}

// 带口令的密钥：口令从系统密码库读取；指纹固定时不需要 known_hosts。
func TestEncryptedKeyWithPinnedFingerprint(t *testing.T) {
	keyring.MockInit()
	dir := sshFolder(t)
	file := filepath.Join(dir, "id_ed25519")
	server := startServer(t, "", writeKey(t, file, "open sesame"))
	p := Profile{Address: server.addr, User: "demo", Fingerprint: ssh.FingerprintSHA256(server.host.PublicKey()), Auth: "key"}
	if _, e := p.route(secrets{}); e == nil {
		t.Fatal("an encrypted key was used without its passphrase")
	}
	if e := keyring.Set("magpie-link", credID("passphrase", file), "open sesame"); e != nil {
		t.Fatal(e)
	}
	mustConnect(t, p)
	p.Fingerprint = ssh.FingerprintSHA256(writeKey(t, filepath.Join(dir, "other"), ""))
	link, _ := p.route(secrets{})
	if _, _, e := link.connect(context.Background()); !errors.Is(e, wrongHost) {
		t.Fatalf("a different host key was accepted: %v", e)
	}
}

func TestAgentLogin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test agent listens on a Unix socket")
	}
	sshFolder(t)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	keys := agent.NewKeyring()
	if e := keys.Add(agent.AddedKey{PrivateKey: priv}); e != nil {
		t.Fatal(e)
	}
	dir, e := os.MkdirTemp("", "ml")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "a.sock")
	l, e := net.Listen("unix", sock)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func() { agent.ServeAgent(keys, c); c.Close() }()
		}
	}()
	server := startServer(t, "", signer.PublicKey())
	p := Profile{Address: server.addr, User: "demo", Fingerprint: ssh.FingerprintSHA256(server.host.PublicKey()), Auth: "agent"}
	t.Setenv("SSH_AUTH_SOCK", sock)
	mustConnect(t, p)
	t.Setenv("SSH_AUTH_SOCK", "")
	link, _ := p.route(secrets{})
	if _, _, e := link.connect(context.Background()); e == nil {
		t.Fatal("connected without an agent")
	}
}

// 配置里直接写跳板机，密码登录：每一跳用各自保存的密码。
func TestPasswordLoginThroughConfiguredJump(t *testing.T) {
	keyring.MockInit()
	sshFolder(t)
	bastion, target := startServer(t, "first", nil), startServer(t, "second", nil)
	print := func(s *testServer) string { return ssh.FingerprintSHA256(s.host.PublicKey()) }
	p := Profile{Address: target.addr, User: "demo", Fingerprint: print(target), Jump: []Hop{{bastion.addr, "jump", print(bastion)}}}
	if _, e := p.route(secrets{}); e == nil {
		t.Fatal("built a route without stored passwords")
	}
	keyring.Set("magpie-link", p.credentialID("password"), "second")
	keyring.Set("magpie-link", credID("password", bastion.addr, "jump", print(bastion)), "first")
	mustConnect(t, p)
	if logins, dials := bastion.seen(); len(logins) != 1 || logins[0] != "jump" || len(dials) != 1 || dials[0] != target.addr {
		t.Fatalf("the bastion was not used as a jump host: %v %v", logins, dials)
	}
	keyring.Set("magpie-link", p.credentialID("password"), "wrong")
	link, _ := p.route(secrets{})
	if _, _, e := link.connect(context.Background()); e == nil || !strings.Contains(e.Error(), "unable to authenticate") || !strings.Contains(e.Error(), target.addr) {
		t.Fatalf("a rejected login must name the hop: %v", e)
	}
}

// 中断超过一定时间才通知一次，恢复后再通知一次。
func TestNotifiesLongOutageAndRecovery(t *testing.T) {
	old := alertAfter
	alertAfter = 30 * time.Millisecond
	defer func() { alertAfter = old }()
	server := startServer(t, "pw", nil)
	good := dialTo(server.addr, &ssh.ClientConfig{User: "demo", Auth: passwordAuth("pw"), HostKeyCallback: ssh.FixedHostKey(server.host.PublicKey())})
	var mu sync.Mutex
	down := true
	titles := make(chan string, 8)
	tun := newTunnel()
	tun.notify = func(title, _ string) { titles <- title }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tun.supervise(ctx, func(ctx context.Context) (*ssh.Client, func(), error) {
		mu.Lock()
		defer mu.Unlock()
		if down {
			return nil, nil, errors.New("network is unreachable")
		}
		return good(ctx)
	}, 5*time.Millisecond)
	next := func() string {
		select {
		case s := <-titles:
			return s
		case <-time.After(4 * time.Second):
			t.Fatal("no notification")
			return ""
		}
	}
	if s := next(); s != "Tunnel is down" {
		t.Fatalf("unexpected notification %q", s)
	}
	mu.Lock()
	down = false
	mu.Unlock()
	if s := next(); s != "Tunnel is back" {
		t.Fatalf("unexpected notification %q", s)
	}
	select {
	case s := <-titles:
		t.Fatalf("extra notification %q", s)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestConfigurationOfRoutesAndForwards(t *testing.T) {
	sshFolder(t)
	write := func(body string) (Profile, error) {
		path := filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, []byte(body), 0600)
		return loadProfile(path)
	}
	p, e := write(`{"ssh_address":"box","ssh_auth":"agent","local_port":13425,"remote_port":3425,"forwards":[{"local_port":15432,"remote":"db.internal:5432"}],"notifications":false}`)
	if e != nil || p.notifications() || len(p.Forwards) != 1 {
		t.Fatalf("an alias with agent login and a forward must be valid: %v %+v", e, p)
	}
	hops, e := p.path()
	if e != nil || len(hops) != 1 || hops[0].address != "box:22" || hops[0].user == "" {
		t.Fatalf("an unknown alias falls back to host:22 and the current user: %v %+v", e, hops)
	}
	for _, bad := range []string{
		`{"ssh_address":"box","ssh_auth":"cert","local_port":13425,"remote_port":3425}`,
		`{"ssh_address":"host.example.org:22","local_port":13425,"remote_port":3425}`,
		`{"ssh_address":"box","local_port":13425,"remote_port":3425,"forwards":[{"local_port":13426,"remote":"db:5432"}]}`,
		`{"ssh_address":"box","local_port":13425,"remote_port":3425,"forwards":[{"local_port":15432,"remote":"db"}]}`,
		`{"ssh_address":"box","local_port":13425,"remote_port":3425,"ssh_jump":[{"address":"jump.example.org:22"}]}`,
		`{"ssh_address":"box","ssh_host_fingerprint":"SHA256:short","local_port":13425,"remote_port":3425}`,
	} {
		if _, e := write(bad); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
