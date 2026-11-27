package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"testing"
	"time"
)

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
	cfg := (Profile{User: "demo"}).config("test")
	if cfg.HostKeyCallback("", nil, signer.PublicKey()) != wrongHost {
		t.Fatal("unexpected key accepted")
	}
	cfg.HostKeyCallback = ssh.FixedHostKey(signer.PublicKey())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tunnel := new(tunnel)
	result := make(chan error, 1)
	go func() { result <- tunnel.supervise(ctx, l.Addr().String(), cfg, time.Millisecond*10) }()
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
