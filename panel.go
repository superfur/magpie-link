package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"time"
)

//go:embed ui/index.html
var page []byte

// panel 是只监听本机回环地址的图形面板：展示隧道状态、网关额度，并接受重连请求。
type panel struct {
	control func(bool) error
	quit    func() // 结束整个实例
	p       Profile
	t       *tunnel
	started time.Time
	hops    []string   // 依次经过的 SSH 主机，目标主机在最后
	fetch   sync.Mutex // 同一时刻只向网关读取一次
	mu      sync.Mutex // 保护 cached
	cached  *gatewayView
}

type quotaWindow struct {
	Name      string     `json:"name"`
	Used      float64    `json:"used"`
	Remaining float64    `json:"remaining"`
	ResetsAt  *time.Time `json:"resetsAt"`
}

type quota struct {
	Provider string        `json:"provider"`
	Name     string        `json:"name"`
	Kind     string        `json:"kind"`
	Plan     string        `json:"plan"`
	User     string        `json:"user"`
	Windows  []quotaWindow `json:"windows"`
	ReadAt   *time.Time    `json:"readAt"`
}

type usageBucket struct {
	Label  string    `json:"label"`
	Time   time.Time `json:"time"`
	Calls  int64     `json:"calls"`
	Errors int64     `json:"errors"`
	Cost   float64   `json:"cost"`
}

type usage struct {
	Period     string        `json:"period"`
	Calls      int64         `json:"calls"`
	Errors     int64         `json:"errors"`
	Input      int64         `json:"input"`
	Output     int64         `json:"output"`
	CacheRead  int64         `json:"cache_read"`
	CacheWrite int64         `json:"cache_write"`
	Cost       float64       `json:"cost"`
	Series     []usageBucket `json:"series"`
}

type request struct {
	T          time.Time `json:"t"`
	Model      string    `json:"model"`
	Agent      string    `json:"agentName"`
	In         int64     `json:"in"`
	Out        int64     `json:"out"`
	CacheRead  int64     `json:"cache_read"`
	CacheWrite int64     `json:"cache_write"`
	Ms         int64     `json:"ms"`
	Status     int       `json:"status"`
	Cost       float64   `json:"cost"`
}

type model struct {
	ID      string `json:"id"`
	Name    string `json:"display_name"`
	Context int64  `json:"context_window"`
}

