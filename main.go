package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func usageText() string {
	return tr(`magpie-link <command>

  init       create the configuration template and print its path
  setup      store the SSH password (and the gateway token)
  run        start forwarding and the panel in the foreground
  ui         open the panel in a browser (starts forwarding if needed)
  status     check the tunnel, the gateway and the remaining quota
  reconnect  make the running instance reconnect SSH now
  password   update the SSH password
  token      update the gateway token
  claude     start Claude Code in the current project; extra arguments pass through
  version    print the version

Messages are English by default. Set "language": "zh" in the configuration or MAGPIE_LINK_LANG=zh for Chinese.`, `magpie-link <命令>

  init       创建配置模板并打印路径
  setup      录入 SSH 密码（以及网关 token）
  run        前台启动转发和图形面板
  ui         在浏览器打开图形面板（未启动时先启动）
  status     检查隧道、网关和剩余额度
  reconnect  让正在运行的实例立即重连 SSH
  password   更新 SSH 密码
  token      更新网关 token
  claude     在当前项目启动 Claude Code，后面的参数原样传递
  version    打印版本号

默认输出英文。在配置里写 "language": "zh" 或设置 MAGPIE_LINK_LANG=zh 切换为中文。`)
}

func (p Profile) token() (string, error) {
	if p.GatewayRequiresToken {
		return p.secret("token", false, true)
	}
	return "", nil
}
func (p Profile) health(token string) error {
	client := http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequest("GET", "http://"+loopback(p.LocalPort)+"/v1/models", nil)
	if e != nil {
		return e
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	var m struct{ Data []struct{ ID string } }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&m) != nil || len(m.Data) == 0 || m.Data[0].ID == "" {
		return fmt.Errorf(tr("invalid model list (HTTP %d)", "模型列表无效（HTTP %d）"), res.StatusCode)
	}
	fmt.Printf(tr("Magpie is reachable, %d models listed.\n", "Magpie 可用，已读取 %d 个模型。\n"), len(m.Data))
	return nil
}

// status 依次报告隧道、网关和额度；面板或额度接口不存在时跳过对应部分。
func (p Profile) status() error {
	state := p.panelState()
	hasPanel := state != nil
	if hasPanel {
		names := map[string]string{phaseConnected: tr("connected", "已连接"), phaseConnecting: tr("connecting", "连接中"), phaseWaiting: tr("waiting to retry", "等待重试"), phaseStopped: tr("stopped", "已停止")}
		fmt.Printf(tr("Tunnel %s for %s; %d sessions, %d drops.\n", "隧道%s %s，累计连接 %d 次、中断 %d 次。\n"), names[state.Phase], time.Since(state.Since).Round(time.Second), state.Connects, state.Drops)
		if state.LastError != "" {
			fmt.Println(tr("Last problem: ", "最近一次问题：") + state.LastError)
		}
	}
	token, e := p.token()
	if e != nil {
		return e
	}
	if e = p.health(token); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var quotas struct{ Data []quota }
	if p.gatewayJSON(ctx, token, "/v1/magpie/quotas", &quotas) == nil {
		for _, q := range quotas.Data {
			fmt.Printf(tr("Quota: %s (%s)\n", "额度 %s（%s）\n"), q.Name, q.Plan)
			for _, w := range q.Windows {
				reset := ""
				if w.ResetsAt != nil {
					reset = w.ResetsAt.Local().Format(tr(", resets 01-02 15:04", "，01-02 15:04 重置"))
				}
				fmt.Printf(tr("  %-16s %3.0f%% left%s\n", "  %-16s 剩余 %3.0f%%%s\n"), w.Name, w.Remaining, reset)
			}
		}
	}
	if hasPanel {
		fmt.Println(tr("Panel: ", "图形面板：") + p.panelURL())
	}
	return nil
}

