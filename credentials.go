package main

import (
	"errors"
	"fmt"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"
	"log"
	"os"
)

// storedSecret 只读系统密码库，不提示输入，供后台和面板使用。
func (p Profile) storedSecret(kind string) (string, error) { return storedFor(p.credentialID(kind)) }

func storedFor(id string) (string, error) {
	v, e := keyring.Get("magpie-link", id)
	if e == nil && v == "" {
		e = errors.New(tr("the stored credential is empty", "凭据为空"))
	}
	return v, e
}

func (p Profile) secret(kind string, update bool, requireStore bool) (string, error) {
	return secretFor(p.credentialID(kind), kind, update, requireStore)
}

// secretFor 读取一项凭据；没有保存过（或要求更新）时在终端询问并存入系统密码库。
func secretFor(id, kind string, update bool, requireStore bool) (string, error) {
	if !update {
		if p, e := keyring.Get("magpie-link", id); e == nil && p != "" {
			return p, nil
		}
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf(tr("run magpie-link setup in a terminal first to store the %s", "请先在终端运行 magpie-link setup 保存 %s"), kind)
	}
	fmt.Fprintf(os.Stderr, tr("Enter %s (hidden while typing, stored in the system keychain): ", "输入 %s（输入时隐藏，保存到本机系统密码库）："), kind)
	b, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if e != nil {
		return "", e
	}
	if len(b) == 0 {
		return "", errors.New(tr("the value is empty", "密码为空"))
	}
	value := string(b)
	if e = keyring.Set("magpie-link", id, value); e != nil {
		if requireStore {
			return "", fmt.Errorf(tr("cannot store the credential: %w", "保存密码失败：%w"), e)
		}
		log.Print(tr("The system keychain is unavailable; automatic reconnects still work until this process exits", "系统密码库不可用，本次运行期间仍可自动重连"))
	}
	return value, nil
}
