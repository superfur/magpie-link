package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/term"
)

func usageText() string {
	return tr(`magpie-link [-p profile] <command>

  install    set everything up for this user: commands, start at login, Claude Code; also upgrades.
             --gui adds CC GUI, --no-service skips starting at login
  uninstall  remove it again; the configuration is kept
  setup      first run: ask for the server, test the login and write the configuration;
             later: store what the login needs (SSH password or key passphrase, gateway token)
  start      start the tunnel in the background; the terminal can be closed
  stop       stop the background instance
  ui         open the panel in a browser (starts the tunnel in the background if needed)
  tray       show a tray icon for the running instance
  status     check the tunnel, the gateway and the remaining quota
  logs       show the end of the log; -f keeps following it
  disconnect close SSH and keep the panel available
  reconnect  reconnect SSH now, starting the local instance if needed
  password   update the SSH password
  token      update the gateway token
  env        print the environment variables that point other tools at the tunnel
  claude     start Claude Code in the current project (starts the tunnel if needed); extra arguments pass through
  ccgui      add this tunnel to CC GUI as its Claude Code channel and select it; "ccgui remove" takes it out
  init       only write a configuration template to edit by hand, and print its path
  run        run the tunnel in the foreground, for service managers and debugging
  version    print the version

Without a command in a terminal, magpie-link does the same as ui.
-p NAME uses NAME.json in the configuration folder instead of config.json, for a second tunnel.
Messages are English by default. Set "language": "zh" in the configuration or MAGPIE_LINK_LANG=zh for Chinese.`, `magpie-link [-p 配置名] <命令>

  install    为当前用户装好一切：命令、登录自启动、Claude Code；也用于升级。
             --gui 同时安装 CC GUI，--no-service 不设登录自启动
  uninstall  卸载，保留配置
  setup      首次运行：询问服务器信息，测试登录并写好配置；
             之后：录入登录所需的凭据（SSH 密码或密钥口令、网关 token）
  start      在后台启动隧道，终端可以关掉
  stop       停止后台实例
  ui         在浏览器打开图形面板（未启动时先在后台启动隧道）
  tray       为正在运行的实例显示托盘图标
  status     检查隧道、网关和剩余额度
  logs       显示日志末尾；加 -f 持续输出
  disconnect 关闭 SSH 并保留网页面板
  reconnect  立即重连 SSH，必要时启动本地实例
  password   更新 SSH 密码
  token      更新网关 token
  env        打印让其他工具指向隧道的环境变量
  claude     在当前项目启动 Claude Code（未启动时先启动隧道），后面的参数原样传递
  ccgui      把隧道加为 CC GUI 的 Claude Code 渠道并选用；ccgui remove 移除
  init       只写出供手动编辑的配置模板，并打印路径
  run        前台运行隧道，供服务管理器和调试使用
  version    打印版本号

在终端里不带命令运行时，效果与 ui 相同。
-p 名字 使用配置目录下的 名字.json 而不是 config.json，用于再开一条隧道。
默认输出英文。在配置里写 "language": "zh" 或设置 MAGPIE_LINK_LANG=zh 切换为中文。`)
}

func (p Profile) token() (string, error) {
	if p.GatewayRequiresToken {
		return p.secret("token", false, true)
	}
	return "", nil
}

// authorize 同时带上 OpenAI 风格和 Anthropic 风格的认证头，两类网关都能识别。
func authorize(req *http.Request, token string) {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("x-api-key", token)
	}
}

func (p Profile) health(token string) error {
	client := http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequest("GET", "http://"+loopback(p.LocalPort)+"/v1/models", nil)
	if e != nil {
		return e
	}
	authorize(req, token)
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	var m struct{ Data []struct{ ID string } }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&m) != nil || len(m.Data) == 0 || m.Data[0].ID == "" {
		return fmt.Errorf(tr("invalid model list (HTTP %d)", "模型列表无效（HTTP %d）"), res.StatusCode)
	}
	fmt.Printf(tr("The gateway is reachable, %d models listed.\n", "网关可用，已读取 %d 个模型。\n"), len(m.Data))
	return nil
}

