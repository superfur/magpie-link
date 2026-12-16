package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// wizard 在终端里逐项询问，生成第一份配置，用户不必手写 JSON。
type wizard struct {
	in  *bufio.Reader
	out io.Writer
}

func newWizard() *wizard { return &wizard{bufio.NewReader(os.Stdin), os.Stderr} }

// errInput 表示读不到回答（输入已结束），向导无法继续。
var errInput error = &message{"setup was interrupted, nothing was saved", "设置已中断，没有保存"}

func (w *wizard) say(format string, a ...any) { fmt.Fprintf(w.out, format+"\n", a...) }

func (w *wizard) ask(question, preset string) (string, error) {
	if preset != "" {
		question += " [" + preset + "]"
	}
	fmt.Fprint(w.out, question+tr(": ", "："))
	line, e := w.in.ReadString('\n')
	if e != nil && line == "" {
		return "", errInput
	}
	if line = strings.TrimSpace(line); line == "" {
		return preset, nil
	}
	return line, nil
}

func (w *wizard) confirm(question string, preset bool) (bool, error) {
	hint := " (y/N)"
	if preset {
		hint = " (Y/n)"
	}
	for {
		s, e := w.ask(question+hint, "")
		if e != nil {
			return false, e
		}
		switch strings.ToLower(s) {
		case "":
			return preset, nil
		case "y", "yes", "是":
			return true, nil
		case "n", "no", "否":
			return false, nil
		}
	}
}

// needsSetup 判断配置是否还不存在，或仍是 init 写出的原样模板。
func needsSetup(path string) bool {
	data, e := os.ReadFile(path)
	if e != nil {
		return errors.Is(e, os.ErrNotExist)
	}
	plain := func(b []byte) []byte { return bytes.TrimSpace(bytes.ReplaceAll(b, []byte("\r"), nil)) }
	return bytes.Equal(plain(data), plain(example))
}

// parseServer 接受 host、host:port、user@host、~/.ssh/config 的别名，也接受整条 ssh 命令。
func parseServer(input string) (address, user string, e error) {
	bad := errors.New(tr("enter it like user@host:22, a Host alias from ~/.ssh/config, or your ssh command", "请写成 user@host:22、~/.ssh/config 里的别名，或你平时用的 ssh 命令"))
	fields, port := strings.Fields(input), ""
	if len(fields) > 1 && fields[0] == "ssh" {
		fields = fields[1:]
	}
	target := ""
	for i := 0; i < len(fields); i++ {
		switch f := fields[i]; {
		case f == "-p" && i+1 < len(fields):
			i++
			port = fields[i]
		case strings.HasPrefix(f, "-") || target != "":
			return "", "", bad
		default:
			target = f
		}
	}
	if at := strings.LastIndex(target, "@"); at >= 0 {
		user, target = target[:at], target[at+1:]
	}
	host := target
	if h, p, splitErr := net.SplitHostPort(target); splitErr == nil {
		if port != "" {
			return "", "", bad
		}
		host, port = h, p
	}
	if host == "" || strings.ContainsAny(host, "/\\") {
		return "", "", bad
	}
	if port == "" {
		if cfg := loadSSHConfig(); cfg != nil {
			for _, key := range []string{"HostName", "User", "Port", "IdentityFile", "IdentityAgent", "ProxyJump"} {
				if v, _ := cfg.Get(host, key); v != "" {
					return host, user, nil // 没有端口的地址会按别名读取 ~/.ssh/config
				}
			}
		}
		port = "22"
	}
	if n, numErr := strconv.Atoi(port); numErr != nil || n < 1 || n > 65535 {
		return "", "", bad
	}
	return net.JoinHostPort(host, port), user, nil
}

