//go:build windows || linux || (darwin && cgo)

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"time"

	"fyne.io/systray"
)

const hasTray = true

// trayIcon 画一个按隧道状态着色的圆点；Windows 需要 ICO 外壳，其余平台直接用 PNG。
func trayIcon(c color.NRGBA) []byte {
	const size = 64
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)-size/2+.5, float64(y)-size/2+.5
			switch d := dx*dx + dy*dy; {
			case d <= 20*20:
				img.SetNRGBA(x, y, c)
			case d <= 24*24:
				img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 235})
			}
		}
	}
	var body bytes.Buffer
	png.Encode(&body, img)
	if runtime.GOOS != "windows" {
		return body.Bytes()
	}
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, 1})
	ico.Write([]byte{size, size, 0, 0})
	binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})
	binary.Write(&ico, binary.LittleEndian, []uint32{uint32(body.Len()), 22})
	ico.Write(body.Bytes())
	return ico.Bytes()
}

// runTray 是面板接口的一个小客户端：隧道在别的进程里运行，托盘出问题不会影响转发。
func runTray(p Profile) error {
	icons := map[string][]byte{
		phaseConnected:    trayIcon(color.NRGBA{10, 172, 35, 255}),
		phaseConnecting:   trayIcon(color.NRGBA{251, 179, 21, 255}),
		phaseWaiting:      trayIcon(color.NRGBA{251, 179, 21, 255}),
		phaseDisconnected: trayIcon(color.NRGBA{139, 142, 148, 255}),
		phaseStopped:      trayIcon(color.NRGBA{220, 60, 61, 255}),
		"":                trayIcon(color.NRGBA{139, 142, 148, 255}),
	}
	names := map[string]string{
		phaseConnected: tr("Connected", "已连接"), phaseConnecting: tr("Connecting", "连接中"),
		phaseDisconnected: tr("Disconnected", "已断开"), phaseWaiting: tr("Retrying", "等待重试"), phaseStopped: tr("Stopped", "已停止"), "": tr("Not running", "未运行"),
	}
	detachConsole()
	systray.Run(func() {
		systray.SetIcon(icons[""])
		systray.SetTooltip("Magpie Link")
		status := systray.AddMenuItem(names[""], "")
		status.Disable()
		systray.AddSeparator()
		open := systray.AddMenuItem(tr("Open panel", "打开面板"), "")
		again := systray.AddMenuItem(tr("Reconnect", "重连"), "")
		systray.AddSeparator()
		quit := systray.AddMenuItem(tr("Quit tray icon", "退出托盘图标"), "")
		go func() {
			shown := "?"
			tick := time.NewTicker(3 * time.Second)
			defer tick.Stop()
			for {
				phase, line := "", names[""]
				if s := p.panelState(); s != nil {
					phase = s.Phase
					line = fmt.Sprintf("%s · %s", names[phase], time.Since(s.Since).Round(time.Second))
				}
				if phase != shown {
					shown = phase
					systray.SetIcon(icons[phase])
					systray.SetTooltip("Magpie Link · " + names[phase])
					if phase == "" {
						again.Disable()
					} else {
						again.Enable()
					}
				}
				status.SetTitle(line)
				select {
				case <-open.ClickedCh:
					openBrowser(p.panelURL())
				case <-again.ClickedCh:
					p.requestControl("reconnect")
				case <-quit.ClickedCh:
					systray.Quit()
					return
				case <-tick.C:
				}
			}
		}()
	}, nil)
	return nil
}
