package main

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

// writeBunx 按 bun 的格式写转发器：UTF-16LE 相对路径，以 " 和 NUL 结束，后跟标志字节。
func writeBunx(t *testing.T, root, rel string) string {
	t.Helper()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	var data []byte
	for _, u := range utf16.Encode([]rune(rel + "\"\x00")) {
		data = append(data, byte(u), byte(u>>8))
	}
	data = append(data, 0x30, 0xAB)
	if err := os.WriteFile(filepath.Join(bin, "claude.bunx"), data, 0644); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(bin, "claude.exe")
	if err := os.WriteFile(shim, []byte("shim"), 0755); err != nil {
		t.Fatal(err)
	}
	return shim
}

func TestBunShimTarget(t *testing.T) {
	root := t.TempDir()
	rel := filepath.Join("install", "global", "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
	shim := writeBunx(t, root, rel)
	got, ok := bunShimTarget(shim)
	if want := filepath.Join(root, rel); !ok || got != want {
		t.Fatalf("got %q %v, want %q", got, ok, want)
	}
	if _, ok := bunShimTarget(filepath.Join(root, "other.exe")); ok {
		t.Fatal("a program without .bunx is not a bun shim")
	}
}

func TestRepairBunClaude(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "claude.exe")
	if _, err := repairBunClaude(target); err == nil {
		t.Fatal("missing program without a copy must report how to reinstall")
	}
	for name, body := range map[string]string{"claude.exe.old.1796284738270": "older", "claude.exe.old.1796286538278": "newest"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	restored, err := repairBunClaude(target)
	if err != nil || !restored {
		t.Fatalf("restored=%v err=%v", restored, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "newest" {
		t.Fatalf("restored %q, want the newest copy", b)
	}
	if restored, err = repairBunClaude(target); restored || err != nil {
		t.Fatalf("an intact program must be left alone: %v %v", restored, err)
	}
}
