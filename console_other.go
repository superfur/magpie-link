//go:build !windows

package main

import (
	"os"
	"syscall"
)

func detachConsole() {}

func backgroundProcessAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

func hiddenProcessAttrs() *syscall.SysProcAttr { return nil }

func ownsConsole() bool { return false }

func systemChinese() bool {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return isChinese(v)
		}
	}
	return false
}
