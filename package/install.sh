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
# ml 和 ml-reconnect：与 Windows 相同的短命令。不覆盖别的程序留下的同名文件。
bin="$HOME/.local/bin"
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
 *":$bin:"*) ;;
 *)
  case "${SHELL##*/}" in
   zsh) rc="$HOME/.zshrc" ;;
   bash) if [ "$(uname -s)" = Darwin ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
   *) rc="$HOME/.profile" ;;
  esac
  if ! grep -q '# Magpie Link commands' "$rc" 2>/dev/null; then
   printf '\n# Magpie Link commands\nexport PATH="$HOME/.local/bin:$PATH"\n' >> "$rc"
  fi
  ;;
esac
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
  # 托盘图标是独立的小进程，只读取上面那个服务的状态；这个构建不带托盘时跳过。
  launchctl bootout "gui/$(id -u)/$label.tray" 2>/dev/null || :
  if "$dest" has-tray; then
   tmp=$(mktemp "$dir/.magpie-link.XXXXXX")
   plutil -create xml1 "$tmp"
   plutil -insert Label -string "$label.tray" "$tmp"
   plutil -insert ProgramArguments -xml '<array/>' "$tmp"
   plutil -insert ProgramArguments.0 -string "$dest" "$tmp"
   plutil -insert ProgramArguments.1 -string tray "$tmp"
   plutil -insert RunAtLoad -bool true "$tmp"
   plutil -insert LimitLoadToSessionType -string Aqua "$tmp"
   mv -f "$tmp" "$dir/$label.tray.plist"
   launchctl bootstrap "gui/$(id -u)" "$dir/$label.tray.plist" || :
  fi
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
  # 桌面环境登录时启动托盘图标；没有托盘的环境里这个文件不起作用。
  auto="${XDG_CONFIG_HOME:-$HOME/.config}/autostart"
  mkdir -p "$auto"
  printf '[Desktop Entry]\nType=Application\nName=Magpie Link\nExec="%s" tray\nX-GNOME-Autostart-enabled=true\n' "$dest" > "$auto/magpie-link-tray.desktop"
  ;;
esac
# 等后台实例就绪再返回，避免紧接着运行 ui 时另起一个前台实例抢占端口。
"$dest" wait || echo 'The service has not answered yet; check its log before running "magpie-link ui". 后台服务尚未就绪，运行 ui 前请先查看日志。' >&2
# 图形版（--gui）：再安装 CC GUI（https://github.com/zhukunpenglinyutong/desktop-cc-gui），固定为本版本测试过的那一版。
install_ccgui() {
 version=1.2.7
 if [ ! -d "$HOME/.ccgui-next" ]; then # 已经用过 CC GUI 的电脑不重复安装
  case "$(uname -s)-$(uname -m)" in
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
  if [ "$(uname -s)" = Darwin ]; then
   mkdir "$work/mount"
   hdiutil attach -nobrowse -readonly -mountpoint "$work/mount" "$work/$file" >/dev/null
   app=$(find "$work/mount" -maxdepth 1 -name '*.app' | head -n 1)
   mkdir -p "$HOME/Applications"
   rm -rf "$HOME/Applications/$(basename "$app")"
   cp -R "$app" "$HOME/Applications/"
   hdiutil detach "$work/mount" >/dev/null
   open "$HOME/Applications/$(basename "$app")"
  else
   mv -f "$work/$file" "$HOME/.local/bin/cc-gui"
   chmod 755 "$HOME/.local/bin/cc-gui"
   nohup "$HOME/.local/bin/cc-gui" >/dev/null 2>&1 &
  fi
  rm -rf "$work"
  # CC GUI 第一次启动时创建数据目录，渠道写在那里。
  i=0
  while [ ! -d "$HOME/.ccgui-next" ] && [ "$i" -lt 30 ]; do sleep 1; i=$((i + 1)); done
 fi
 if "$dest" ccgui; then
  echo 'CC GUI is ready: pick a project folder and chat. Restart CC GUI if the Magpie Link channel does not show up.'
  echo 'CC GUI 已就绪：选择项目目录即可开始对话。没有看到 Magpie Link 渠道时重启一次 CC GUI。'
 else
  echo 'CC GUI is installed, but the Magpie Link channel was not added. See the message above. CC GUI 已安装，但没有加入 Magpie Link 渠道，原因见上一条信息。' >&2
 fi
}
echo 'Installed and started. Open a new terminal and run ml to start Claude Code, or ml-reconnect to restore the tunnel. Panel: ~/.local/bin/magpie-link ui'
echo '已安装并启动。打开新终端，运行 ml 启动 Claude Code，运行 ml-reconnect 恢复隧道。图形面板：~/.local/bin/magpie-link ui'
if [ "${1:-}" = --gui ]; then install_ccgui; fi
