package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGatewaySummary(t *testing.T) {
	quotas := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`{"name":"magpie","version":"1.2.3"}`))
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"a/main","display_name":"Main"},{"id":"a/small"}]}`))
		case "/v1/magpie/quotas":
			if !quotas {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(`{"data":[{"name":"Plan","plan":"max","windows":[{"name":"5 hours","used":29,"remaining":71,"resetsAt":"2030-01-01T00:00:00Z"}]}]}`))
		case "/v1/magpie/usage":
			w.Write([]byte(`{"calls":7,"cost":1.5,"series":[{"label":"Nov 1","calls":7,"cost":1.5}]}`))
		case "/v1/magpie/usage/requests":
			w.Write([]byte(`{"rows":[` + strings.TrimSuffix(strings.Repeat(`{"model":"main","status":200},`, 20), ",") + `]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	p := Profile{LocalPort: server.Listener.Addr().(*net.TCPAddr).Port, Model: "a/main", SmallModel: "a/missing"}
	v := p.gateway(context.Background(), "")
	if !v.OK || v.Version != "1.2.3" || len(v.Models) != 2 || len(v.Requests) != 12 || v.Usage == nil || v.Usage.Calls != 7 {
		t.Fatalf("unexpected summary: %+v", v)
	}
	if len(v.Quotas) != 1 || v.Quotas[0].Windows[0].Remaining != 71 || v.Quotas[0].Windows[0].ResetsAt == nil {
		t.Fatalf("unexpected quotas: %+v", v.Quotas)
	}
	if len(v.Warnings) != 1 || !strings.Contains(v.Warnings[0], "a/missing") {
		t.Fatalf("missing model was not reported: %v", v.Warnings)
	}
	quotas = false
	if v = p.gateway(context.Background(), ""); !v.OK || v.Quotas != nil {
		t.Fatalf("a gateway without the quota endpoint must stay usable: %+v", v)
	}
}

func TestPanelAccessControl(t *testing.T) {
	p := Profile{LocalPort: 13425, Address: "ssh.example.org:22", User: "demo"}
	tun := newTunnel()
	h := (&panel{p: p, t: tun, control: func(bool) error { tun.reconnect(); return nil }, started: time.Now()}).handler()
	host := loopback(p.panelPort())
	call := func(method, path, hostHeader string, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Host = hostHeader
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/", host); w.Code != 200 || !strings.Contains(w.Body.String(), "Magpie Link") {
		t.Fatalf("page: %d", w.Code)
	}
	var state struct {
		Version string
		Tunnel  tunnelState
		Profile map[string]any
	}
	w := call("GET", "/api/state", "localhost:"+strconv.Itoa(p.panelPort()))
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || state.Version != version || state.Profile["ssh_address"] != p.Address {
		t.Fatalf("state: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "fingerprint") || strings.Contains(w.Body.String(), "password") {
		t.Fatal("state exposes more than it should")
	}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"foreign host":   call("GET", "/api/state", "evil.example"),
		"missing header": call("POST", "/api/reconnect", host),
		"foreign origin": call("POST", "/api/reconnect", host, "X-Magpie-Link", "1", "Origin", "http://evil.example"),
	} {
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s: got %d", name, w.Code)
		}
	}
	select {
	case <-tun.kick:
		t.Fatal("a rejected request triggered a reconnect")
	default:
	}
	if w := call("POST", "/api/reconnect", host, "X-Magpie-Link", "1", "Origin", "http://"+host); w.Code != http.StatusNoContent {
		t.Fatalf("reconnect: %d", w.Code)
	}
	select {
	case <-tun.kick:
	default:
		t.Fatal("reconnect was not requested")
	}
}

func TestWaitPanelAndBusyPort(t *testing.T) {
	hold, e := net.Listen("tcp4", "127.0.0.1:0") // 占住转发端口，模拟已有实例
	if e != nil {
		t.Fatal(e)
	}
	defer hold.Close()
	spot, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{LocalPort: hold.Addr().(*net.TCPAddr).Port, PanelPort: spot.Addr().(*net.TCPAddr).Port}
	spot.Close()
	if e := p.serve(false, false); !errors.Is(e, errBusy) {
		t.Fatalf("a taken port must be reported as busy: %v", e)
	}
	if p.waitPanel(300 * time.Millisecond) {
		t.Fatal("no panel is running yet")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { // 面板稍后才就绪
		time.Sleep(400 * time.Millisecond)
		l, e := net.Listen("tcp4", loopback(p.PanelPort))
		if e != nil {
			return
		}
		(&panel{p: p, t: newTunnel(), started: time.Now()}).serve(ctx, l)
	}()
	if !p.waitPanel(5 * time.Second) {
		t.Fatal("the panel came up but was not noticed")
	}
}
