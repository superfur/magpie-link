package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"
	"log"
	"os"
	"path/filepath"
)

// storedSecret 只读已保存的凭据，不提示输入，供后台和面板使用。
func (p Profile) storedSecret(kind string) (string, error) { return storedFor(p.credentialID(kind)) }

func storedFor(id string) (string, error) {
	v, e := keyring.Get("magpie-link", id)
	if e == nil && v != "" {
		return v, nil
	}
	if saved := fileSecrets()[id]; saved != "" {
		return saved, nil
	}
	if e == nil {
		e = errors.New(tr("the stored credential is empty", "凭据为空"))
	}
	return "", e
}

// credentialFile 是没有系统密码库时的退路（例如只有命令行的 Linux），只在用户同意后写入，仅本账号可读。
func credentialFile() (string, error) {
	path, e := configPath()
	return filepath.Join(filepath.Dir(path), "credentials"), e
}

func fileSecrets() map[string]string {
	all := map[string]string{}
	if file, e := credentialFile(); e == nil {
		if data, e := os.ReadFile(file); e == nil {
			_ = json.Unmarshal(data, &all)
		}
	}
	return all
}

// saveFileSecret 写入一项凭据；value 为空时删除它。
func saveFileSecret(id, value string) error {
	file, e := credentialFile()
	if e != nil {
		return e
	}
	all := fileSecrets()
	if value == "" {
		if _, ok := all[id]; !ok {
			return nil
		}
		delete(all, id)
	} else {
		all[id] = value
	}
	data, e := json.Marshal(all)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(file), ".credentials-*") // CreateTemp 的权限就是 0600
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(data)
	if closeErr := tmp.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(tmp.Name(), file)
}

func (p Profile) secret(kind string, update bool, requireStore bool) (string, error) {
	return secretFor(p.credentialID(kind), kind, update, requireStore)
}

// secretFor 读取一项凭据；没有保存过（或要求更新）时在终端询问并保存。
func secretFor(id, kind string, update bool, requireStore bool) (string, error) {
	if !update {
		if v, e := storedFor(id); e == nil {
			return v, nil
		}
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf(tr("run magpie-link setup in a terminal first to store the %s", "请先在终端运行 magpie-link setup 保存 %s"), kind)
	}
	fmt.Fprintf(os.Stderr, tr("Enter %s (hidden while typing): ", "输入 %s（输入时隐藏）："), kind)
	b, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if e != nil {
		return "", e
	}
	if len(b) == 0 {
		return "", errors.New(tr("the value is empty", "密码为空"))
	}
	value := string(b)
	if e = keyring.Set("magpie-link", id, value); e == nil {
		return value, saveFileSecret(id, "") // 密码库可用了，就不再留文件里的旧值
	}
	if !requireStore {
		log.Print(tr("The system keychain is unavailable; automatic reconnects still work until this process exits", "系统密码库不可用，本次运行期间仍可自动重连"))
		return value, nil
	}
	file, fileErr := credentialFile()
	if fileErr != nil {
		return "", fileErr
	}
	if fileSecrets()[id] == "" { // 已经同意过存文件的，更新时不再重复询问
		w := newWizard()
		w.say(tr("This system has no usable keychain (%v).", "这个系统没有可用的密码库（%v）。"), e)
		yes, askErr := w.confirm(fmt.Sprintf(tr("Keep it unencrypted in %s, readable only by your account?", "改为不加密保存在 %s，仅你的账号可读？"), file), false)
		if askErr != nil {
			return "", askErr
		}
		if !yes {
			return "", errors.New(tr("the credential was not stored. Log in with a private key or ssh-agent instead, or use magpie-link run, which keeps the password in memory", "凭据没有保存。可改用私钥或 ssh-agent 登录，或用 magpie-link run，它只把密码留在内存里"))
		}
	}
	return value, saveFileSecret(id, value)
}
