package main

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	wrongHost  error = &message{"the SSH host fingerprint does not match, verify it with the server operator", "SSH 网关指纹不匹配，请向服务器提供方核实"}
	wrongLogin error = &message{"the server rejected the login, run magpie-link password to update the password", "服务器拒绝登录，请运行 magpie-link password 更新密码"}
)

const (
	phaseConnecting = "connecting" // 正在握手
	phaseConnected  = "connected"  // 可转发
	phaseWaiting    = "waiting"    // 等待自动重试
	phaseStopped    = "stopped"    // 需要人工处理后重连
	manualReconnect = "manual"
	maxEvents       = 200
)

func (p Profile) config(password string) *ssh.ClientConfig {
	return &ssh.ClientConfig{User: p.User, Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyAlgorithms: []string{ssh.KeyAlgoED25519}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if ssh.FingerprintSHA256(key) != p.Fingerprint {
			return wrongHost
		}
		return nil
	}}
}

type event struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// tunnelState 是面板和 status 命令看到的隧道快照。
type tunnelState struct {
	Phase     string     `json:"phase"`
	Since     time.Time  `json:"since"`
	LastError string     `json:"last_error"`
	RetryAt   *time.Time `json:"retry_at"`
	Connects  int        `json:"connects"`
	Drops     int        `json:"drops"`
	Conns     int64      `json:"active_conns"`
	Up        int64      `json:"bytes_up"`
	Down      int64      `json:"bytes_down"`
	Events    []event    `json:"events"`
}

// tunnel 的零值可直接使用：没有 kick 通道时不支持手动重连，遇到认证类错误直接返回。
type tunnel struct {
	active          atomic.Pointer[ssh.Client]
	kick            chan struct{}                     // 手动重连请求
	renew           func() (*ssh.ClientConfig, error) // 停止后重连前重新读取凭据
	conns, up, down atomic.Int64
	dials, stalls   atomic.Int64 // 发起过的转发次数；连续开通道超时的次数
	mu              sync.Mutex
	state           tunnelState
}

func newTunnel() *tunnel { return &tunnel{kick: make(chan struct{}, 1)} }

func (t *tunnel) reconnect() {
	select {
	case t.kick <- struct{}{}:
	default:
	}
}

func (t *tunnel) snapshot() tunnelState {
	t.mu.Lock()
	s := t.state
	s.Events = append([]event(nil), s.Events...)
	t.mu.Unlock()
	s.Conns, s.Up, s.Down = t.conns.Load(), t.up.Load(), t.down.Load()
	return s
}

func (t *tunnel) enter(phase string, change func(*tunnelState)) {
	t.mu.Lock()
	t.state.Phase, t.state.Since, t.state.RetryAt = phase, time.Now(), nil
	if change != nil {
		change(&t.state)
	}
	t.mu.Unlock()
}

func (t *tunnel) logf(format string, a ...any) {
	text := fmt.Sprintf(format, a...)
	log.Print(text)
	t.mu.Lock()
	t.state.Events = append(t.state.Events, event{time.Now(), text})
	if n := len(t.state.Events); n > maxEvents {
		t.state.Events = append([]event(nil), t.state.Events[n-maxEvents:]...)
	}
	t.mu.Unlock()
}

func connect(ctx context.Context, address string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	d := net.Dialer{Timeout: 15 * time.Second}
	conn, e := d.DialContext(ctx, "tcp", address)
	if e != nil {
		return nil, e
	}
	conn.SetDeadline(time.Now().Add(25 * time.Second))
	c, ch, r, e := ssh.NewClientConn(conn, address, cfg)
	if e != nil {
		conn.Close()
		return nil, e
	}
	conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, ch, r), nil
}

// monitor 阻塞到连接不可用为止，返回中断原因；ctx 取消时返回空串。
func monitor(ctx context.Context, c *ssh.Client, kick <-chan struct{}) string {
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	closed := func(e error) string {
		if e == nil || errors.Is(e, io.EOF) {
			return tr("the server closed the connection", "服务器关闭了连接")
		}
		return fmt.Sprintf(tr("connection lost (%v)", "连接断开（%v）"), e)
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ""
		case e := <-done:
			return closed(e)
		case <-kick:
			return manualReconnect
		case <-ticker.C:
		}
		reply := make(chan error, 1)
		go func() { _, _, e := c.SendRequest("keepalive@openssh.com", true, nil); reply <- e }()
		select {
		case <-ctx.Done():
			return ""
		case e := <-done:
			return closed(e)
		case <-kick:
			return manualReconnect
		case e := <-reply:
			if e != nil {
				return fmt.Sprintf(tr("keepalive failed (%v)", "保活请求失败（%v）"), e)
			}
		case <-time.After(10 * time.Second):
			return tr("no keepalive reply within 10 seconds", "保活 10 秒无响应")
		}
	}
}

