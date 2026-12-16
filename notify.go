package main

import (
	"os"
	"os/exec"
	"runtime"
)

// notify 发一条系统通知；系统没有对应工具时静默失败。文字只作为参数或环境变量传递，不拼进脚本。
func notify(title, text string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("osascript", "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", title, text)
	case "windows":
		cmd = exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", windowsToast)
		cmd.Env = append(os.Environ(), "MAGPIE_LINK_TITLE="+title, "MAGPIE_LINK_TEXT="+text)
		cmd.SysProcAttr = hiddenProcessAttrs()
	default:
		cmd = exec.Command("notify-send", "--app-name=Magpie Link", title, text)
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

const windowsToast = `$null = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
$xml = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$nodes = $xml.GetElementsByTagName('text')
$null = $nodes.Item(0).AppendChild($xml.CreateTextNode($env:MAGPIE_LINK_TITLE))
$null = $nodes.Item(1).AppendChild($xml.CreateTextNode($env:MAGPIE_LINK_TEXT))
$app = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($app).Show([Windows.UI.Notifications.ToastNotification]::new($xml))`