func run() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "help", "-h", "--help":
			fmt.Println(usageText())
			return nil
		case "version", "-v", "--version":
			fmt.Println("magpie-link " + version)
			return nil
		case "init":
			fmt.Println(path)
			return initialize(path)
		}
	}
	p, err := loadProfile(path)
	if err != nil {
		return err
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "status":
			return p.status()
		case "ui":
			if p.panelState() != nil {
				fmt.Println(p.panelURL())
				return openBrowser(p.panelURL())
			}
			e := p.serve(true)
			if !errors.Is(e, errBusy) {
				return e
			}
			// 端口已被占用：多半是后台实例刚启动、面板还没就绪，等它而不是报错。
			if !p.waitPanel(10 * time.Second) {
				return e
			}
			fmt.Println(p.panelURL())
			return openBrowser(p.panelURL())
		case "wait": // 供安装脚本使用：等后台实例的面板就绪
			if !p.waitPanel(20 * time.Second) {
				return errors.New(tr("the background instance did not come up in time; check its log", "后台实例没有及时就绪，请查看它的日志"))
			}
			return nil
		case "reconnect":
			req, _ := http.NewRequest("POST", p.panelURL()+"api/reconnect", nil)
			req.Header.Set("X-Magpie-Link", "1")
			res, e := (&http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}).Do(req)
			if e != nil {
				return fmt.Errorf(tr("no running instance found (it must be a version with the panel): %w", "没有找到正在运行的实例（需要已升级到带面板的版本）：%w"), e)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusNoContent {
				return fmt.Errorf(tr("the reconnect request was refused (HTTP %d)", "重连请求被拒绝（HTTP %d）"), res.StatusCode)
			}
			fmt.Println(tr("Reconnect requested. Check the result with status.", "已请求重连，可用 status 查看结果。"))
			return nil
		case "setup", "password":
			_, e := p.secret("password", os.Args[1] == "password", true)
			if e == nil && os.Args[1] == "setup" {
				_, e = p.token()
			}
			return e
		case "token":
			_, e := p.secret("token", true, true)
			return e
		case "claude":
			token, e := p.token()
			if e != nil {
				return e
			}
			if e := p.health(token); e != nil {
				return fmt.Errorf(tr("start the tunnel first: %w", "请先启动代理：%w"), e)
			}
			cmd := exec.Command("claude", os.Args[2:]...)
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if token == "" {
				token = "magpie"
			}
			cmd.Env = append(os.Environ(), "ANTHROPIC_BASE_URL=http://"+loopback(p.LocalPort), "ANTHROPIC_AUTH_TOKEN="+token)
			if p.Model != "" {
				cmd.Env = append(cmd.Env, "ANTHROPIC_MODEL="+p.Model, "ANTHROPIC_DEFAULT_SONNET_MODEL="+p.Model)
			}
			if p.SmallModel != "" {
				cmd.Env = append(cmd.Env, "ANTHROPIC_DEFAULT_HAIKU_MODEL="+p.SmallModel, "ANTHROPIC_SMALL_FAST_MODEL="+p.SmallModel)
			}
			signal.Ignore(os.Interrupt) // Ctrl-C 交给 Claude Code 自己处理
			e = cmd.Run()
			var exit *exec.ExitError
			if errors.As(e, &exit) {
				os.Exit(exit.ExitCode()) // 原样传递退出码，不额外报错
			}
			return e
		case "background":
			dir, e := os.UserCacheDir()
			if e != nil {
				return e
			}
			dir = filepath.Join(dir, "MagpieLink")
			if e = os.MkdirAll(dir, 0700); e != nil {
				return e
			}
			f, e := os.OpenFile(filepath.Join(dir, "forward.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
			if e != nil {
				return e
			}
			defer f.Close()
			log.SetOutput(f)
			if e := p.serve(false); e != nil {
				log.Print(e)
				return e
			}
			return nil
		case "run":
		default:
			return errors.New(tr("unknown command\n", "未知命令。\n") + usageText())
		}
	}
	return p.serve(false)
}

func (p Profile) serve(open bool) error {
	local := loopback(p.LocalPort)
	listener, e := net.Listen("tcp4", local)
	if e != nil {
		return busy{fmt.Errorf(tr("cannot listen on %s; an existing tunnel may be using it (versions without the panel need a reinstall after upgrading). Check with status: %w", "监听 %s 失败，旧隧道可能正在使用它（旧版本没有图形面板，升级后重新安装即可）。可运行 status 检查：%w"), local, e)}
	}
	defer listener.Close()
	secret, e := p.secret("password", false, false)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	t := newTunnel()
	t.renew = func() (*ssh.ClientConfig, error) {
		fresh, e := p.storedSecret("password")
		if e != nil {
			return nil, e
		}
		return p.config(fresh), nil
	}
	// 面板是附加功能：端口被占用时只提示，不影响转发。
	if l, e := net.Listen("tcp4", loopback(p.panelPort())); e != nil {
		log.Printf(tr("The panel did not start: %v", "图形面板未启动：%v"), e)
	} else {
		go (&panel{p: p, t: t, started: time.Now()}).serve(ctx, l)
		log.Print(tr("Panel: ", "图形面板：") + p.panelURL())
		if open {
			openBrowser(p.panelURL())
		}
	}
	go t.keepWarm(ctx, 2*time.Minute, func() error {
		res, e := gatewayClient.Get("http://" + local + "/")
		if e == nil {
			res.Body.Close()
		}
		return e
	})
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go t.forward(conn, loopback(p.RemotePort))
		}
	}()
	return t.supervise(ctx, p.Address, p.config(secret), time.Second)
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
