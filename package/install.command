#!/bin/sh
# macOS 上双击运行，与 Windows 的 install.cmd 相同。
exec sh "$(dirname "$0")/install.sh"