// questions 询问 SSH 主机、账号、登录方式和网关端口；old 是上一轮的回答，作为默认值。
func (w *wizard) questions(old Profile) (Profile, error) {
	p := Profile{RemotePort: old.RemotePort}
	var e error
	for {
		preset := old.Address
		if preset != "" && old.User != "" {
			preset = old.User + "@" + preset
		}
		var s string
		if s, e = w.ask(tr("SSH server (user@host:port, or an alias from ~/.ssh/config)", "SSH 服务器（user@host:port，或 ~/.ssh/config 里的别名）"), preset); e != nil {
			return p, e
		}
		if p.Address, p.User, e = parseServer(s); e == nil {
			break
		}
		w.say("%v", e)
	}
	fromConfig := ""
	if cfg := loadSSHConfig(); cfg != nil && isAlias(p.Address) {
		fromConfig, _ = cfg.Get(p.Address, "User")
	}
	for p.User == "" && fromConfig == "" {
		if p.User, e = w.ask(tr("SSH user", "SSH 账号"), old.User); e != nil {
			return p, e
		}
	}

	hops, e := p.path()
	if e != nil {
		return p, e
	}
	files := append([]string(nil), hops[len(hops)-1].identities...)
	for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		files = append(files, filepath.Join(sshHome(), name))
	}
	haveKey := false
	for _, f := range files {
		_, statErr := os.Stat(f)
		haveKey = haveKey || statErr == nil
	}
	methods := map[string]string{"1": "password", "2": "key", "3": "agent", "password": "password", "key": "key", "agent": "agent"}
	preset := "1"
	if old.Auth == "agent" {
		preset = "3"
	} else if old.Auth == "key" || (old.Auth == "" && haveKey) {
		preset = "2"
	}
	for p.Auth == "" {
		s, e := w.ask(tr("Log in with 1) password  2) private key  3) ssh-agent", "登录方式 1) 密码  2) 私钥  3) ssh-agent"), preset)
		if e != nil {
			return p, e
		}
		p.Auth = methods[strings.ToLower(s)]
	}
	for p.Auth == "key" && p.Identity == "" && (!haveKey || old.Identity != "") {
		if p.Identity, e = w.ask(tr("Path of the private key", "私钥文件路径"), old.Identity); e != nil {
			return p, e
		}
		if _, statErr := os.Stat(expandHome(p.Identity)); statErr != nil {
			w.say("%v", statErr)
			p.Identity, old.Identity = "", ""
			haveKey = false
		}
	}
	for {
		s, e := w.ask(tr("Port of the gateway on the server", "网关在服务器上的端口"), strconv.Itoa(old.RemotePort))
		if e != nil {
			return p, e
		}
		if n, numErr := strconv.Atoi(s); numErr == nil && n > 0 && n < 65536 {
			p.RemotePort = n
			return p, nil
		}
	}
}

// scanHostKey 只取服务器的 ED25519 主机密钥，不登录。
func scanHostKey(r resolved) (ssh.PublicKey, error) {
	conn, e := net.DialTimeout("tcp", r.address, 15*time.Second)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(25 * time.Second))
	var key ssh.PublicKey
	_, _, _, e = ssh.NewClientConn(conn, r.address, &ssh.ClientConfig{
		User: r.user, HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error { key = k; return errors.New("scan only") },
	})
	if key == nil {
		return nil, fmt.Errorf(tr("cannot read the ED25519 host key of %s: %w", "读取 %s 的 ED25519 主机密钥失败：%w"), r.address, e)
	}
	return key, nil
}

// trustHost 在 known_hosts 没有这台主机时显示指纹，由用户核对后固定到配置里。
func (w *wizard) trustHost(p *Profile) error {
	hops, e := p.path()
	if e != nil {
		return e
	}
	if len(hops) > 1 {
		return nil // 经跳板机的主机按 known_hosts 校验
	}
	if _, algos, e := hostKeys(hops[0]); e == nil && len(algos) > 0 {
		return nil
	}
	key, e := scanHostKey(hops[0])
	if e != nil {
		return e
	}
	got := ssh.FingerprintSHA256(key)
	w.say(tr("Host key of %s: %s", "%s 的主机密钥：%s"), hops[0].address, got)
	s, e := w.ask(tr("Compare it with the one from the server's administrator. Type yes if it matches, or paste the expected fingerprint", "请与服务器管理员提供的指纹核对。一致请输入 yes，或直接粘贴管理员给的指纹"), "")
	if e != nil {
		return e
	}
	if s != got && !strings.EqualFold(s, "yes") && s != "是" {
		return wrongHost
	}
	p.Fingerprint = got
	return nil
}

// check 真正登录一次并读取模型列表，顺带判断网关是否需要 token。
func (w *wizard) check(p *Profile) error {
	if e := w.trustHost(p); e != nil {
		return e
	}
	var client *ssh.Client
	for attempt := 0; ; attempt++ {
		link, e := p.route(secrets{prompt: true, requireStore: true, update: attempt > 0})
		if e != nil {
			return e
		}
		w.say("%s", tr("Connecting…", "正在连接……"))
		c, closeAll, e := link.connect(context.Background())
		if e == nil {
			defer closeAll()
			client = c
			break
		}
		if !strings.Contains(e.Error(), "unable to authenticate") {
			return e
		}
		if p.Auth != "password" || attempt == 2 {
			return wrongLogin
		}
		w.say("%s", tr("The server rejected the password. Try again.", "服务器拒绝了这个密码，请重新输入。"))
	}
	token := ""
	for attempt := 0; ; attempt++ {
		models, status, e := remoteModels(client, p.RemotePort, token)
		if e == nil {
			w.say(tr("The gateway answers, %d models.", "网关可用，共 %d 个模型。"), len(models))
			return w.chooseModels(p, models)
		}
		if (status != 401 && status != 403) || attempt == 3 {
			return fmt.Errorf(tr("SSH works, but the gateway at 127.0.0.1:%d on the server does not: %w", "SSH 已连通，但服务器上 127.0.0.1:%d 的网关不可用：%w"), p.RemotePort, e)
		}
		w.say("%s", tr("The gateway needs a valid token.", "网关需要有效的 token。"))
		p.GatewayRequiresToken = true
		if token, e = p.secret("token", attempt > 0, true); e != nil {
			return e
		}
	}
}

