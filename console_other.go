//go:build !windows

package main

import "syscall"

func detachConsole() {}

func backgroundProcessAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