type gatewayView struct {
	OK        bool      `json:"ok"`
	Error     string    `json:"error,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	LatencyMs int64     `json:"latency_ms"`
	Name      string    `json:"name"`
	Version   string    `json:"version"`
	Models    []model   `json:"models"`
	Quotas    []quota   `json:"quotas"`   // nil：网关没有额度接口
	Usage     *usage    `json:"usage"`    // nil：网关没有用量接口
	Requests  []request `json:"requests"` // 最近请求
	Warnings  []string  `json:"warnings"`
}

var gatewayClient = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// gatewayJSON 经本机转发端口读取网关的一个 JSON 接口。
func (p Profile) gatewayJSON(ctx context.Context, token, path string, out any) error {
	req, e := http.NewRequestWithContext(ctx, "GET", "http://"+loopback(p.LocalPort)+path, nil)
	if e != nil {
		return e
	}
	authorize(req, token)
	res, e := gatewayClient.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

// gateway 汇总网关的可用性、模型、额度和用量。只有模型列表是必需的，其余接口缺失时留空。
func (p Profile) gateway(ctx context.Context, token string) *gatewayView {
	v := &gatewayView{CheckedAt: time.Now()}
	var models struct{ Data []model }
	var quotas struct{ Data []quota }
	var info struct{ Name, Version string }
	var requests struct{ Rows []request }
	var total usage
	var modelsErr, quotaErr, usageErr error
	var wg sync.WaitGroup
	for _, job := range []func(){
		func() {
			start := time.Now()
			modelsErr = p.gatewayJSON(ctx, token, "/v1/models", &models)
			v.LatencyMs = time.Since(start).Milliseconds()
		},
		func() { p.gatewayJSON(ctx, token, "/", &info) },
		func() { quotaErr = p.gatewayJSON(ctx, token, "/v1/magpie/quotas", &quotas) },
		func() { usageErr = p.gatewayJSON(ctx, token, "/v1/magpie/usage", &total) },
		func() { p.gatewayJSON(ctx, token, "/v1/magpie/usage/requests?limit=12", &requests) },
	} {
		wg.Add(1)
		go func() { defer wg.Done(); job() }()
	}
	wg.Wait()
	if modelsErr != nil {
		v.Error = tr("Cannot read the model list: ", "读取模型列表失败：") + modelsErr.Error()
		return v
	}
	if len(models.Data) == 0 {
		v.Error = tr("The gateway returned an empty model list", "网关返回了空的模型列表")
		return v
	}
	v.OK, v.Models, v.Name, v.Version = true, models.Data, info.Name, info.Version
	if quotaErr == nil {
		v.Quotas = append([]quota{}, quotas.Data...)
	}
	if usageErr == nil {
		v.Usage = &total
	}
	v.Requests = requests.Rows[:min(len(requests.Rows), 12)]
	for _, want := range []struct{ field, id string }{{"model", p.Model}, {"small_model", p.SmallModel}} {
		found := want.id == ""
		for _, m := range models.Data {
			found = found || m.ID == want.id
		}
		if !found {
			v.Warnings = append(v.Warnings, fmt.Sprintf(tr("Configured %s \"%s\" is not in the gateway's model list", "配置的 %s「%s」不在网关的模型列表中"), want.field, want.id))
		}
	}
	return v
}

func (g *panel) gateway(ctx context.Context) *gatewayView {
	g.fetch.Lock()
	defer g.fetch.Unlock()
	g.mu.Lock()
	cached := g.cached
	g.mu.Unlock()
	if g.t.snapshot().Phase != phaseConnected {
		return &gatewayView{CheckedAt: time.Now(), Error: tr("The tunnel is down, the gateway cannot be reached", "隧道未连接，暂时读不到网关")}
	}
	if cached != nil && time.Since(cached.CheckedAt) < 5*time.Second {
		return cached
	}
	token := ""
	if g.p.GatewayRequiresToken {
		var e error
		if token, e = g.p.storedSecret("token"); e != nil {
			return &gatewayView{CheckedAt: time.Now(), Error: tr("No gateway token in the system keychain, run magpie-link token first", "系统密码库里没有网关 token，请先运行 magpie-link token")}
		}
	}
	v := g.p.gateway(ctx, token)
	g.mu.Lock()
	if v.OK { // 失败的结果不缓存，重连成功后立刻能读到新数据
		g.cached = v
	} else {
		g.cached = nil
	}
	g.mu.Unlock()
	return v
}

func (g *panel) handler() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{
			"now": time.Now(), "language": language(), "version": version, "started_at": g.started, "tunnel": g.t.snapshot(),
			"profile": map[string]any{
				"ssh_address": g.p.Address, "ssh_user": g.p.User, "local_port": g.p.LocalPort, "remote_port": g.p.RemotePort,
				"model": g.p.Model, "small_model": g.p.SmallModel, "base_url": "http://" + loopback(g.p.LocalPort),
				"hops": g.hops, "forwards": g.p.Forwards,
			},
		})
	})
	mux.HandleFunc("GET /api/gateway", func(w http.ResponseWriter, r *http.Request) { reply(w, g.gateway(r.Context())) })
	for command, online := range map[string]bool{"reconnect": true, "disconnect": false} {
		mux.HandleFunc("POST /api/"+command, func(w http.ResponseWriter, r *http.Request) {
			if err := g.control(online); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			g.mu.Lock()
			g.cached = nil
			g.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		})
	}
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		time.AfterFunc(200*time.Millisecond, g.quit) // 先让这次应答发出去
	})
	local := loopback(g.p.panelPort())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 只接受直接访问本机地址的请求：挡住 DNS 重绑定和其他网页的跨站调用。
		if r.Host != local && r.Host != "localhost:"+strconv.Itoa(g.p.panelPort()) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method != "GET" && (r.Header.Get("X-Magpie-Link") != "1" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host)) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (g *panel) serve(ctx context.Context, l net.Listener) {
	s := &http.Server{Handler: g.handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); s.Close() }()
	s.Serve(l)
}

func (p Profile) panelURL() string { return "http://" + loopback(p.panelPort()) + "/" }

// panelState 读取正在运行的实例的隧道状态；面板端口上不是本程序时返回 nil。
func (p Profile) panelState() *tunnelState {
	c := http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 2 * time.Second}
	res, e := c.Get(p.panelURL() + "api/state")
	if e != nil {
		return nil
	}
	defer res.Body.Close()
	var s struct{ Tunnel *tunnelState }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&s) != nil {
		return nil
	}
	return s.Tunnel
}

// errBusy 标记"转发端口已被占用"：多半是已有实例在运行。
var errBusy = errors.New("busy")

type busy struct{ error }

func (busy) Is(target error) bool { return target == errBusy }

// waitPanel 等待正在运行的实例的面板就绪。
func (p Profile) waitPanel(limit time.Duration) bool {
	for deadline := time.Now().Add(limit); ; time.Sleep(200 * time.Millisecond) {
		if p.panelState() != nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
	if os.Getenv("WSL_DISTRO_NAME") != "" { // WSL：用 Windows 的浏览器，回环地址是通的
		return exec.Command("explorer.exe", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
