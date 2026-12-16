package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
)

func TestInstallOptions(t *testing.T) {
	if o, e := parseInstall(nil); e != nil || o.gui || !o.service {
		t.Fatalf("defaults: %+v %v", o, e)
	}
	if o, e := parseInstall([]string{"--gui", "--no-service"}); e != nil || !o.gui || o.service {
		t.Fatalf("options: %+v %v", o, e)
	}
	if _, e := parseInstall([]string{"--what"}); e == nil {
		t.Fatal("accepted an unknown option")
	}
}

// 没有系统密码库时凭据存在仅本账号可读的文件里；密码库里的值优先。
func TestCredentialFile(t *testing.T) {
	keyring.MockInitWithError(fmt.Errorf("no keychain"))
	defer keyring.MockInit()
	t.Setenv("MAGPIE_LINK_CONFIG", filepath.Join(t.TempDir(), "settings", "config.json"))
	if _, e := storedFor("a"); e == nil {
		t.Fatal("found a credential that was never stored")
	}
	if e := saveFileSecret("a", "one"); e != nil {
		t.Fatal(e)
	}
	if e := saveFileSecret("b", "two"); e != nil {
		t.Fatal(e)
	}
	if v, e := storedFor("a"); e != nil || v != "one" {
		t.Fatalf("got %q %v", v, e)
	}
	file, _ := credentialFile()
	if info, e := os.Stat(file); e != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("the file must be private: %v %v", info, e)
	}
	if e := saveFileSecret("a", ""); e != nil {
		t.Fatal(e)
	}
	if _, e := storedFor("a"); e == nil {
		t.Fatal("the credential was not removed")
	}
	keyring.MockInit()
	keyring.Set("magpie-link", "b", "newer")
	if v, _ := storedFor("b"); v != "newer" {
		t.Fatalf("the keychain must win, got %q", v)
	}
}

// 真实安装再卸载，三个系统同样的步骤和结果。会改动当前账号，所以只在 CI 里运行：
// MAGPIE_LINK_E2E 指向编译好的程序。
func TestInstallEverywhere(t *testing.T) {
	exe := os.Getenv("MAGPIE_LINK_E2E")
	if exe == "" {
		t.Skip("set MAGPIE_LINK_E2E to a built magpie-link on a disposable account")
	}
	path, e := configPath()
	if e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(path); e == nil {
		t.Fatalf("%s exists; this test only runs on a disposable account", path)
	}
	key := filepath.Join(t.TempDir(), "key")
	server := startServer(t, "", writeKey(t, key, ""))
	config, _ := json.Marshal(map[string]any{
		"ssh_address": server.addr, "ssh_user": "demo", "ssh_host_fingerprint": ssh.FingerprintSHA256(server.host.PublicKey()),
		"ssh_auth": "key", "ssh_identity_file": key, "local_port": 13425, "remote_port": json.Number(testGateway(t, "")),
		"model": "", "small_model": "", "notifications": false, "ccgui": false, "language": "en",
	})
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, config, 0600); e != nil {
		t.Fatal(e)
	}
	defer os.Remove(path)
	run := func(want, program string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, program, args...)
		cmd.Env = append(os.Environ(), "SSH_CONNECTION=ci") // 不打开浏览器
		cmd.WaitDelay = 5 * time.Second
		out, e := cmd.CombinedOutput()
		t.Logf("%s %v\n%s", program, args, out)
		if e != nil || !strings.Contains(string(out), want) {
			t.Fatalf("%v: wanted %q, got error %v", args, want, e)
		}
	}
	installed := installedProgram()
	ml := filepath.Join(filepath.Dir(installed), "ml")
	if runtime.GOOS == "windows" {
		ml += ".cmd"
	}
	run("Installed and connected.", exe, "install")
	defer exec.Command(installed, "uninstall").Run()
	if _, e := os.Stat(ml); e != nil {
		t.Fatal(e)
	}
	run("3 models", installed, "status")
	run("Stopped.", installed, "stop")
	run("Running in the background", installed, "start")
	run("3 models", installed, "ui") // 没有浏览器时在终端里显示状态
	run("SSH connected", installed, "logs")
	run("Installed and connected.", exe, "install") // 使用中再装一次就是升级
	run("Uninstalled.", installed, "uninstall")
	for _, file := range []string{installed, ml} {
		if _, e := os.Stat(file); !os.IsNotExist(e) {
			t.Fatalf("%s is still there: %v", file, e)
		}
	}
	if _, e := os.Stat(path); e != nil {
		t.Fatalf("the configuration must be kept: %v", e)
	}
}
