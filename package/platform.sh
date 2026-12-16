#!/bin/sh
# 由 magpie-link install / uninstall 调用（内嵌在程序里），只做 macOS 和 Linux 各自特有的事。
# 用法：platform.sh install|uninstall|ccgui service|commands。退出码 3：没有可用的自启动机制。
set -eu
action=$1
mode=${2:-service}
system=$(uname -s)
bin="$HOME/.local/bin"
dest="$bin/magpie-link"
label=local.magpie-link
agents="$HOME/Library/LaunchAgents"
config="${XDG_CONFIG_HOME:-$HOME/.config}"
units="$config/systemd/user"
desktop="$config/autostart/magpie-link-tray.desktop"
# su、sudo 或某些 SSH 登录不带这个变量，systemctl --user 需要它。
if [ "$system" = Linux ] && [ -z "${XDG_RUNTIME_DIR:-}" ] && [ -d "/run/user/$(id -u)" ]; then
 XDG_RUNTIME_DIR="/run/user/$(id -u)"
 export XDG_RUNTIME_DIR
fi

# 结束由本程序启动、但不归服务管理的后台实例和托盘；ml 会话不受影响。
stop_processes() {
 command -v pkill >/dev/null 2>&1 || return 0
 pkill -u "$(id -u)" -f "^$dest (background|run|tray)" 2>/dev/null || :
}

remove_service() {
 if [ "$system" = Darwin ]; then
  launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || :
  launchctl bootout "gui/$(id -u)/$label.tray" 2>/dev/null || :
  rm -f "$agents/$label.plist" "$agents/$label.tray.plist"
 else
  if [ -e "$units/magpie-link.service" ]; then
   systemctl --user disable --now magpie-link.service >/dev/null 2>&1 || :
   rm -f "$units/magpie-link.service"
   systemctl --user daemon-reload 2>/dev/null || :
  fi
  rm -f "$desktop"
 fi
}

install_files() {
 mkdir -p "$bin"
 if [ "$MAGPIE_LINK_SOURCE" != "$dest" ]; then
  tmp=$(mktemp "$bin/.magpie-link.XXXXXX")
  trap 'rm -f "$tmp"' EXIT
  cp "$MAGPIE_LINK_SOURCE" "$tmp"
  chmod 755 "$tmp"
  # 浏览器下载的文件带隔离标记，不去掉的话 macOS 会拦下后台服务。
  if [ "$system" = Darwin ]; then xattr -d com.apple.quarantine "$tmp" 2>/dev/null || :; fi
  mv -f "$tmp" "$dest"
 fi
 for name in ml ml-reconnect; do
  if [ -e "$bin/$name" ] && ! grep -q magpie-link "$bin/$name" 2>/dev/null; then
   echo "Kept the existing $bin/$name; it does not belong to Magpie Link. 保留了已有的 $bin/$name，它不属于 Magpie Link。" >&2
   continue
  fi
  if [ "$name" = ml ]; then
   printf '#!/bin/sh\nexec "%s" claude "$@"\n' "$dest" > "$bin/$name"
  else
   printf '#!/bin/sh\nexec "%s" reconnect\n' "$dest" > "$bin/$name"
  fi
  chmod 755 "$bin/$name"
 done
 # 新终端要能直接找到 ml：~/.local/bin 不在 PATH 里时，写进登录 shell 的启动文件。
 case ":$PATH:" in
  *":$bin:"*) return 0 ;;
 esac
 case "${SHELL##*/}" in
  zsh) rc="$HOME/.zshrc" ;;
  bash) if [ "$system" = Darwin ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
  *) rc="$HOME/.profile" ;;
 esac
 if ! grep -q '# Magpie Link commands' "$rc" 2>/dev/null; then
  printf '\n# Magpie Link commands\nexport PATH="$HOME/.local/bin:$PATH"\n' >> "$rc"
 fi
}

# write_agent 名字 参数：生成一个登录时启动的 LaunchAgent 并立即加载。
write_agent() {
 plist="$agents/$1.plist"
 new=$(mktemp "$agents/.magpie-link.XXXXXX")
 plutil -create xml1 "$new"
 plutil -insert Label -string "$1" "$new"
 plutil -insert ProgramArguments -xml '<array/>' "$new"
 plutil -insert ProgramArguments.0 -string "$dest" "$new"
 plutil -insert ProgramArguments.1 -string "$2" "$new"
 plutil -insert RunAtLoad -bool true "$new"
 if [ "$2" = tray ]; then
  plutil -insert LimitLoadToSessionType -string Aqua "$new"
 else
  plutil -insert KeepAlive -xml '<dict><key>SuccessfulExit</key><false/></dict>' "$new"
  plutil -insert ThrottleInterval -integer 10 "$new"
 fi
 mv -f "$new" "$plist"
 launchctl bootout "gui/$(id -u)/$1" 2>/dev/null || :
 # 刚 bootout 的服务要过一会儿才能重新加载。
 for _ in 1 2 3 4 5; do
  if launchctl bootstrap "gui/$(id -u)" "$plist" 2>/dev/null; then return 0; fi
  sleep 1
 done
 return 1
}

