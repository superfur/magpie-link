package main

import (
	"context"
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"log"
	"net"
	"strings"
	"sync/atomic"
	"time"
)

var wrongHost = errors.New("SSH 网关指纹不匹配，请向服务器提供方核实")

func (p Profile) config(password string) *ssh.ClientConfig {
	return &ssh.ClientConfig{User: p.User, Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyAlgorithms: []string{ssh.KeyAlgoED25519}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if ssh.FingerprintSHA256(key) != p.Fingerprint {
			return wrongHost
		}
		return nil
	}}
}

type tunnel struct{ active atomic.Pointer[ssh.Client] }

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
func monitor(ctx context.Context, c *ssh.Client) {
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
		}
		reply := make(chan error, 1)
		go func() { _, _, e := c.SendRequest("keepalive@openssh.com", true, nil); reply <- e }()
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case e := <-reply:
			if e != nil {
				return
			}
		case <-time.After(10 * time.Second):
			return
		}
	}
}
func (t *tunnel) supervise(ctx context.Context, address string, cfg *ssh.ClientConfig, minDelay time.Duration) error {
	delay := minDelay
	for ctx.Err() == nil {
		c, e := connect(ctx, address, cfg)
		if e == nil {
			since := time.Now()
			t.active.Store(c)
			log.Print("SSH 已连接")
			monitor(ctx, c)
			t.active.Store(nil)
			c.Close()
			if time.Since(since) > time.Minute {
				delay = minDelay
			}
		} else {
			if errors.Is(e, wrongHost) {
				return wrongHost
			}
			if strings.Contains(e.Error(), "unable to authenticate") {
				return errors.New("服务器拒绝登录，请运行 magpie-link password 更新密码后再启动")
			}
			log.Printf("连接失败：%v", e)
		}
		if ctx.Err() != nil {
			break
		}
		log.Printf("连接中断，%s 后重试", delay)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
	}
	return nil
}
func (t *tunnel) forward(src net.Conn, target string) {
	defer src.Close()
	c := t.active.Load()
	if c == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dst, e := c.DialContext(ctx, "tcp", target)
	if e != nil {
		log.Printf("无法连接远端 Magpie：%v", e)
		return
	}
	defer dst.Close()
	done := make(chan struct{})
	go func() {
		io.Copy(dst, src)
		if h, ok := dst.(interface{ CloseWrite() error }); ok {
			h.CloseWrite()
		}
		close(done)
	}()
	io.Copy(src, dst)
	src.Close()
	<-done
}
