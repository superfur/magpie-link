package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 把隧道登记为 CC GUI（desktop-cc-gui）里 Claude Code 的一个渠道。
// CC GUI 把渠道存在 ~/.ccgui-next/config.json：{"claude": {"providers": {id: 渠道}, "current": id}}，
// 发送时按当前渠道注入 ANTHROPIC_* 环境变量。这里只增改带 source=magpie-link 的那一条，其余内容和顺序原样保留。

const (
	ccguiSource      = "magpie-link"
	ccguiPlaceholder = "magpie-link"             // 与 clientEnv 的占位 token 相同
	ccguiOfficial    = "__local_settings_json__" // CC GUI 的“官方配置”伪渠道
)

type ccguiMode int

const (
	ccguiAuto    ccguiMode = iota // 后台同步：不抢用户选好的渠道，不恢复用户删掉的渠道
	ccguiInstall                  // 用户运行 magpie-link ccgui
	ccguiRemove                   // 用户运行 magpie-link ccgui remove
)

var errCcguiChanged = errors.New("ccgui config changed while updating")

func (p Profile) ccguiEnabled() bool { return p.Ccgui == nil || *p.Ccgui }

func ccguiHome() (string, error) {
	if dir := os.Getenv("MAGPIE_LINK_CCGUI_HOME"); dir != "" {
		return filepath.Abs(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ccgui-next"), nil
}

// ccguiIdentity 由配置文件名得到渠道 id 和显示名：config.json 之外的配置各有自己的渠道。
func ccguiIdentity(profilePath string) (id, name string) {
	base := strings.TrimSuffix(filepath.Base(profilePath), filepath.Ext(profilePath))
	if base == "" || base == "config" {
		return ccguiSource, "Magpie Link"
	}
	return ccguiSource + "-" + base, "Magpie Link (" + base + ")"
}

// object 是保留键顺序的 JSON 对象：CC GUI 按键的顺序显示渠道，未改动的值按原文写回。
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func parseObject(data []byte) (*object, error) {
	o := &object{values: map[string]json.RawMessage{}}
	if s := strings.TrimSpace(string(data)); s == "" || s == "null" {
		return o, nil
	}
	notObject := errors.New(tr("not a JSON object", "不是 JSON 对象"))
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, notObject
	}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		key, _ := t.(string)
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return nil, err
		}
		if _, seen := o.values[key]; !seen {
			o.keys = append(o.keys, key)
		}
		o.values[key] = value
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, notObject
	}
	return o, nil
}

func encodeJSON(v any) json.RawMessage {
	if o, ok := v.(*object); ok {
		return o.bytes()
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v) // 只用于字符串和 nil
	return bytes.TrimRight(b.Bytes(), "\n")
}

func (o *object) bytes() []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(encodeJSON(key))
		b.WriteByte(':')
		b.Write(o.values[key])
	}
	b.WriteByte('}')
	return b.Bytes()
}

func (o *object) set(key string, v any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = encodeJSON(v)
}

