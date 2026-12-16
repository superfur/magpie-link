#!/bin/sh
# 图形版：同样的安装，外加 CC GUI。
exec sh "$(dirname "$0")/install.sh" --gui "$@"
