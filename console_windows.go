package main

import "syscall"

// detachConsole 让托盘进程脱离控制台，登录自启动时不留下一个黑色窗口。
func detachConsole() { syscall.NewLazyDLL("kernel32.dll").NewProc("FreeConsole").Call() }

func backgroundProcessAttrs() *syscall.SysProcAttr {
	const detachedProcess = 0x00000008 // DETACHED_PROCESS
	return &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP}
}