// status 依次报告隧道、网关和额度；面板或额度接口不存在时跳过对应部分。
func (p Profile) status() error {
	state := p.panelState()
	hasPanel := state != nil
	if hasPanel {
		names := map[string]string{phaseDisconnected: tr("disconnected", "已断开"), phaseConnected: tr("connected", "已连接"), phaseConnecting: tr("connecting", "连接中"), phaseWaiting: tr("waiting to retry", "等待重试"), phaseStopped: tr("stopped", "已停止")}
		fmt.Printf(tr("Tunnel %s for %s; %d sessions, %d drops.\n", "隧道%s %s，累计连接 %d 次、中断 %d 次。\n"), names[state.Phase], time.Since(state.Since).Round(time.Second), state.Connects, state.Drops)
		if state.Phase == phaseDisconnected {
			fmt.Println(tr("Panel: ", "图形面板：") + p.panelURL())
			return nil
		}
		if state.LastError != "" {
			fmt.Println(tr("Last problem: ", "最近一次问题：") + state.LastError)
		}
	}
	token, e := p.token()
	if e != nil {
		return e
	}
	if e = p.health(token); e != nil {
		if !hasPanel {
			return errors.New(tr("the tunnel is not running; start it with magpie-link start", "隧道没有在运行，用 magpie-link start 启动"))
		}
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

// clientEnv 是让 Anthropic / OpenAI 兼容客户端指向隧道的环境变量。
func (p Profile) clientEnv(token string) [][2]string {
	if token == "" {
		token = "magpie-link" // 不要求 token 的网关也需要一个非空值，客户端才肯发请求
	}
	base := "http://" + loopback(p.LocalPort)
	env := [][2]string{{"ANTHROPIC_BASE_URL", base}, {"ANTHROPIC_AUTH_TOKEN", token}, {"OPENAI_BASE_URL", base + "/v1"}, {"OPENAI_API_KEY", token}}
	if p.Model != "" {
		env = append(env, [2]string{"ANTHROPIC_MODEL", p.Model}, [2]string{"ANTHROPIC_DEFAULT_SONNET_MODEL", p.Model})
	}
	if p.SmallModel != "" {
		env = append(env, [2]string{"ANTHROPIC_DEFAULT_HAIKU_MODEL", p.SmallModel}, [2]string{"ANTHROPIC_SMALL_FAST_MODEL", p.SmallModel})
	}
	return env
}

func run() error {
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "-p" || args[0] == "--profile") {
		if len(args) < 2 || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(args[1]) {
			return errors.New(tr("-p needs a profile name made of letters, digits, - and _", "-p 后面需要配置名，只能包含字母、数字、- 和 _"))
		}
		profileName, args = args[1], args[2:]
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	// 不带命令：人在终端里（或双击）运行时打开面板，服务管理器启动时保持前台运行。
	interactive := term.IsTerminal(int(os.Stdin.Fd()))
	command := "run"
	if len(args) > 0 {
		command = args[0]
	} else if interactive {
		command = "ui"
	}
	switch command {
	case "help", "-h", "--help":
		fmt.Println(usageText())
		return nil
	case "version", "-v", "--version":
		fmt.Println("magpie-link " + version)
		return nil
	case "has-tray": // 供安装脚本判断这个构建是否带托盘
		if !hasTray {
			os.Exit(1)
		}
		return nil
	case "init":
		fmt.Println(path)
		return initialize(path)
	case "logs":
		return showLog(len(args) > 1 && args[1] == "-f")
	case "uninstall":
		if e := managedElsewhere(); e != nil {
			return e
		}
		return uninstall(path)
	}
	var options installOptions
	if command == "install" {
		if err = managedElsewhere(); err != nil {
			return err
		}
		if options, err = parseInstall(args[1:]); err != nil {
			return err
		}
	}
	configured := false
	var w *wizard
	if interactive {
		w = newWizard()
		switch command {
		case "setup", "install", "start", "ui", "claude":
			if needsSetup(path) {
				if e := w.run(path); e != nil {
					return e
				}
				configured = true
			}
		}
	}
	p, err := loadProfile(path)
	if err != nil {
		return err
	}
	switch command {
	case "install":
		return p.install(path, w, options)
	case "run":
		return p.serve(false)
	case "status":
		return p.status()
	case "tray":
		return runTray(p, path)
	case "start", "ui":
		if e := p.start(path); e != nil {
			return e
		}
		fmt.Println(tr("Running in the background; this terminal can be closed. Stop it with magpie-link stop.", "已在后台运行，可以关掉这个终端。停止请运行 magpie-link stop。"))
		fmt.Println(tr("Panel: ", "图形面板：") + p.panelURL())
		if command == "start" {
			return nil
		}
		return p.showPanel()
	case "stop":
		running, e := p.stop()
		if e != nil {
			return e
		}
		if running {
			fmt.Println(tr("Stopped.", "已停止。"))
		} else {
			fmt.Println(tr("No instance is running.", "没有正在运行的实例。"))
		}
		return nil
	case "wait": // 供安装脚本使用：等后台实例的面板就绪
		if !p.waitPanel(20 * time.Second) {
			return errors.New(tr("the background instance did not come up in time; check its log", "后台实例没有及时就绪，请查看它的日志"))
		}
		return nil
	case "disconnect":
		if e := p.requestControl(command); e != nil {
			return e
		}
		fmt.Println(tr("Disconnected. Panel: ", "已断开。面板：") + p.panelURL())
		return nil
	case "reconnect":
		if e := p.reconnect(path); e != nil {
			return e
		}
		fmt.Println(tr("Reconnect requested. Check the result with status.", "已请求重连，可用 status 查看结果。"))
		return nil
	case "setup":
		if configured {
			return nil
		}
		if _, e := p.route(secrets{prompt: true, requireStore: true}); e != nil {
			return e
		}
		_, e := p.token()
		return e
	case "password":
		if p.Auth == "key" || p.Auth == "agent" {
			return errors.New(tr("ssh_auth is not password; there is no SSH password to update", "ssh_auth 不是 password，没有需要更新的 SSH 密码"))
		}
		_, e := p.route(secrets{prompt: true, update: true, requireStore: true})
		return e
	case "token":
		_, e := p.secret("token", true, true)
		return e
	case "env":
		token, e := p.token()
		if e != nil {
			return e
		}
		for _, kv := range p.clientEnv(token) {
			if runtime.GOOS == "windows" {
				fmt.Printf("$env:%s = '%s'\n", kv[0], kv[1])
			} else {
				fmt.Printf("export %s='%s'\n", kv[0], kv[1])
			}
		}
		return nil
	case "claude":
		claude, e := ensureClaude(w)
		if e != nil {
			return e
		}
		token, e := p.token()
		if e != nil {
			return e
		}
		if p.health(token) != nil {
			fmt.Fprintln(os.Stderr, tr("Starting the tunnel…", "正在启动隧道……"))
			if e = p.start(path); e != nil {
				return e
			}
			if e = p.waitConnected(40 * time.Second); e != nil {
				return e
			}
			if e = p.health(token); e != nil {
				return fmt.Errorf(tr("the tunnel is connected, but the gateway does not answer: %w", "隧道已连接，但网关没有应答：%w"), e)
			}
		}
		onBun, restored, e := checkBunClaude()
		if e != nil {
			return e
		}
		if restored {
			fmt.Fprintln(os.Stderr, claudeRestored())
		}
		cmd := exec.Command(claude, args[1:]...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = os.Environ()
		if onBun {
			cmd.Env = append(cmd.Env, "DISABLE_AUTOUPDATER=1")
		}
		for _, kv := range p.clientEnv(token) {
			if kv[0] != "OPENAI_BASE_URL" && kv[0] != "OPENAI_API_KEY" {
				cmd.Env = append(cmd.Env, kv[0]+"="+kv[1])
			}
		}
		signal.Ignore(os.Interrupt) // Ctrl-C 交给 Claude Code 自己处理
		e = cmd.Run()
		var exit *exec.ExitError
		if errors.As(e, &exit) {
			os.Exit(exit.ExitCode()) // 原样传递退出码，不额外报错
		}
		return e
	case "ccgui":
		mode, withToken := ccguiInstall, false
		for _, arg := range args[1:] {
			switch arg {
			case "remove":
				mode = ccguiRemove
			case "--with-token":
				withToken = true
			default:
				return errors.New(tr("usage: magpie-link ccgui [remove] [--with-token]", "用法：magpie-link ccgui [remove] [--with-token]"))
			}
		}
		if _, e := p.syncCcgui(path, mode, withToken); e != nil {
			return e
		}
		if mode == ccguiRemove {
			fmt.Println(tr("The channel is no longer in CC GUI, and the background instance will not add it again. Run magpie-link ccgui to bring it back.", "已从 CC GUI 移除渠道，后台实例不会再自动添加。需要时运行 magpie-link ccgui 恢复。"))
		} else {
			fmt.Println(tr("CC GUI now uses this tunnel for Claude Code. Restart CC GUI if the channel does not show up.", "CC GUI 的 Claude Code 已改用这条隧道。渠道没有出现时重启一次 CC GUI。"))
		}
		return nil
	case "background":
		detachConsole()
		file, e := logFile()
		if e != nil {
			return e
		}
		if info, e := os.Stat(file); e == nil && info.Size() > 5<<20 {
			os.Rename(file, file+".old") // 只留一份旧日志
		}
		f, e := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return e
		}
		defer f.Close()
		log.SetOutput(f)
		idle := len(args) > 1 && args[1] == "--idle"
		if e := p.serve(idle); e != nil {
			log.Print(e)
			return e
		}
		return nil
	}
	return errors.New(tr("unknown command\n", "未知命令。\n") + usageText())
}

func (p Profile) requestControl(command string) error {
	req, _ := http.NewRequest("POST", p.panelURL()+"api/"+command, nil)
	req.Header.Set("X-Magpie-Link", "1")
	res, e := (&http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}).Do(req)
	if e != nil {
		return fmt.Errorf(tr("no running instance found: %w", "没有找到正在运行的实例：%w"), e)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf(tr("the connection request was refused (HTTP %d)", "操作被拒绝（HTTP %d）"), res.StatusCode)
	}
	return nil
}

func (p Profile) reconnect(path string) error {
	err := p.requestControl("reconnect")
	var networkErr *net.OpError
	if !errors.As(err, &networkErr) || networkErr.Op != "dial" {
		return err
	}
	// Wait for the control request before attempting SSH, even with no disconnect marker.
	if err := p.launch(path, true); err != nil {
		return err
	}
	return p.requestControl("reconnect")
}

func (p Profile) serve(idle bool) error {
	local := loopback(p.LocalPort)
	listener, e := net.Listen("tcp4", local)
	if e != nil {
		return busy{fmt.Errorf(tr("cannot listen on %s; another tunnel may be using it. Check with status: %w", "监听 %s 失败，可能已有隧道在使用它。可运行 status 检查：%w"), local, e)}
	}
	defer listener.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	t := newTunnel()
	t.renew = func() (dialFunc, error) {
		fresh, e := p.route(secrets{})
		if e != nil {
			return nil, e
		}
		return fresh.connect, nil
	}
	if p.notifications() {
		t.notify = notify
	}
	var hops []string
	path, e := configPath()
	if e != nil {
		return e
	}
	routePath, _ := p.path()
	for _, h := range routePath {
		hops = append(hops, h.address)
	}
	control := &connection{ctx: ctx, t: t, marker: path + ".disconnected", run: func(session context.Context) error {
		link, e := p.route(secrets{prompt: true})
		if e != nil {
			return e
		}
		return t.supervise(session, link.connect, time.Second)
	}}
	if idle {
		control.offline()
	} else if e := control.restore(); e != nil {
		return e
	}
	defer func() { control.mu.Lock(); defer control.mu.Unlock(); control.stop() }()
	// 面板是附加功能：端口被占用时只提示，不影响转发。
	if l, e := net.Listen("tcp4", loopback(p.panelPort())); e != nil {
		if idle {
			return fmt.Errorf(tr("cannot start the panel for reconnect: %w", "无法启动用于重连的面板：%w"), e)
		}
		log.Printf(tr("The panel did not start: %v", "图形面板未启动：%v"), e)
	} else {
		go (&panel{p: p, t: t, started: time.Now(), hops: hops, control: control.set, quit: cancel}).serve(ctx, l)
		log.Print(tr("Panel: ", "图形面板：") + p.panelURL())
	}
	go p.keepCcgui(ctx, path)
	go t.keepWarm(ctx, 2*time.Minute, func() error {
		res, e := gatewayClient.Get("http://" + local + "/")
		if e == nil {
			res.Body.Close()
		}
		return e
	})
	accept := func(l net.Listener, target string) {
		for {
			conn, e := l.Accept()
			if e != nil {
				return
			}
			go t.forward(conn, target)
		}
	}
	go accept(listener, loopback(p.RemotePort))
	for _, f := range p.Forwards { // 额外转发是附加功能：端口被占用时只提示
		l, e := net.Listen("tcp4", loopback(f.LocalPort))
		if e != nil {
			log.Printf(tr("Forward %d -> %s did not start: %v", "转发 %d -> %s 未启动：%v"), f.LocalPort, f.Remote, e)
			continue
		}
		defer l.Close()
		go accept(l, f.Remote)
	}
	<-ctx.Done()
	return nil
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		if len(os.Args) == 1 && ownsConsole() { // 双击启动：留住窗口，让人看到原因
			fmt.Fprint(os.Stderr, tr("Press Enter to close this window.", "按回车键关闭窗口。"))
			fmt.Scanln()
		}
		os.Exit(1)
	}
}
