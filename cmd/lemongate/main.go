package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	app "github.com/0x04-GuiltySpark/lemongate/internal/runtime"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "lemongate:", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: lemongate init|run|export-ca|version")
	}
	if args[0] == "version" {
		fmt.Println(version)
		return nil
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	state := fs.String("state", "/state", "private state directory")
	switch args[0] {
	case "init":
		c := app.Config{}
		fs.StringVar(&c.Origin, "origin", "", "public HTTPS origin")
		fs.StringVar(&c.Upstream, "upstream", "http://127.0.0.1:13305", "loopback Lemonade origin")
		fs.StringVar(&c.AdminKeyFile, "admin-key-file", "", "Lemonade admin key file")
		fs.StringVar(&c.PasswordFile, "password-file", "", "initial local portal password file")
		fs.StringVar(&c.Username, "username", "admin", "initial local username")
		fs.StringVar(&c.TLS, "tls", "internal", "internal, acme or external")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		abs, err := filepath.Abs(*state)
		if err != nil {
			return err
		}
		if err = app.Init(abs, c); err != nil {
			return err
		}
		fmt.Println("Initialised LemonGate. Keep the state directory and secret files private.")
		return nil
	case "export-ca":
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		b, _, err := app.PublicCA(*state)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(b)
		return err
	case "run":
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		dir := filepath.Dir(executable)
		auth := fs.String("authcrunch", filepath.Join(dir, "authcrunch"), "AuthCrunch executable")
		adapter := fs.String("adapter", filepath.Join(dir, "lemongate-adapter"), "adapter executable")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return app.Run(ctx, *state, *auth, *adapter)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
