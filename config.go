package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed config.example.json
var example []byte

type Profile struct {
	Address              string `json:"ssh_address"`
	User                 string `json:"ssh_user"`
	Fingerprint          string `json:"ssh_host_fingerprint"`
	LocalPort            int    `json:"local_port"`
	RemotePort           int    `json:"remote_port"`
	Model                string `json:"model"`
	SmallModel           string `json:"small_model"`
	GatewayRequiresToken bool   `json:"gateway_requires_token"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "magpie-link", "config.json"), nil
}
func initialize(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(example)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func loadProfile(path string) (Profile, error) {
	var p Profile
	data, err := os.ReadFile(path)
	if err != nil {
		return p, fmt.Errorf("读取配置失败，可先运行 init：%w", err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&p); err != nil {
		return p, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return p, errors.New("配置文件应只有一个 JSON 对象")
	}
	host, port, err := net.SplitHostPort(p.Address)
	n, numErr := strconv.Atoi(port)
	if err != nil || host == "" || numErr != nil || n < 1 || n > 65535 || strings.TrimSpace(p.User) == "" {
		return p, errors.New("请填写 ssh_address（主机:端口）和 ssh_user")
	}
	hash, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(p.Fingerprint, "SHA256:"))
	if !strings.HasPrefix(p.Fingerprint, "SHA256:") || err != nil || len(hash) != 32 {
		return p, errors.New("请填写 SSH 入口的 ED25519 SHA256 指纹")
	}
	if p.LocalPort < 1 || p.LocalPort > 65535 || p.RemotePort < 1 || p.RemotePort > 65535 {
		return p, errors.New("端口范围为 1–65535")
	}
	return p, nil
}
func loopback(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }
func (p Profile) credentialID(kind string) string {
	return fmt.Sprintf("%s-%x", kind, sha256.Sum256([]byte(p.Address+"\x00"+p.User+"\x00"+p.Fingerprint)))
}