install_service() {
 if [ "$system" = Darwin ]; then
  mkdir -p "$agents"
  write_agent "$label" background || return 3 # 经 SSH 登录、没有桌面会话时：下次登录桌面才会加载
  if "$dest" has-tray; then write_agent "$label.tray" tray || :; fi
  return 0
 fi
 if [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]; then
  mkdir -p "$config/autostart"
  printf '[Desktop Entry]\nType=Application\nName=Magpie Link\nExec="%s" tray\nX-GNOME-Autostart-enabled=true\n' "$dest" > "$desktop"
  nohup "$dest" tray >/dev/null 2>&1 &
 fi
 command -v systemctl >/dev/null 2>&1 || return 3
 systemctl --user show-environment >/dev/null 2>&1 || return 3
 mkdir -p "$units"
 cat > "$units/magpie-link.service" <<'UNIT'
[Unit]
Description=Magpie Link SSH tunnel
[Service]
ExecStart="%h/.local/bin/magpie-link" background
Restart=on-failure
RestartSec=5
[Install]
WantedBy=default.target
UNIT
 systemctl --user daemon-reload
 systemctl --user enable magpie-link.service >/dev/null 2>&1
 systemctl --user restart magpie-link.service
 # 没有桌面的服务器：退出 SSH 登录后用户服务会被一起结束，打开 linger 才能一直运行。
 if [ -z "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]; then
  loginctl enable-linger >/dev/null 2>&1 ||
   echo 'The tunnel stops when you log out of this server. To keep it running: sudo loginctl enable-linger $USER · 退出登录后隧道会停止；要让它一直运行，请执行 sudo loginctl enable-linger $USER' >&2
 fi
}

# 图形版：再安装 CC GUI（https://github.com/zhukunpenglinyutong/desktop-cc-gui），固定为本版本测试过的那一版。
install_ccgui() {
 version=1.2.7
 if [ ! -d "$HOME/.ccgui-next" ]; then # 已经用过 CC GUI 的电脑不重复安装
  if [ "$system" = Linux ] && [ -z "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]; then
   echo 'CC GUI needs a desktop; on this terminal-only system use ml instead. CC GUI 需要桌面环境；这里只有命令行，请使用 ml。' >&2
   return 0
  fi
  case "$system-$(uname -m)" in
   Darwin-arm64) file="ccgui_${version}_aarch64.dmg"; sum=f9cb3098fe25a6ff2df9b9a2dc2c4eef3160a95508c5fc1f698df067df1ef326 ;;
   Darwin-x86_64) file="ccgui_${version}_x86_64.dmg"; sum=1a9affa46fee8ff4b9e59f2aa43ae8005a4babbd9d0ee43021225e4546097510 ;;
   Linux-x86_64) file="CC.GUI_${version}_amd64.AppImage"; sum=03538975cad4504123884f989512340ed9c05c7787a1924128c32707abe66e01 ;;
   *) echo 'CC GUI has no package for this system. Install it by hand, then run: magpie-link ccgui · CC GUI 没有适用于本系统的安装包，请手动安装后运行 magpie-link ccgui。' >&2; return 0 ;;
  esac
  work=$(mktemp -d)
  echo "Downloading CC GUI $version ... 正在下载 CC GUI $version ……"
  curl -fL -o "$work/$file" "https://github.com/zhukunpenglinyutong/desktop-cc-gui/releases/download/v$version/$file"
  if command -v sha256sum >/dev/null 2>&1; then actual=$(sha256sum "$work/$file"); else actual=$(shasum -a 256 "$work/$file"); fi
  if [ "${actual%% *}" != "$sum" ]; then
   rm -rf "$work"
   echo 'The CC GUI download does not match its checksum; nothing was installed. CC GUI 安装包校验和不符，未安装。' >&2
   return 1
  fi
  if [ "$system" = Darwin ]; then
   mkdir "$work/mount"
   hdiutil attach -nobrowse -readonly -mountpoint "$work/mount" "$work/$file" >/dev/null
   app=$(find "$work/mount" -maxdepth 1 -name '*.app' | head -n 1)
   mkdir -p "$HOME/Applications"
   rm -rf "$HOME/Applications/$(basename "$app")"
   cp -R "$app" "$HOME/Applications/"
   hdiutil detach "$work/mount" >/dev/null
   open "$HOME/Applications/$(basename "$app")"
  else
   mv -f "$work/$file" "$bin/cc-gui"
   chmod 755 "$bin/cc-gui"
   nohup "$bin/cc-gui" >/dev/null 2>&1 &
  fi
  rm -rf "$work"
  # CC GUI 第一次启动时创建数据目录，渠道写在那里。
  i=0
  while [ ! -d "$HOME/.ccgui-next" ] && [ "$i" -lt 30 ]; do sleep 1; i=$((i + 1)); done
 fi
 "$dest" ccgui
}

case "$action" in
 install)
  stop_processes
  install_files
  if [ "$mode" = commands ]; then remove_service; exit 0; fi
  code=0
  install_service || code=$?
  exit "$code"
  ;;
 uninstall)
  remove_service
  stop_processes
  for name in ml ml-reconnect; do
   if grep -q magpie-link "$bin/$name" 2>/dev/null; then rm -f "$bin/$name"; fi
  done
  rm -f "$dest"
  ;;
 ccgui) install_ccgui ;;
 *) exit 2 ;;
esac
