package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func dialTo(address string, cfg *ssh.ClientConfig) dialFunc {
	return route{{address: address, cfg: cfg}}.connect
}

// 密码错误时不退出：停在 stopped，收到重连请求后用新凭据再试；手动重连会换一条新会话。
func TestPauseOnRejectedLoginAndManualReconnect(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	sc := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
		if string(b) != "right" {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, nil
	}}
	sc.AddHostKey(signer)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	var sessions atomic.Int32
	go func() {
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			go func() {
				c, ch, r, e := ssh.NewServerConn(raw, sc)
				if e != nil {
					return
				}
				sessions.Add(1)
				go ssh.DiscardRequests(r)
				for range ch {
				}
				c.Close()
			}()
		}
	}()
	config := func(password string) *ssh.ClientConfig {
		return &ssh.ClientConfig{User: "demo", Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())}
	}
	tun := newTunnel()
	tun.renew = func() (dialFunc, error) { return dialTo(l.Addr().String(), config("right")), nil }
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- tun.supervise(ctx, dialTo(l.Addr().String(), config("wrong")), 10*time.Millisecond) }()
	until := func(what string, ok func(tunnelState) bool) {
		t.Helper()
		for deadline := time.Now().Add(4 * time.Second); !ok(tun.snapshot()); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, tun.snapshot())
			}
		}
	}
	until("not paused", func(s tunnelState) bool { return s.Phase == phaseStopped && s.LastError == wrongLogin.Error() })
	if tun.client(time.Second) != nil {
		t.Fatal("a stopped tunnel must not make new requests wait")
	}
	tun.reconnect()
	until("not connected", func(s tunnelState) bool { return s.Phase == phaseConnected && s.Connects == 1 && s.LastError == "" })
	tun.reconnect()
	until("not reconnected", func(s tunnelState) bool { return s.Phase == phaseConnected && s.Connects == 2 })
	if s := tun.snapshot(); s.Drops != 0 || sessions.Load() != 2 || len(s.Events) < 4 {
		t.Fatalf("unexpected history: %+v", s)
	}
	cancel()
	select {
	case e := <-result:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown timed out")
	}
}

func TestReconnectAndForward(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	sc := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) { return nil, nil }}
	sc.AddHostKey(signer)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	sessions := make(chan *ssh.ServerConn, 2)
	go func() {
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			go func() {
				c, ch, r, e := ssh.NewServerConn(raw, sc)
				if e != nil {
					return
				}
				defer c.Close()
				sessions <- c
				go ssh.DiscardRequests(r)
				for in := range ch {
					stream, req, e := in.Accept()
					if e != nil {
						return
					}
					go ssh.DiscardRequests(req)
					go func() { defer stream.Close(); io.Copy(stream, stream) }()
				}
			}()
		}
	}()
	cfg := &ssh.ClientConfig{User: "demo", Auth: passwordAuth("test"), HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tunnel := new(tunnel)
	result := make(chan error, 1)
	go func() { result <- tunnel.supervise(ctx, dialTo(l.Addr().String(), cfg), time.Millisecond*10) }()
	var previous *ssh.Client
	for i := 0; i < 2; i++ {
		var s *ssh.ServerConn
		select {
		case s = <-sessions:
		case <-time.After(4 * time.Second):
			t.Fatal("no SSH session")
		}
		deadline := time.Now().Add(2 * time.Second)
		for tunnel.active.Load() == nil || tunnel.active.Load() == previous {
			if time.Now().After(deadline) {
				t.Fatal("session not published")
			}
			time.Sleep(time.Millisecond)
		}
		previous = tunnel.active.Load()
		a, b := net.Pipe()
		a.SetDeadline(deadline)
		go tunnel.forward(b, loopback(3425))
		if _, e = a.Write([]byte("ping")); e != nil {
			t.Fatal(e)
		}
		buf := make([]byte, 4)
		if _, e = io.ReadFull(a, buf); e != nil || string(buf) != "ping" {
			t.Fatalf("forward %q %v", buf, e)
		}
		a.Close()
		if i == 1 {
			cancel()
		}
		s.Close()
	}
	select {
	case e := <-result:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown timed out")
	}
}

func TestKeepWarmOnlyProbesWhenIdle(t *testing.T) {
	tun := newTunnel()
	tun.active.Store(new(ssh.Client))
	probes := make(chan struct{}, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := make(chan struct{})
	go func() { // 持续有流量时不应探测
		for {
			select {
			case <-stop:
				return
			default:
				tun.down.Add(1)
				time.Sleep(time.Millisecond)
			}
		}
	}()
	var down atomic.Bool
	down.Store(true)
	go tun.keepWarm(ctx, 20*time.Millisecond, func() error {
		probes <- struct{}{}
		if down.Load() {
			return io.ErrUnexpectedEOF
		}
		return nil
	})
	select {
	case <-probes:
		t.Fatal("probed a busy tunnel")
	case <-time.After(150 * time.Millisecond):
	}
	close(stop)
	select {
	case <-probes:
	case <-time.After(2 * time.Second):
		t.Fatal("idle tunnel was not probed")
	}
	// 探测结果只在变化时记事件：失败一条，恢复一条。
	for i := 0; i < 3; i++ {
		<-probes
	}
	down.Store(false)
	for i := 0; i < 3; i++ {
		<-probes
	}
	cancel()
	if ev := tun.snapshot().Events; len(ev) != 2 {
		t.Fatalf("want one failure and one recovery event, got %+v", ev)
	}
}

// 入口连不上目标端口时直接断开整条会话：中断原因里要点明网关没有应答。
func TestDropWithoutAnswerNamesTheGateway(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	sc := &ssh.ServerConfig{NoClientAuth: true}
	sc.AddHostKey(signer)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			go func() {
				c, ch, r, e := ssh.NewServerConn(raw, sc)
				if e != nil {
					return
				}
				go ssh.DiscardRequests(r)
				for in := range ch {
					if _, _, e := in.Accept(); e == nil {
						c.Close()
					}
				}
			}()
		}
	}()
	tun := newTunnel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tun.supervise(ctx, dialTo(l.Addr().String(), &ssh.ClientConfig{User: "demo", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())}), 10*time.Millisecond)
	for deadline := time.Now().Add(4 * time.Second); tun.active.Load() == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no SSH session")
		}
	}
	a, b := net.Pipe()
	defer a.Close()
	go tun.forward(b, loopback(3425))
	for deadline := time.Now().Add(4 * time.Second); !strings.Contains(tun.snapshot().LastError, "gateway"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the reason does not mention the gateway: %+v", tun.snapshot())
		}
	}
}
