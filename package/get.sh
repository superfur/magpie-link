#!/bin/sh
# 一行安装（macOS 和 Linux），也用于升级：
#   curl -fsSL https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.sh | sh
# 下载最新版本，按 SHA256SUMS 校验，然后运行 magpie-link install。后面的参数原样传给 install。
set -eu
base="${MAGPIE_LINK_BASE_URL:-https://github.com/superfur/magpie-link/releases/latest/download}"

fetch() {
 if command -v curl >/dev/null 2>&1; then curl -fsSL -o "$2" "$1"
 elif command -v wget >/dev/null 2>&1; then wget -qO "$2" "$1"
 else echo 'curl or wget is required · 需要 curl 或 wget' >&2; exit 1; fi
}

main() {
 case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo 'On Windows, run in PowerShell · Windows 请在 PowerShell 里运行: irm https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.ps1 | iex' >&2; exit 1 ;;
 esac
 case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "No build for $(uname -m) · 没有适用于 $(uname -m) 的版本" >&2; exit 1 ;;
 esac
 file="magpie-link-cli-$os-$arch.tar.gz"
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 echo "Downloading Magpie Link · 正在下载 Magpie Link ($os-$arch)"
 fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS"
 fetch "$base/$file" "$tmp/$file"
 want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
 if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$file"); else got=$(shasum -a 256 "$tmp/$file"); fi
 if [ -z "$want" ] || [ "${got%% *}" != "$want" ]; then
  echo 'The download does not match its checksum; nothing was installed. 下载内容与校验和不符，未安装。' >&2
  exit 1
 fi
 mkdir "$tmp/app"
 tar -xzf "$tmp/$file" -C "$tmp/app"
 # 经管道运行时标准输入是脚本本身，提问要从终端读取。
 if (: </dev/tty) 2>/dev/null; then "$tmp/app/magpie-link" install "$@" </dev/tty
 else "$tmp/app/magpie-link" install "$@"; fi
}

main "$@"
