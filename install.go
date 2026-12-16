package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// 各系统只有登记自启动、PATH 这类事情不同，放在内嵌的小脚本里；步骤、提问和提示文字三个系统共用这里的代码。
//
//go:embed package/platform.ps1 package/platform.sh package/MagpieLinkLauncher.psd1 package/MagpieLinkLauncher.psm1
var platformFiles embed.FS

// errNoService 表示这台电脑没有可用的登录自启动机制，例如没有 systemd 的容器。
var errNoService = errors.New("no service manager")

// program 是启动后台实例时使用的程序；刚安装完时换成安装好的那一份。
var program = os.Executable

// installedProgram 是 install 放置程序的位置。
func installedProgram() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "MagpieLink", "magpie-link.exe")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", "magpie-link")
}

func platform(action string, service bool) error {
	dir, e := os.MkdirTemp("", "magpie-link-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	entries, e := platformFiles.ReadDir("package")
	if e != nil {
		return e
	}
	for _, entry := range entries {
		data, e := platformFiles.ReadFile("package/" + entry.Name())
		if e != nil {
			return e
		}
		if strings.HasSuffix(entry.Name(), ".sh") { // 在 Windows 上检出并交叉编译时可能带 CRLF
			data = bytes.ReplaceAll(data, []byte("\r"), nil)
		}
		if e = os.WriteFile(filepath.Join(dir, entry.Name()), data, 0600); e != nil {
			return e
		}
	}
	mode := "service"
	if !service {
		mode = "commands"
	}
	cmd := exec.Command("sh", filepath.Join(dir, "platform.sh"), action, mode)
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, "platform.ps1"), action, mode)
	}
	source, e := os.Executable()
	if e != nil {
		return e
	}
	cmd.Env = append(os.Environ(), "MAGPIE_LINK_SOURCE="+source)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	e = cmd.Run()
	var exit *exec.ExitError
	if errors.As(e, &exit) && exit.ExitCode() == 3 {
		return errNoService
	}
	return e
}

type installOptions struct{ gui, service bool }

func parseInstall(args []string) (installOptions, error) {
	o := installOptions{service: true}
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "--gui":
			o.gui = true
		case "--no-service", "-commandsonly": // 后者是 1.1 的 install.cmd 用过的写法
			o.service = false
		default:
			return o, errors.New(tr("usage: magpie-link install [--gui] [--no-service]", "用法：magpie-link install [--gui] [--no-service]"))
		}
	}
	return o, nil
}

// managedElsewhere 挡住 install 不该接管的情况。
func managedElsewhere() error {
	if profileName != "" || os.Getenv("MAGPIE_LINK_CONFIG") != "" {
		return errors.New(tr("install works with the default configuration; run other configurations with magpie-link -p NAME start", "install 只用于默认配置；其他配置请用 magpie-link -p 名字 start 启动"))
	}
	if exe, e := os.Executable(); e == nil {
		if real, e := filepath.EvalSymlinks(exe); e == nil && strings.Contains(real, "/Cellar/") {
			return errors.New(tr("this copy belongs to Homebrew; run magpie-link setup and brew services start magpie-link instead", "这份程序由 Homebrew 管理；请改用 magpie-link setup 和 brew services start magpie-link"))
		}
	}
	return nil
}

// install 在三个系统上步骤相同：凭据、程序和命令、自启动、连接检查、Claude Code、可选的 CC GUI。
func (p Profile) install(path string, w *wizard, o installOptions) error {
	if _, e := p.route(secrets{prompt: true, requireStore: true}); e != nil {
		return e
	}
	if _, e := p.token(); e != nil {
		return e
	}
	p.stop() // 1.1 及更早的实例不认识这个请求，由平台脚本结束
	fmt.Println(tr("Installing for this user…", "正在为当前用户安装……"))
	e := platform("install", o.service)
	onDemand := !o.service || errors.Is(e, errNoService)
	if e != nil && !errors.Is(e, errNoService) {
		return fmt.Errorf(tr("the installation did not finish: %w", "安装没有完成：%w"), e)
	}
	program = func() (string, error) { return installedProgram(), nil }
	if onDemand || !p.waitPanel(20*time.Second) {
		if e := p.launch(path, false); e != nil {
			return e
		}
	}
	connected := p.waitConnected(40 * time.Second)
	if _, e := findClaude(); e != nil && w != nil {
		if _, e := ensureClaude(w); e != nil {
			fmt.Println(e)
		}
	}
	if o.gui {
		if e := platform("ccgui", o.service); e != nil {
			fmt.Fprintln(os.Stderr, tr("CC GUI was not set up; the tunnel itself is installed.", "CC GUI 没有装好；隧道本身已安装。"))
		}
	}
	fmt.Println()
	if connected != nil {
		fmt.Println(tr("Installed, but the tunnel is not connected yet: ", "已安装，但隧道还没连上：") + connected.Error())
	} else {
		fmt.Println(tr("Installed and connected.", "已安装并连接。"))
	}
	if onDemand {
		fmt.Println(tr("It runs in the background now. It does not start at login; ml starts it when needed.", "它正在后台运行。登录后不会自动启动，运行 ml 时会按需启动。"))
	} else {
		fmt.Println(tr("It runs in the background and starts by itself at every login. This terminal can be closed.", "它在后台运行，每次登录后自动启动。可以关掉这个终端。"))
	}
	fmt.Println(tr(`Open a new terminal and use:
  ml                      start Claude Code in the current folder
  ml-reconnect            open a fresh SSH session
  magpie-link ui          open the panel
  magpie-link status      check the tunnel and the quota
  magpie-link logs        show the log
  magpie-link uninstall   remove it again`, `打开一个新终端即可使用：
  ml                      在当前目录启动 Claude Code
  ml-reconnect            重新建立 SSH 连接
  magpie-link ui          打开面板
  magpie-link status      检查隧道和额度
  magpie-link logs        查看日志
  magpie-link uninstall   卸载`))
	if connected == nil && canOpenBrowser() {
		openBrowser(p.panelURL())
	}
	return nil
}

