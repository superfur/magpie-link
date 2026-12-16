//go:build !(windows || linux || (darwin && cgo))

package main

import "errors"

const hasTray = false

func runTray(Profile, string) error {
	return errors.New(tr("this build has no tray icon; on macOS install with Homebrew or use the release archive", "这个构建不带托盘图标；macOS 上请用 Homebrew 安装或使用发布包"))
}
