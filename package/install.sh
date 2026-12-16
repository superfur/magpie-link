#!/bin/sh
# 安装步骤在程序里，三个系统相同；这里只去掉 macOS 给下载文件加的隔离标记。
cd "$(dirname "$0")" || exit 1
if [ "$(uname -s)" = Darwin ]; then xattr -d com.apple.quarantine ./magpie-link 2>/dev/null || :; fi
chmod +x ./magpie-link 2>/dev/null || :
exec ./magpie-link install "$@"