// remoteModels 经 SSH 会话直接读取网关的模型列表，此时本机还没有转发端口。
func remoteModels(c *ssh.Client, port int, token string) ([]string, int, error) {
	client := http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return c.DialContext(ctx, "tcp", loopback(port))
	}}}
	req, e := http.NewRequest("GET", "http://"+loopback(port)+"/v1/models", nil)
	if e != nil {
		return nil, 0, e
	}
	authorize(req, token)
	res, e := client.Do(req)
	if e != nil {
		return nil, 0, e
	}
	defer res.Body.Close()
	var list struct{ Data []model }
	if res.StatusCode != 200 {
		return nil, res.StatusCode, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&list); e != nil {
		return nil, 200, e
	}
	var ids []string
	for _, m := range list.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil, 200, errors.New(tr("the model list is empty", "模型列表为空"))
	}
	return ids, 200, nil
}

func (w *wizard) chooseModels(p *Profile, ids []string) error {
	for i, id := range ids {
		w.say("  %2d) %s", i+1, id)
	}
	prefer := func(word string) string {
		for _, id := range ids {
			if strings.Contains(strings.ToLower(id), word) {
				return id
			}
		}
		return ids[0]
	}
	for _, q := range []struct {
		text, preset string
		out          *string
	}{
		{tr("Main model (number or ID)", "主模型（序号或 ID）"), prefer("sonnet"), &p.Model},
		{tr("Small, fast model (number or ID)", "快速小模型（序号或 ID）"), prefer("haiku"), &p.SmallModel},
	} {
		for *q.out == "" {
			s, e := w.ask(q.text, q.preset)
			if e != nil {
				return e
			}
			if n, numErr := strconv.Atoi(s); numErr == nil && n >= 1 && n <= len(ids) {
				s = ids[n-1]
			}
			for _, id := range ids {
				if id == s {
					*q.out = s
				}
			}
		}
	}
	return nil
}

// freePort 选一个本机端口，它和下一个端口（面板）都没有被占用，也没有被同目录的其他配置使用。
func freePort(path string) int {
	taken := map[int]bool{}
	others, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.json"))
	for _, file := range others {
		var p Profile
		if data, e := os.ReadFile(file); e == nil && file != path && json.Unmarshal(data, &p) == nil {
			taken[p.LocalPort], taken[p.panelPort()] = true, true
			for _, f := range p.Forwards {
				taken[f.LocalPort] = true
			}
		}
	}
	free := func(port int) bool {
		if taken[port] {
			return false
		}
		l, e := net.Listen("tcp4", loopback(port))
		if e == nil {
			l.Close()
		}
		return e == nil
	}
	for port := 13425; port < 13625; port += 2 {
		if free(port) && free(port+1) {
			return port
		}
	}
	return 13425
}

func (p Profile) save(path string) error {
	o := &object{values: map[string]json.RawMessage{}}
	o.set("ssh_address", p.Address)
	if p.User != "" {
		o.set("ssh_user", p.User)
	}
	if p.Fingerprint != "" {
		o.set("ssh_host_fingerprint", p.Fingerprint)
	}
	o.set("ssh_auth", p.Auth)
	if p.Identity != "" {
		o.set("ssh_identity_file", p.Identity)
	}
	o.set("local_port", p.LocalPort)
	o.set("remote_port", p.RemotePort)
	o.set("model", p.Model)
	o.set("small_model", p.SmallModel)
	o.set("gateway_requires_token", p.GatewayRequiresToken)
	o.set("panel_port", p.PanelPort)
	o.set("language", language())
	var b bytes.Buffer
	if e := json.Indent(&b, o.bytes(), "", "  "); e != nil {
		return e
	}
	b.WriteByte('\n')
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	return os.WriteFile(path, b.Bytes(), 0600)
}

// run 问完问题后实际连接一次；不成功时可以带着原来的回答重来。
func (w *wizard) run(path string) error {
	if systemChinese() {
		setLanguage("zh")
	}
	w.say("%s", tr("First-time setup. Press Enter to accept the value in brackets.", "首次设置。直接回车使用方括号里的值。"))
	p := Profile{RemotePort: 3425}
	for {
		var e error
		if p, e = w.questions(p); e != nil {
			return e
		}
		e = w.check(&p)
		if errors.Is(e, errInput) {
			return e
		}
		if e == nil {
			break
		}
		w.say(tr("That did not work: %v", "没有成功：%v"), e)
		again, e := w.confirm(tr("Answer the questions again? No saves the settings as they are", "重新填写？选否则按现有内容保存"), true)
		if e != nil {
			return e
		}
		if !again {
			break
		}
	}
	p.LocalPort = freePort(path)
	p.PanelPort = p.LocalPort + 1
	if e := p.save(path); e != nil {
		return e
	}
	w.say(tr("Saved to %s", "已保存到 %s"), path)
	return nil
}
