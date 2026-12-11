package main

import (
	app "github.com/0x04-GuiltySpark/lemongate/internal/runtime"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedFileSetupRetainsOnlyHashAndManagedAdmin(t *testing.T) {
	root := t.TempDir()
	admin := filepath.Join(root, "admin")
	password := filepath.Join(root, "password")
	for file, value := range map[string]string{admin: "admin-credential-fixture-12345", password: "browser-password-fixture-12345"} {
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	state := filepath.Join(root, "state")
	args := []string{"init", "--managed-secrets", "--state", state, "--origin", "https://gateway.test:8443", "--admin-key-file", admin, "--password-file", password, "--authcrunch", os.Args[0]}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	c, err := app.Load(state)
	if err != nil {
		t.Fatal(err)
	}
	if c.PasswordFile != "" || !strings.HasPrefix(c.PasswordHash, "bcrypt:14:") || !strings.HasPrefix(c.AdminKeyFile, state+string(os.PathSeparator)) {
		t.Fatal("credentials not managed")
	}
	if err := os.Remove(admin); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(password); err != nil {
		t.Fatal(err)
	}
	if value, err := app.ReadSecret(c.AdminKeyFile); err != nil || value != "admin-credential-fixture-12345" {
		t.Fatal("managed admin unavailable", err)
	}
	before, err := os.ReadFile(filepath.Join(state, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := run(args); err == nil {
		t.Fatal("managed file setup overwrote existing state")
	}
	after, err := os.ReadFile(filepath.Join(state, "config.json"))
	if err != nil || string(before) != string(after) {
		t.Fatal("existing state changed", err)
	}
	if strings.Contains(string(before), "browser-password-fixture-12345") {
		t.Fatal("plaintext browser password persisted")
	}
}
