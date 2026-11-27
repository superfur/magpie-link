package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthThroughLocalEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-value" {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"test-model"}]}`))
	}))
	defer server.Close()
	p := Profile{LocalPort: server.Listener.Addr().(*net.TCPAddr).Port}
	if err := p.health(""); err == nil {
		t.Fatal("unauthenticated check unexpectedly succeeded")
	}
	if err := p.health("test-value"); err != nil {
		t.Fatal(err)
	}
}
