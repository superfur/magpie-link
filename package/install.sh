#!/bin/sh
set -eu
cd "$(dirname "$0")"
./magpie-link setup
dest="$HOME/.local/bin/magpie-link"
mkdir -p "$HOME/.local/bin"
tmp=$(mktemp "$HOME/.local/bin/.magpie-link.XXXXXX")
trap 'rm -f "$tmp"' EXIT
cp ./magpie-link "$tmp"
chmod 755 "$tmp"
mv -f "$tmp" "$dest"
case "$(uname -s)" in
 Darwin)
  label=local.magpie-link
  dir="$HOME/Library/LaunchAgents"
  mkdir -p "$dir" "$HOME/Library/Logs"
  plist="$dir/$label.plist"
  tmp=$(mktemp "$dir/.magpie-link.XXXXXX")
  plutil -create xml1 "$tmp"
  plutil -insert Label -string "$label" "$tmp"
  plutil -insert ProgramArguments -xml '<array/>' "$tmp"
  plutil -insert ProgramArguments.0 -string "$dest" "$tmp"
  plutil -insert RunAtLoad -bool true "$tmp"
  plutil -insert KeepAlive -xml '<dict><key>SuccessfulExit</key><false/></dict>' "$tmp"
  plutil -insert ThrottleInterval -integer 10 "$tmp"
  plutil -insert StandardErrorPath -string "$HOME/Library/Logs/magpie-link.log" "$tmp"
  mv -f "$tmp" "$plist"
  launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || :
  launchctl bootstrap "gui/$(id -u)" "$plist"
  ;;
 Linux)
  dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
  mkdir -p "$dir"
  cat > "$dir/magpie-link.service" <<'UNIT'
[Unit]
Description=Magpie SSH forwarding
[Service]
ExecStart="%h/.local/bin/magpie-link"
Restart=on-failure
RestartSec=5
[Install]
WantedBy=default.target
UNIT
  systemctl --user daemon-reload
  systemctl --user enable magpie-link.service
  systemctl --user restart magpie-link.service
  ;;
esac
# 等后台实例就绪再返回，避免紧接着运行 ui 时另起一个前台实例抢占端口。
"$dest" wait || echo 'The service has not answered yet; check its log before running "magpie-link ui". 后台服务尚未就绪，运行 ui 前请先查看日志。' >&2
echo 'Installed and started. Open the panel with: ~/.local/bin/magpie-link ui'
echo '已安装并启动。打开图形面板：~/.local/bin/magpie-link ui'
