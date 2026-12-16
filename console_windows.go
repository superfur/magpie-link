package main

import (
	"syscall"
	"unsafe"
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

// detachConsole 让后台实例和托盘进程脱离控制台：登录自启动时不留下黑色窗口，也不会因为窗口被关掉而退出。
func detachConsole() { kernel32.NewProc("FreeConsole").Call() }

func backgroundProcessAttrs() *syscall.SysProcAttr {
	const detachedProcess = 0x00000008 // DETACHED_PROCESS
	return &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP}
}

// hiddenProcessAttrs 用于没有控制台的进程启动控制台程序，避免闪出新窗口。
func hiddenProcessAttrs() *syscall.SysProcAttr {
	const createNoWindow = 0x08000000 // CREATE_NO_WINDOW
	return &syscall.SysProcAttr{CreationFlags: createNoWindow}
}

// ownsConsole 判断控制台是否只属于本进程，也就是从资源管理器双击启动的。
func ownsConsole() bool {
	var ids [2]uint32
	n, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

func systemChinese() bool {
	id, _, _ := kernel32.NewProc("GetUserDefaultUILanguage").Call()
	return id&0x3ff == 0x04 // LANG_CHINESE
}