func uninstall(path string) error {
	if p, e := loadProfile(path); e == nil {
		p.stop()
	}
	if e := platform("uninstall", true); e != nil {
		return e
	}
	fmt.Println(tr("Uninstalled. Your configuration and stored credentials were kept: ", "已卸载。配置和已保存的凭据仍保留：") + filepath.Dir(path))
	return nil
}

// startService 用已登记的自启动服务来启动，这样崩溃后仍由系统拉起。没有安装服务时返回 false。
func startService(path string) bool {
	if profileName != "" || os.Getenv("MAGPIE_LINK_CONFIG") != "" {
		return false
	}
	exe, e := program()
	if e != nil || !sameFile(exe, installedProgram()) {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("schtasks.exe", "/Run", "/TN", "MagpieLink")
		cmd.SysProcAttr = hiddenProcessAttrs()
	case "darwin":
		cmd = exec.Command("launchctl", "kickstart", fmt.Sprintf("gui/%d/local.magpie-link", os.Getuid()))
	default:
		cmd = exec.Command("systemctl", "--user", "start", "magpie-link.service")
	}
	return cmd.Run() == nil
}

func sameFile(a, b string) bool {
	x, e1 := os.Stat(a)
	y, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && os.SameFile(x, y)
}

// canOpenBrowser 判断这里能不能打开用户看得见的浏览器；SSH 登录的终端和没有桌面的 Linux 不能。
func canOpenBrowser() bool {
	if os.Getenv("SSH_CONNECTION") != "" {
		return false
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return true
	}
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		_, e := exec.LookPath("explorer.exe")
		return e == nil
	}
	_, e := exec.LookPath("xdg-open")
	return e == nil && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "")
}

// showPanel 打开面板；没有浏览器时在终端里显示同样的状态，并说明怎样从自己的电脑访问面板。
func (p Profile) showPanel() error {
	if canOpenBrowser() {
		return openBrowser(p.panelURL())
	}
	who, host := "user", "this-host"
	if u, e := user.Current(); e == nil {
		who = u.Username[strings.LastIndex(u.Username, `\`)+1:] // Windows 上是 域\账号
	}
	if h, e := os.Hostname(); e == nil {
		host = h
	}
	fmt.Printf(tr("There is no browser here. To see the panel, run this on your own computer, then open the address above:\n  ssh -L %d:127.0.0.1:%d %s@%s\n\n", "这里没有浏览器。想看面板时，在自己的电脑上运行下面的命令，再打开上面的地址：\n  ssh -L %d:127.0.0.1:%d %s@%s\n\n"), p.panelPort(), p.panelPort(), who, host)
	if e := p.waitConnected(30 * time.Second); e != nil {
		return e
	}
	return p.status()
}

// showLog 打印日志末尾；follow 时继续输出新内容，直到 Ctrl-C。
func showLog(follow bool) error {
	file, e := logFile()
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, file)
	f, e := os.Open(file)
	if errors.Is(e, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, tr("The log is empty so far.", "目前还没有日志。"))
		return nil
	}
	if e != nil {
		return e
	}
	defer f.Close()
	data, e := io.ReadAll(f)
	if e != nil {
		return e
	}
	lines := strings.SplitAfter(string(data), "\n")
	fmt.Print(strings.Join(lines[max(0, len(lines)-51):], ""))
	for follow {
		time.Sleep(500 * time.Millisecond)
		if _, e = io.Copy(os.Stdout, f); e != nil {
			return e
		}
	}
	return nil
}
