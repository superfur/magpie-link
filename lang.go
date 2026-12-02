package main

import (
	"os"
	"strings"
)

// version 在发布时与 git 标签保持一致。
const version = "1.0.2"

// 界面语言：默认英文。配置里的 language 或环境变量 MAGPIE_LINK_LANG 设为 zh 时用中文，环境变量优先。
var chinese = isChinese(os.Getenv("MAGPIE_LINK_LANG"))

func isChinese(name string) bool { return strings.HasPrefix(strings.ToLower(name), "zh") }

func setLanguage(name string) {
	if os.Getenv("MAGPIE_LINK_LANG") == "" {
		chinese = isChinese(name)
	}
}

func tr(en, zh string) string {
	if chinese {
		return zh
	}
	return en
}

func language() string { return tr("en", "zh") }

// message 是按当前语言显示的固定错误，可用 errors.Is 比较。
type message struct{ en, zh string }

func (m *message) Error() string { return tr(m.en, m.zh) }
