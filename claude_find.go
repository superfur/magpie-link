package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// findClaude 先查 PATH，再查各安装方式的默认位置：刚装好时当前终端的 PATH 往往还没更新。
func findClaude() (string, error) {
	path, e := exec.LookPath("claude")
	if e == nil {
		return path, nil
	}
	home, homeErr := os.UserHomeDir()
	if homeErr != nil {
		return "", e
	}
	places := []string{filepath.Join(home, ".local", "bin", "claude"), filepath.Join(home, ".bun", "bin", "claude")}
	if runtime.GOOS == "windows" {
		for i := range places {
			places[i] += ".exe"
		}
		if data := os.Getenv("APPDATA"); data != "" {
			places = append(places, filepath.Join(data, "npm", "claude.cmd"))
		}
	} else {
		places = append(places, "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
	}
	for _, place := range places {
		if found, e := exec.LookPath(place); e == nil {
			return found, nil
		}
	}
	return "", e
}

// claudeInstaller 是 Claude Code 官方的安装命令，不需要 Node.js。
func claudeInstaller() []string {
	if runtime.GOOS == "windows" {
		return []string{"powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "irm https://claude.ai/install.ps1 | iex"}
	}
	return []string{"bash", "-c", "curl -fsSL https://claude.ai/install.sh | bash"}
}

// ensureClaude 返回 claude 的路径；没有安装时征得同意后运行官方安装命令。
func ensureClaude(w *wizard) (string, error) {
	path, e := findClaude()
	if e == nil {
		return path, nil
	}
	command := claudeInstaller()
	script := command[len(command)-1]
	missing := fmt.Errorf(tr("Claude Code is not installed. Install it with: %s", "没有安装 Claude Code。安装命令：%s"), script)
	if w == nil {
		return "", missing
	}
	w.say(tr("Claude Code is not installed on this computer. The official installer is: %s", "这台电脑还没有安装 Claude Code。官方安装命令：%s"), script)
	yes, e := w.confirm(tr("Run it now?", "现在运行它？"), false)
	if e != nil {
		return "", e
	}
	if !yes {
		return "", missing
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if e = cmd.Run(); e == nil {
		if path, e = findClaude(); e == nil {
			return path, nil
		}
	}
	return "", errors.New(tr("Claude Code was not installed. If claude.ai is unreachable from here, use npm install -g @anthropic-ai/claude-code or bun add -g @anthropic-ai/claude-code instead", "Claude Code 没有装上。如果这里访问不了 claude.ai，可改用 npm install -g @anthropic-ai/claude-code 或 bun add -g @anthropic-ai/claude-code"))
}