func (o *object) del(key string) {
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

func (o *object) child(key string) (*object, error) { return parseObject(o.values[key]) }

func (o *object) text(key string) string {
	var s string
	_ = json.Unmarshal(o.values[key], &s)
	return s
}

// syncCcgui 增改或删除 CC GUI 里属于这份配置的渠道，返回是否写了文件。
func (p Profile) syncCcgui(profilePath string, mode ccguiMode, withToken bool) (bool, error) {
	for attempt := 0; ; attempt++ {
		changed, err := p.syncCcguiOnce(profilePath, mode, withToken)
		if err != errCcguiChanged || attempt == 2 {
			return changed, err
		}
	}
}

func (p Profile) syncCcguiOnce(profilePath string, mode ccguiMode, withToken bool) (bool, error) {
	home, err := ccguiHome()
	if err != nil {
		return false, err
	}
	file := filepath.Join(home, "config.json")
	marker := profilePath + ".ccgui" // 写过渠道的标记：之后渠道不见了，就是用户自己删的
	id, name := ccguiIdentity(profilePath)
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		data = nil
		if _, statErr := os.Stat(home); statErr != nil {
			if mode == ccguiInstall {
				return false, fmt.Errorf(tr("CC GUI has not been started on this computer yet (%s is missing); start it once, then run this again", "这台电脑上还没有启动过 CC GUI（没有 %s），先启动一次再运行本命令"), home)
			}
			return false, nil
		}
		// 旧版 CC GUI 的配置只在新配置不存在时导入一次，这里不抢先创建。
		if _, legacyErr := os.Stat(filepath.Join(filepath.Dir(home), ".ccgui", "config.json")); legacyErr == nil && mode == ccguiAuto {
			return false, nil
		}
		if mode == ccguiRemove {
			return false, nil
		}
	} else if err != nil {
		return false, err
	}
	broken := func(err error) error {
		return fmt.Errorf(tr("cannot read %s: %w", "无法解析 %s：%w"), file, err)
	}
	root, err := parseObject(data)
	if err != nil {
		return false, broken(err)
	}
	section, err := root.child("claude")
	if err != nil {
		return false, broken(err)
	}
	providers, err := section.child("providers")
	if err != nil {
		return false, broken(err)
	}
	_, present := providers.values[id]
	record, err := providers.child(id)
	if err != nil {
		return false, broken(err)
	}
	if present && record.text("source") != ccguiSource {
		if mode == ccguiAuto {
			return false, nil
		}
		return false, fmt.Errorf(tr("CC GUI already has another channel with the id %s", "CC GUI 里已有另一个 id 为 %s 的渠道"), id)
	}
	_, installedBefore := os.Stat(marker)
	switch {
	case mode == ccguiRemove:
		_ = os.WriteFile(marker, nil, 0600) // 后台同步不再把它加回来
		if !present {
			return false, nil
		}
		providers.del(id)
		if section.text("current") == id {
			section.set("current", nil) // CC GUI 把空的 current 当作官方配置
		}
	case mode == ccguiAuto && !present && installedBefore == nil:
		return false, nil
	default:
		token := ccguiPlaceholder
		if p.GatewayRequiresToken {
			// CC GUI 的配置是明文：只有用户明确同意过（--with-token）才把 token 写进去，之后的同步沿用这个决定。
			stored := record.text("apiKey")
			if !withToken && (stored == "" || stored == ccguiPlaceholder) {
				if mode == ccguiAuto {
					return false, nil
				}
				return false, errors.New(tr("this gateway needs a token, and CC GUI keeps channel keys as plain text in its config.json. Run magpie-link ccgui --with-token to store it there", "这个网关需要 token，而 CC GUI 把渠道密钥明文存在它的 config.json 里。确认后运行 magpie-link ccgui --with-token 写入"))
			}
			if mode == ccguiAuto {
				token, err = p.storedSecret("token")
			} else {
				token, err = p.token()
			}
			if err != nil {
				return false, err
			}
		}
		settings, err := record.child("settingsConfig")
		if err != nil {
			return false, broken(err)
		}
		env, err := settings.child("env")
		if err != nil {
			return false, broken(err)
		}
		for _, kv := range p.clientEnv(token) {
			switch kv[0] {
			case "OPENAI_BASE_URL", "OPENAI_API_KEY":
			case "ANTHROPIC_BASE_URL":
				record.set("baseUrl", kv[1])
				env.set(kv[0], kv[1])
			case "ANTHROPIC_AUTH_TOKEN":
				record.set("apiKey", kv[1])
				env.set(kv[0], kv[1])
			default:
				env.set(kv[0], kv[1])
			}
		}
		if claudeOnBun() {
			env.set("DISABLE_AUTOUPDATER", "1") // CC GUI 启动的也是同一个 claude
		}
		if !present {
			record.set("name", name) // 之后用户可以在 CC GUI 里改名
		}
		record.set("source", ccguiSource)
		settings.set("env", env)
		record.set("settingsConfig", settings)
		providers.set(id, record)
		// 用户明确安装时切到这个渠道；后台第一次加入时，只在还用着官方配置的情况下切换。
		current := section.text("current")
		if mode == ccguiInstall || (!present && (current == "" || current == ccguiOfficial)) {
			section.set("current", id)
		}
	}
	section.set("providers", providers)
	root.set("claude", section)
	var before, after bytes.Buffer
	if json.Compact(&before, data) == nil && bytes.Equal(before.Bytes(), root.bytes()) {
		if mode != ccguiRemove && installedBefore != nil {
			_ = os.WriteFile(marker, nil, 0600)
		}
		return false, nil
	}
	if err = json.Indent(&after, root.bytes(), "", "  "); err != nil {
		return false, err
	}
	if err = replaceFile(file, data, after.Bytes()); err != nil {
		return false, err
	}
	if mode != ccguiRemove {
		_ = os.WriteFile(marker, nil, 0600)
	}
	return true, nil
}

// replaceFile 原子地写入 content；文件在读取之后被别人改过时返回 errCcguiChanged，由调用方重读重算。
func replaceFile(file string, seen, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".magpie-link-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	now, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !bytes.Equal(now, seen) {
		return errCcguiChanged
	}
	return os.Rename(tmp.Name(), file)
}

// keepCcgui 让 CC GUI 里的渠道跟着这份配置走：先装哪个工具都可以，端口和模型改了也会跟上。
func (p Profile) keepCcgui(ctx context.Context, profilePath string) {
	if !p.ccguiEnabled() {
		return
	}
	last, lastRepair := "", ""
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		// CC GUI 启动的 claude 坏了时这里来修，不必等用户运行 ml。
		_, restored, repairErr := checkBunClaude()
		switch {
		case restored:
			log.Print(claudeRestored())
		case repairErr != nil && repairErr.Error() != lastRepair:
			log.Print(repairErr)
		}
		lastRepair = ""
		if repairErr != nil {
			lastRepair = repairErr.Error()
		}
		changed, err := p.syncCcgui(profilePath, ccguiAuto, false)
		switch {
		case err != nil && err.Error() != last:
			log.Printf(tr("CC GUI channel not updated: %v", "CC GUI 渠道未更新：%v"), err)
		case changed:
			log.Print(tr("CC GUI: the Magpie Link channel for Claude Code is up to date", "CC GUI：Claude Code 的 Magpie Link 渠道已更新"))
		}
		last = ""
		if err != nil {
			last = err.Error()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
