package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Run owns both children. Any child exit stops its sibling; context cancellation
// forwards SIGTERM, waits a bounded grace period, then reaps both processes.
func Run(ctx context.Context, state, authcrunch, adapter string) error {
	state, err := filepath.Abs(state)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(state, ".run.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("another LemonGate runtime owns this state directory")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	c, err := Load(state)
	if err != nil {
		return err
	}
	var password string
	if c.PasswordHash == "" {
		password, err = ReadSecret(c.PasswordFile)
		if err != nil {
			return err
		}
	}
	adminSecret, err := ReadSecret(c.AdminKeyFile)
	if err != nil {
		return err
	}
	signing, err := ReadSecret(filepath.Join(state, "signing-key"))
	if err != nil {
		return err
	}
	for _, p := range []string{state, filepath.Join(state, "run"), filepath.Join(state, "data"), filepath.Join(state, "config")} {
		if err = os.MkdirAll(p, 0700); err != nil {
			return err
		}
		if err = os.Chmod(p, 0700); err != nil {
			return err
		}
	}
	if err = writePortalFiles(state, c.Username); err != nil {
		return err
	}
	content, err := Caddyfile(state, c, signing)
	if err != nil {
		return err
	}
	configPath := filepath.Join(state, "Caddyfile")
	if err = os.WriteFile(configPath, []byte(content), 0600); err != nil {
		return err
	}
	socket, ca := Paths(state)
	if info, e := os.Lstat(socket); e == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("adapter socket path is not a socket")
		}
		conn, e := net.DialTimeout("unix", socket, time.Second)
		if e == nil {
			conn.Close()
			return errors.New("adapter socket already active")
		}
		if e = os.Remove(socket); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	secrets := []string{password, adminSecret, signing, c.PasswordHash, strings.TrimPrefix(c.PasswordHash, "bcrypt:14:")}
	env := append(safeEnvironment(os.Environ()), "XDG_DATA_HOME="+filepath.Join(state, "data"), "XDG_CONFIG_HOME="+filepath.Join(state, "config"))
	if c.PasswordHash == "" {
		env = append(env, "AUTHP_ADMIN_USER="+c.Username, "AUTHP_ADMIN_EMAIL="+c.Username+"@lemongate.local", "AUTHP_ADMIN_SECRET="+password)
	}
	if c.Federation != nil {
		secret, e := ReadSecret(c.Federation.ClientSecretFile)
		if e != nil {
			return e
		}
		env = append(env, "LEMONGATE_OAUTH_SECRET="+secret)
		secrets = append(secrets, secret)
	}
	aliases, err := json.Marshal(c.Aliases)
	if err != nil {
		return err
	}
	a := exec.Command(adapter)
	a.Env = append(safeEnvironment(os.Environ()), "LEMONGATE_SOCKET="+socket, "LEMONGATE_UPSTREAM="+c.Upstream, "LEMONGATE_ORIGIN="+c.Origin, "LEMONGATE_ALIASES="+string(aliases), "LEMONGATE_ADMIN_KEY_FILE="+c.AdminKeyFile, "LEMONGATE_CA_FILE="+ca)
	b := exec.Command(authcrunch, "run", "--config", configPath, "--adapter", "caddyfile")
	b.Env = env
	children := []*exec.Cmd{a, b}
	logs := &redactedLog{dst: os.Stderr, secrets: secrets}
	done := make(chan error, 2)
	started := 0
	for _, child := range children {
		child.Stdout = logs
		child.Stderr = logs
		if e := child.Start(); e != nil {
			err = fmt.Errorf("start child: %w", e)
			break
		}
		started++
		go func(cmd *exec.Cmd) { done <- cmd.Wait() }(child)
	}
	if err == nil {
		select {
		case <-ctx.Done():
		case e := <-done:
			started--
			if e == nil {
				err = errors.New("runtime child exited unexpectedly")
			} else {
				err = errors.New("runtime child failed")
			}
		}
	}
	for _, child := range children {
		if child.Process != nil {
			_ = child.Process.Signal(syscall.SIGTERM)
		}
	}
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for started > 0 {
		select {
		case <-done:
			started--
		case <-timer.C:
			for _, child := range children {
				if child.Process != nil {
					_ = child.Process.Kill()
				}
			}
			for started > 0 {
				<-done
				started--
			}
		}
	}
	return err
}

// Avoid implicit credential-bearing forward proxies in either child.
func safeEnvironment(env []string) []string {
	out := make([]string, 0, len(env))
	for _, s := range env {
		name, _, _ := strings.Cut(s, "=")
		switch strings.ToUpper(name) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "AUTHP_ADMIN_USER", "AUTHP_ADMIN_EMAIL", "AUTHP_ADMIN_SECRET", "LEMONGATE_OAUTH_SECRET", "LEMONGATE_SOCKET", "LEMONGATE_UPSTREAM", "LEMONGATE_ORIGIN", "LEMONGATE_ALIASES", "LEMONGATE_ADMIN_KEY_FILE", "LEMONGATE_CA_FILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME":
			continue
		}
		out = append(out, s)
	}
	return out
}
