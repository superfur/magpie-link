package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCcguiChannel(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, ".ccgui-next")
	file := filepath.Join(home, "config.json")
	profile := filepath.Join(root, "config.json")
	t.Setenv("MAGPIE_LINK_CCGUI_HOME", home)
	p := Profile{LocalPort: 13425, Model: "claude/main", SmallModel: "claude/small"}
	sync := func(p Profile, mode ccguiMode) bool {
		t.Helper()
		changed, err := p.syncCcgui(profile, mode, false)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	type channel struct {
		Name, BaseURL, APIKey, Source string
		SettingsConfig                struct{ Env map[string]string }
	}
	read := func() (string, map[string]channel, string) {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			Claude struct {
				Providers map[string]channel
				Current   *string
			}
		}
		if err = json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
		current := ""
		if c.Claude.Current != nil {
			current = *c.Claude.Current
		}
		return string(data), c.Claude.Providers, current
	}

	// CC GUI 还没装：后台同步什么也不做，明确安装则报错。
	if sync(p, ccguiAuto) {
		t.Fatal("wrote without CC GUI")
	}
	if _, err := p.syncCcgui(profile, ccguiInstall, false); err == nil {
		t.Fatal("installed without CC GUI")
	}
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}

	// 第一次加入：建好渠道并设为当前渠道。
	if !sync(p, ccguiAuto) {
		t.Fatal("channel not added")
	}
	_, providers, current := read()
	c := providers["magpie-link"]
	env := c.SettingsConfig.Env
	if current != "magpie-link" || c.Name != "Magpie Link" || c.Source != "magpie-link" || c.BaseURL != "http://127.0.0.1:13425" || c.APIKey != "magpie-link" ||
		env["ANTHROPIC_BASE_URL"] != c.BaseURL || env["ANTHROPIC_AUTH_TOKEN"] != c.APIKey || env["ANTHROPIC_MODEL"] != "claude/main" || env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "claude/small" || env["OPENAI_API_KEY"] != "" {
		t.Fatalf("unexpected channel %+v current %q", c, current)
	}
	if sync(p, ccguiAuto) {
		t.Fatal("rewrote an unchanged file")
	}

	// 已有内容原样保留：渠道顺序、其他引擎、未知字段、用户选中的渠道、用户在渠道上加的字段。
	existing := `{
  "claude": {
    "providers": {
      "zeta": {"name": "Z", "baseUrl": "https://z.example/?a=1&b=<2>"},
      "magpie-link": {"name": "Mine", "remark": "kept", "source": "magpie-link", "settingsConfig": {"alwaysThinkingEnabled": true, "env": {"MAX_THINKING_TOKENS": "31999"}}},
      "alpha": {"name": "A"}
    },
    "current": "zeta"
  },
  "codex": {"providers": {}, "current": null},
  "futureField": [1, 2.50]
}`
	if err := os.WriteFile(file, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	p.LocalPort = 23425
	if !sync(p, ccguiAuto) {
		t.Fatal("port change not applied")
	}
	text, providers, current := read()
	c = providers["magpie-link"]
	if current != "zeta" || c.Name != "Mine" || c.BaseURL != "http://127.0.0.1:23425" || c.SettingsConfig.Env["MAX_THINKING_TOKENS"] != "31999" {
		t.Fatalf("unexpected channel %+v current %q", c, current)
	}
	z, m, a := strings.Index(text, `"zeta"`), strings.Index(text, `"magpie-link"`), strings.Index(text, `"alpha"`)
	for _, want := range []string{`"https://z.example/?a=1&b=<2>"`, `"remark": "kept"`, `"alwaysThinkingEnabled": true`, `2.50`, `"codex"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("lost %s in\n%s", want, text)
		}
	}
	if !(z < m && m < a) {
		t.Fatalf("channel order changed:\n%s", text)
	}

	// 用户明确安装：切到这个渠道。
	if !sync(p, ccguiInstall) {
		t.Fatal("install did not select the channel")
	}
	if _, _, current = read(); current != "magpie-link" {
		t.Fatalf("current is %q", current)
	}

	// 移除后回到官方配置，后台同步不再加回来；再次安装才恢复。
	if !sync(p, ccguiRemove) {
		t.Fatal("channel not removed")
	}
	if _, providers, current = read(); len(providers) != 2 || current != "" {
		t.Fatalf("after remove: %d channels, current %q", len(providers), current)
	}
	if sync(p, ccguiAuto) {
		t.Fatal("background sync restored a removed channel")
	}
	if !sync(p, ccguiInstall) {
		t.Fatal("channel not restored")
	}

	// 需要 token 的网关：没有明确同意就不把 token 写进 CC GUI 的明文配置。
	if !sync(p, ccguiRemove) {
		t.Fatal("channel not removed")
	}
	p.GatewayRequiresToken = true
	if _, err := p.syncCcgui(profile, ccguiInstall, false); err == nil {
		t.Fatal("token written without consent")
	}
	if _, providers, _ = read(); len(providers) != 2 {
		t.Fatal("channel written for a token gateway")
	}

	// 另一份配置有自己的渠道；不是我们写的同名渠道不动。
	if id, name := ccguiIdentity(filepath.Join(root, "work.json")); id != "magpie-link-work" || name != "Magpie Link (work)" {
		t.Fatalf("identity %q %q", id, name)
	}
	p.GatewayRequiresToken = false
	if err := os.WriteFile(file, []byte(`{"claude":{"providers":{"magpie-link":{"name":"someone else"}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.syncCcgui(profile, ccguiInstall, false); err == nil {
		t.Fatal("overwrote a foreign channel")
	}
	if err := os.WriteFile(file, []byte(`[]`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.syncCcgui(profile, ccguiAuto, false); err == nil {
		t.Fatal("accepted a broken config")
	}
}
