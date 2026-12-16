package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
)

// TestMain 让测试程序能充当后台实例：launch 启动的是 os.Executable()，在测试里就是它自己。
func TestMain(m *testing.M) {
	if os.Getenv("MAGPIE_LINK_TEST_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func testGateway(t *testing.T, token string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token != "" && r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Write([]byte(`{"data":[{"id":"a/opus"},{"id":"a/sonnet"},{"id":"a/haiku"}]}`))
	}))
	t.Cleanup(server.Close)
	return port(server.Listener.Addr().String())
}

func answer(lines ...string) *wizard {
	return &wizard{bufio.NewReader(strings.NewReader(strings.Join(lines, "\n") + "\n")), io.Discard}
}

// 首次设置：核对指纹、实际登录、发现网关需要 token、选模型，写出的配置可以直接使用。
func TestFirstSetup(t *testing.T) {
	keyring.MockInit()
	t.Setenv("MAGPIE_LINK_LANG", "en")
	dir := sshFolder(t)
	server := startServer(t, "", writeKey(t, filepath.Join(dir, "id_ed25519"), ""))
	gateway := testGateway(t, "secret")
	path := filepath.Join(t.TempDir(), "magpie-link", "config.json")
	if !needsSetup(path) {
		t.Fatal("a missing configuration needs setup")
	}
	if e := initialize(path); e != nil || !needsSetup(path) {
		t.Fatalf("the untouched template needs setup: %v", e)
	}
	fingerprint := ssh.FingerprintSHA256(server.host.PublicKey())
	want := Profile{Address: server.addr, User: "demo", Fingerprint: fingerprint}
	keyring.Set("magpie-link", want.credentialID("token"), "secret")

	// 第一遍拒绝指纹，再重新填写一遍；第二遍的默认值就是第一遍的回答。
	w := answer("demo@"+server.addr, "", gateway, "SHA256:other", "y", "", "", "", "yes", "", "3")
	if e := w.run(path); e != nil {
		t.Fatal(e)
	}
	p, e := loadProfile(path)
	if e != nil {
		t.Fatal(e)
	}
	if p.Address != server.addr || p.User != "demo" || p.Fingerprint != fingerprint || p.Auth != "key" || fmt.Sprint(p.RemotePort) != gateway ||
		!p.GatewayRequiresToken || p.Model != "a/sonnet" || p.SmallModel != "a/haiku" || p.PanelPort != p.LocalPort+1 {
		t.Fatalf("unexpected configuration: %+v", p)
	}
	if needsSetup(path) {
		t.Fatal("a finished configuration must not be asked for again")
	}
	if other := freePort(filepath.Join(filepath.Dir(path), "work.json")); other == p.LocalPort || other == p.PanelPort {
		t.Fatalf("a second profile got the same port %d", other)
	}
	mustConnect(t, p)
}

func TestInterruptedSetupSavesNothing(t *testing.T) {
	t.Setenv("MAGPIE_LINK_LANG", "en") // 向导会跟随系统语言，别影响其他测试
	sshFolder(t)
	path := filepath.Join(t.TempDir(), "config.json")
	if e := answer("demo@127.0.0.1:1").run(path); !errors.Is(e, errInput) {
		t.Fatalf("unexpected result: %v", e)
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("an interrupted setup wrote a configuration")
	}
}

func TestParseServer(t *testing.T) {
	dir := sshFolder(t)
	os.WriteFile(filepath.Join(dir, "config"), []byte("Host box\n  HostName 10.0.0.1\n"), 0600)
	for input, want := range map[string][2]string{
		"me@ssh.example.org:2222":          {"ssh.example.org:2222", "me"},
		"ssh.example.org":                  {"ssh.example.org:22", ""},
		"ssh -p 2222 me@ssh.example.org":   {"ssh.example.org:2222", "me"},
		"me@target@gate.example.org:2022": {"gate.example.org:2022", "me@target"},
		"box":                              {"box", ""},
		"me@box":                           {"box", "me"},
	} {
		address, user, e := parseServer(input)
		if e != nil || address != want[0] || user != want[1] {
			t.Errorf("%q: got %q %q %v", input, address, user, e)
		}
	}
	for _, bad := range []string{"", "me@", "host:99999", "ssh -i key host", "a b", "https://host"} {
		if address, _, e := parseServer(bad); e == nil {
			t.Errorf("accepted %q as %q", bad, address)
		}
	}
}

// 后台实例由 launch 启动、连上隧道，stop 让它退出并释放端口。
func TestBackgroundInstance(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "PATH", "MAGPIE_LINK_CCGUI_HOME"} {
		t.Setenv(name, home) // 不碰真实的日志、CC GUI 和 Claude Code
	}
	t.Setenv("MAGPIE_LINK_TEST_MAIN", "1")
	dir := filepath.Join(home, ".ssh")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	server := startServer(t, "", writeKey(t, filepath.Join(dir, "id_ed25519"), ""))
	old := sshHome
	sshHome = func() string { return dir }
	defer func() { sshHome = old }()

	path := filepath.Join(home, "test.json")
	p := Profile{Address: server.addr, User: "demo", Fingerprint: ssh.FingerprintSHA256(server.host.PublicKey()), Auth: "key", LocalPort: freePort(path)}
	p.PanelPort = p.LocalPort + 1
	fmt.Sscan(testGateway(t, ""), &p.RemotePort)
	if e := p.save(path); e != nil {
		t.Fatal(e)
	}
	if e := p.start(path); e != nil {
		t.Fatal(e)
	}
	defer p.stop()
	if e := p.waitConnected(15 * time.Second); e != nil {
		t.Fatal(e)
	}
	if e := p.health(""); e != nil {
		t.Fatal(e)
	}
	if e := p.start(path); e != nil { // 已在运行时什么都不做
		t.Fatal(e)
	}
	if running, e := p.stop(); !running || e != nil {
		t.Fatalf("stop: %v %v", running, e)
	}
	if running, e := p.stop(); running || e != nil {
		t.Fatalf("a second stop: %v %v", running, e)
	}
	// 端口被别的程序占用时，启动要报出原因，而不是只说超时。
	hold, e := net.Listen("tcp4", loopback(p.LocalPort))
	if e != nil {
		t.Fatal(e)
	}
	defer hold.Close()
	if e := p.start(path); e == nil || !strings.Contains(e.Error(), loopback(p.LocalPort)) {
		t.Fatalf("a taken port must be named: %v", e)
	}
}
