package main

import (
	"errors"
	"fmt"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"
	"log"
	"os"
)

func (p Profile) secret(kind string, update bool, requireStore bool) (string, error) {
	id := p.credentialID(kind)
	if !update {
		if p, e := keyring.Get("magpie-link", id); e == nil && p != "" {
			return p, nil
		}
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf("请先在终端运行 magpie-link %s 保存凭据", kind)
	}
	fmt.Fprintf(os.Stderr, "输入 %s（输入时隐藏，保存到本机系统密码库）：", kind)
	b, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if e != nil {
		return "", e
	}
	if len(b) == 0 {
		return "", errors.New("密码为空")
	}
	value := string(b)
	if e = keyring.Set("magpie-link", id, value); e != nil {
		if requireStore {
			return "", fmt.Errorf("保存密码失败：%w", e)
		}
		log.Print("系统密码库不可用，本次运行期间仍可自动重连")
	}
	return value, nil
}
