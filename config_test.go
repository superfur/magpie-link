package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "config.json")
	if err := initialize(path); err != nil {
		t.Fatal(err)
	}
	if _, err := loadProfile(path); err == nil {
		t.Fatal("template fingerprint accepted")
	}
	valid := strings.Replace(string(example), "REPLACE_WITH_VERIFIED_ED25519_FINGERPRINT", base64.RawStdEncoding.EncodeToString(make([]byte, 32)), 1)
	if err := os.WriteFile(path, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	if err := initialize(path); !os.IsExist(err) {
		t.Fatalf("overwrote existing configuration: %v", err)
	}
	p, err := loadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.User != "example-user" || p.LocalPort != 13425 {
		t.Fatal("incorrect profile")
	}
	for _, bad := range []string{valid + "{}", strings.Replace(valid, "13425", "0", 1), strings.Replace(valid, "ssh_user", "password", 1)} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadProfile(path); err == nil {
			t.Fatal("invalid profile accepted")
		}
	}
	other := p
	other.Address = "other.example.org:22"
	if p.credentialID("password") == other.credentialID("password") || p.credentialID("password") == p.credentialID("token") {
		t.Fatal("credential scopes overlap")
	}
}
