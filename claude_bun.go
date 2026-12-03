package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// bun 在 Windows 上全局安装的 claude.exe 只是个转发器：真正的程序路径（相对 bun 目录，UTF-16LE）写在旁边的 claude.bunx 里。
// Claude Code 的自动更新会把正在运行的 claude.exe 改名为 claude.exe.old.<毫秒>，再写入新版本；写入失败时转发器就指向一个不存在的文件，
// 启动时报 "bin executable does not exist on disk"。ml 和 CC GUI 都经由它启动 Claude Code，所以两边同时打不开。

// bunClaudeTarget 返回 PATH 上的 claude 若是 bun 转发器时，它指向的真实程序。
func bunClaudeTarget() (string, bool) {
	shim, err := exec.LookPath("claude")
	if err != nil {
		return "", false
	}
	return bunShimTarget(shim)
}

func bunShimTarget(shim string) (string, bool) {
	ext := filepath.Ext(shim)
	if !strings.EqualFold(ext, ".exe") {
		return "", false
	}
	data, err := os.ReadFile(strings.TrimSuffix(shim, ext) + ".bunx")
	if err != nil || len(data) < 2 {
		return "", false
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		u := uint16(data[i]) | uint16(data[i+1])<<8
		if u == '"' || u == 0 {
			break
		}
		units = append(units, u)
	}
	rel := string(utf16.Decode(units))
	if rel == "" {
		return "", false
	}
	if filepath.IsAbs(rel) {
		return rel, true
	}
	return filepath.Join(filepath.Dir(filepath.Dir(shim)), rel), true
}

// repairBunClaude 在转发器指向的程序不见时，用自动更新留下的最新 .old 副本恢复它。返回是否做了恢复。
func repairBunClaude(target string) (bool, error) {
	if _, err := os.Stat(target); err == nil {
		return false, nil
	}
	broken := func(detail string) error {
		return fmt.Errorf(tr("Claude Code is damaged: %s is missing (%s); reinstall it with: bun add -g @anthropic-ai/claude-code", "Claude Code 已损坏：缺少 %s（%s），请重新安装：bun add -g @anthropic-ai/claude-code"), target, detail)
	}
	olds, _ := filepath.Glob(target + ".old.*")
	stamp := func(p string) int64 {
		n, _ := strconv.ParseInt(p[len(target)+len(".old."):], 10, 64)
		return n
	}
	sort.Slice(olds, func(i, j int) bool { return stamp(olds[i]) > stamp(olds[j]) })
	if len(olds) == 0 {
		return false, broken(tr("no earlier copy to restore", "没有可恢复的旧副本"))
	}
	if err := copyFile(olds[0], target); err != nil {
		return false, broken(err.Error())
	}
	return true, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(to), filepath.Base(to)+".tmp-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(tmp, in)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), to)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

func claudeRestored() string {
	return tr("Restored Claude Code after an interrupted self-update. Update it with: bun add -g @anthropic-ai/claude-code", "Claude Code 的自动更新中断过，已恢复。更新请运行：bun add -g @anthropic-ai/claude-code")
}

// checkBunClaude 在启动 Claude Code 前修复 bun 安装；onBun 表示应关掉它的自动更新（经 bun 安装时它会把自己弄坏）。
func checkBunClaude() (onBun, restored bool, err error) {
	target, ok := bunClaudeTarget()
	if !ok {
		return false, false, nil
	}
	restored, err = repairBunClaude(target)
	return true, restored, err
}

// claudeOnBun 可在测试中替换，免得结果取决于本机 PATH。
var claudeOnBun = func() bool { _, ok := bunClaudeTarget(); return ok }
