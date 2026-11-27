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
[Install]
WantedBy=default.target
UNIT
  systemctl --user daemon-reload
  systemctl --user enable magpie-link.service
  systemctl --user restart magpie-link.service
  ;;
esac
echo '已提交后台启动。用 ~/.local/bin/magpie-link status 确认网关就绪。'
