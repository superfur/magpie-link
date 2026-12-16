package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// logFile 返回后台实例的日志路径，并确保目录存在。
func logFile() (string, error) {
	dir, e := os.UserCacheDir()
	if runtime.GOOS == "darwin" { // macOS 会清理缓存目录，日志有专门的位置
		dir, e = os.UserHomeDir()
		dir = filepath.Join(dir, "Library", "Logs")
	}
	if e != nil {
		return "", e
	}
	dir = filepath.Join(dir, "MagpieLink")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	return filepath.Join(dir, "forward.log"), nil
}

// lastLine 返回日志的最后一行，启动失败时直接告诉用户原因。
func lastLine(file string) string {
	data, e := os.ReadFile(file)
	if e != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// launch 启动一个脱离终端的后台实例，等它的面板就绪。关掉终端不影响它。
func (p Profile) launch(path string, idle bool) error {
	exe, e := program()
	if e != nil {
		return e
	}
	file, e := logFile()
	if e != nil {
		return e
	}
	args := []string{"background"}
	if idle {
		args = append(args, "--idle")
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "MAGPIE_LINK_CONFIG="+path)
	cmd.Dir = filepath.Dir(path) // 不占住用户当前的项目目录
	cmd.SysProcAttr = backgroundProcessAttrs()
	if e = cmd.Start(); e != nil {
		return fmt.Errorf(tr("could not start the local instance: %w", "无法启动本地实例：%w"), e)
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	ended := false
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		if p.panelState() != nil {
			return nil
		}
		select {
		case <-exited:
			// 可能是另一个实例抢先启动了：再等一小会儿它的面板。
			exited, ended = nil, true
			if soon := time.Now().Add(3 * time.Second); soon.Before(deadline) {
				deadline = soon
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	if ended {
		return fmt.Errorf(tr("the local instance exited: %s (log: %s)", "本地实例已退出：%s（日志：%s）"), lastLine(file), file)
	}
	return fmt.Errorf(tr("the local instance did not start its panel; check the configured ports and the log: %s", "本地实例未能启动面板，请检查配置的端口和日志：%s"), file)
}

// start 确保后台实例在运行。后台进程不能提问，所以缺少的凭据先在这里录入。
func (p Profile) start(path string) error {
	if p.panelState() != nil {
		return nil
	}
	if _, e := p.route(secrets{prompt: true, requireStore: true}); e != nil {
		return e
	}
	if _, e := p.token(); e != nil {
		return e
	}
	if startService(path) && p.waitPanel(10*time.Second) {
		return nil
	}
	return p.launch(path, false)
}

// waitConnected 等待正在运行的实例连上 SSH；需要人工处理时立即返回原因。
func (p Profile) waitConnected(limit time.Duration) error {
	last := tr("the tunnel did not connect in time", "隧道没有及时连上")
	for deadline := time.Now().Add(limit); ; time.Sleep(200 * time.Millisecond) {
		if s := p.panelState(); s != nil {
			switch s.Phase {
			case phaseConnected:
				return nil
			case phaseDisconnected:
				return errors.New(tr("the tunnel was disconnected by hand; run magpie-link reconnect to resume", "隧道已被手动断开，请运行 magpie-link reconnect 恢复"))
			case phaseStopped:
				return errors.New(s.LastError)
			}
			if s.LastError != "" {
				last = s.LastError
			}
		}
		if time.Now().After(deadline) {
			return errors.New(last)
		}
	}
}

// stop 让正在运行的实例退出，并等它释放端口。返回之前是否有实例在运行。
func (p Profile) stop() (bool, error) {
	if p.panelState() == nil {
		return false, nil
	}
	if e := p.requestControl("stop"); e != nil {
		return true, e
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if p.panelState() == nil {
			return true, nil
		}
	}
	return true, errors.New(tr("the instance is still running", "实例仍在运行"))
}
