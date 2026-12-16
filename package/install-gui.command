#!/bin/sh
# macOS 上双击运行，与 Windows 的 install-gui.cmd 相同。
exec sh "$(dirname "$0")/install.sh" --gui