func (t *tunnel) supervise(ctx context.Context, address string, cfg *ssh.ClientConfig, minDelay time.Duration) error {
	delay := minDelay
	for ctx.Err() == nil {
		t.enter(phaseConnecting, nil)
		c, e := connect(ctx, address, cfg)
		if ctx.Err() != nil {
			if c != nil {
				c.Close()
			}
			break
		}
		if e == nil {
			select { // 握手期间的重连请求已经被这次新连接满足
			case <-t.kick:
			default:
			}
			since, tried, got := time.Now(), t.dials.Load(), t.down.Load()
			t.stalls.Store(0)
			t.active.Store(c)
			t.enter(phaseConnected, func(s *tunnelState) { s.Connects++; s.LastError = "" })
			t.logf("%s", tr("SSH connected", "SSH 已连接"))
			reason := monitor(ctx, c, t.kick)
			t.active.Store(nil)
			c.Close()
			if ctx.Err() != nil {
				break
			}
			if reason == manualReconnect {
				t.logf("%s", tr("Reconnect requested, opening a new SSH session", "收到重连请求，正在重新建立 SSH 连接"))
				delay = minDelay
				continue
			}
			if time.Since(since) > time.Minute {
				delay = minDelay
			}
			// 有的 SSH 入口连不上目标端口时不是拒绝通道，而是直接断开整条会话。
			if t.dials.Load() > tried && t.down.Load() == got {
				reason += tr("; no request was answered by the remote Magpie in this session, check that it is running on the server", "；这次会话里没有请求得到远端 Magpie 的应答，请检查服务器上的 Magpie 是否在运行")
			}
			t.mu.Lock()
			t.state.Drops++
			t.state.LastError = reason
			t.mu.Unlock()
			t.logf(tr("Disconnected: %s; retrying in %s", "连接中断：%s，%s 后重试"), reason, delay)
		} else {
			var fatal error
			if errors.Is(e, wrongHost) {
				fatal = wrongHost
			} else if strings.Contains(e.Error(), "unable to authenticate") {
				fatal = wrongLogin
			}
			if fatal != nil {
				if t.kick == nil {
					return fatal
				}
				t.enter(phaseStopped, func(s *tunnelState) { s.LastError = fatal.Error() })
				t.logf(tr("Stopped retrying: %v. Fix it, then press Reconnect in the panel or restart", "已停止重试：%v。处理后在面板点击「重连」或重启程序"), fatal)
				select {
				case <-ctx.Done():
					return nil
				case <-t.kick:
				}
				if t.renew != nil {
					if fresh, e := t.renew(); e == nil {
						cfg = fresh
					} else {
						t.logf(tr("Cannot read the stored credential: %v", "读取凭据失败：%v"), e)
					}
				}
				delay = minDelay
				continue
			}
			t.mu.Lock()
			t.state.LastError = e.Error()
			t.mu.Unlock()
			t.logf(tr("Connection failed: %v; retrying in %s", "连接失败：%v，%s 后重试"), e, delay)
		}
		retry := time.Now().Add(delay)
		t.enter(phaseWaiting, func(s *tunnelState) { s.RetryAt = &retry })
		select {
		case <-ctx.Done():
			return nil
		case <-t.kick:
			delay = minDelay
			continue
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
	}
	return nil
}

// client 返回当前 SSH 会话；重连进行中时最多等待 wait，让新请求不至于立刻失败。
func (t *tunnel) client(wait time.Duration) *ssh.Client {
	deadline := time.Now().Add(wait)
	for {
		if c := t.active.Load(); c != nil {
			return c
		}
		t.mu.Lock()
		phase := t.state.Phase
		t.mu.Unlock()
		if phase == phaseStopped || phase == "" || !time.Now().Before(deadline) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// keepWarm 在隧道连着却整段时间没有流量时触发一次探测。
// 有些 SSH 入口只把通道数据算作活动，空闲几分钟就断开会话，SSH 层的保活挡不住。
// 探测结果变化时记一条事件：隧道连着但远端网关不应答的情况能在日志里看出来。
func (t *tunnel) keepWarm(ctx context.Context, every time.Duration, probe func() error) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	seen, failing := int64(-1), false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if total := t.up.Load() + t.down.Load(); total == seen && t.active.Load() != nil {
			e := probe()
			if e != nil && !failing {
				t.logf(tr("Idle check: the remote Magpie did not answer (%v)", "空闲探测：远端 Magpie 没有应答（%v）"), e)
			} else if e == nil && failing {
				t.logf("%s", tr("Idle check: the remote Magpie answers again", "空闲探测：远端 Magpie 恢复应答"))
			}
			failing = e != nil
		}
		seen = t.up.Load() + t.down.Load()
	}
}

type counted struct {
	io.Writer
	n *atomic.Int64
}

func (c counted) Write(p []byte) (int, error) {
	n, e := c.Writer.Write(p)
	c.n.Add(int64(n))
	return n, e
}

func (t *tunnel) forward(src net.Conn, target string) {
	defer src.Close()
	c := t.client(10 * time.Second)
	if c == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	t.dials.Add(1)
	dst, e := c.DialContext(ctx, "tcp", target)
	if e != nil {
		t.logf(tr("Cannot reach the remote Magpie: %v", "无法连接远端 Magpie：%v"), e)
		// 会话还"连着"却开不了通道：换一条新会话，而不是一直挂着。
		if errors.Is(e, context.DeadlineExceeded) && t.stalls.Add(1) >= 3 && t.active.Load() == c {
			t.stalls.Store(0)
			t.logf("%s", tr("The SSH session no longer opens channels, replacing it", "当前 SSH 会话已无法开通道，正在更换会话"))
			t.reconnect()
		}
		return
	}
	t.stalls.Store(0)
	defer dst.Close()
	t.conns.Add(1)
	defer t.conns.Add(-1)
	done := make(chan struct{})
	go func() {
		io.Copy(counted{dst, &t.up}, src)
		if h, ok := dst.(interface{ CloseWrite() error }); ok {
			h.CloseWrite()
		}
		close(done)
	}()
	io.Copy(counted{src, &t.down}, dst)
	src.Close()
	<-done
}
