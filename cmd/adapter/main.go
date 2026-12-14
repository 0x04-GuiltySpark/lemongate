package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/0x04-GuiltySpark/lemongate/internal/adapter"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func run() error {
	var aliases []string
	if raw := os.Getenv("LEMONGATE_ALIASES"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &aliases); err != nil {
			return errors.New("LEMONGATE_ALIASES must be a JSON array of HTTPS origins")
		}
	}
	h, err := adapter.New(adapter.Config{Version: version, Upstream: os.Getenv("LEMONGATE_UPSTREAM"), Origin: os.Getenv("LEMONGATE_ORIGIN"), Aliases: aliases, AdminKeyFile: os.Getenv("LEMONGATE_ADMIN_KEY_FILE"), CAFile: os.Getenv("LEMONGATE_CA_FILE")})
	if err != nil {
		return err
	}
	defer h.Close()
	socket := os.Getenv("LEMONGATE_SOCKET")
	if socket == "" {
		socket = "/state/run/adapter.sock"
	}
	dir := filepath.Dir(socket)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	if info, e := os.Lstat(socket); e == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("refusing to replace a non-socket")
		}
		return errors.New("socket already exists; remove only after verifying previous adapter stopped")
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	defer os.Remove(socket)
	if err := os.Chmod(socket, 0600); err != nil {
		return err
	}
	server := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 64 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve adapter: %w", err)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
	return nil
}
