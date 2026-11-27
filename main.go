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
	"path/filepath"
	"time"
)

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
		return fmt.Errorf("模型列表无效（HTTP %d）", res.StatusCode)
	}
	fmt.Printf("Magpie 可用，已读取 %d 个模型。\n", len(m.Data))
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
			fmt.Println("magpie-link init | setup | run | status | password | token | claude [args...]")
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
			token, e := p.token()
			if e != nil {
				return e
			}
			return p.health(token)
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
				return fmt.Errorf("请先启动代理：%w", e)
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
			return cmd.Run()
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
			if e := p.serve(); e != nil {
				log.Print(e)
				return e
			}
			return nil
		case "run":
		default:
			return errors.New("可用命令：run（启动）、status（检查）、password（改密）、claude（在当前项目启动 Claude Code）")
		}
	}
	return p.serve()
}
func (p Profile) serve() error {
	local := loopback(p.LocalPort)
	listener, e := net.Listen("tcp4", local)
	if e != nil {
		return fmt.Errorf("监听 %s 失败，旧隧道可能正在使用它。可运行 status 检查：%w", local, e)
	}
	defer listener.Close()
	secret, e := p.secret("password", false, false)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	t := new(tunnel)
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
