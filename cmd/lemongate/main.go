package main

import (
	"context"
	"errors"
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
		return fmt.Errorf("usage: lemongate init|configure|run|export-ca|version")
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
		port := fs.Int("port", 8443, "public HTTPS port when --origin is omitted")
		fs.StringVar(&c.Origin, "origin", "", "primary public HTTPS origin, including the listen port")
		fs.Var((*originsFlag)(&c.Aliases), "alias", "additional public HTTPS origin (repeatable)")
		fs.StringVar(&c.Upstream, "upstream", "http://127.0.0.1:13305", "loopback Lemonade origin")
		fs.StringVar(&c.AdminKeyFile, "admin-key-file", "", "Lemonade admin key file")
		fs.StringVar(&c.PasswordFile, "password-file", "", "initial local portal password file")
		fs.StringVar(&c.Username, "username", "admin", "initial local username")
		fs.StringVar(&c.TLS, "tls", "internal", "internal, acme or external")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if c.Origin == "" {
			primary, aliases, err := app.DiscoverOrigins(*port)
			if err != nil {
				return err
			}
			c.Origin = primary
			c.Aliases = append(c.Aliases, aliases...)
		} else {
			suppliedPort := false
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "port" {
					suppliedPort = true
				}
			})
			if suppliedPort {
				return errors.New("use --port with automatic discovery, or include the port in --origin")
			}
		}
		abs, err := filepath.Abs(*state)
		if err != nil {
			return err
		}
		if err = app.Init(abs, c); err != nil {
			return err
		}
		fmt.Println("Initialised LemonGate. Keep the state directory and secret files private.")
		for _, value := range c.Origins() {
			fmt.Println("HTTPS address:", value)
		}
		return nil
	case "configure":
		auto := fs.Bool("auto", false, "discover hostname and optional default-interface IPv4, replacing origins")
		port := fs.Int("port", 8443, "HTTPS port for --auto discovery")
		origin := fs.String("origin", "", "primary public HTTPS origin, including the listen port")
		var aliases originsFlag
		fs.Var(&aliases, "alias", "replacement additional HTTPS origin (repeatable)")
		clear := fs.Bool("clear-aliases", false, "remove all additional origins")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *auto {
			if *origin != "" || *clear || len(aliases) > 0 {
				return errors.New("use --auto or explicit origin/alias options, not both")
			}
			primary, discovered, err := app.DiscoverOrigins(*port)
			if err != nil {
				return err
			}
			*origin = primary
			aliases = discovered
			*clear = true
		} else {
			suppliedPort := false
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "port" {
					suppliedPort = true
				}
			})
			if suppliedPort {
				return errors.New("--port requires --auto; otherwise include the port in --origin")
			}
		}
		if !*auto && *clear && len(aliases) != 0 {
			return errors.New("use --alias or --clear-aliases, not both")
		}
		if *origin == "" && len(aliases) == 0 && !*clear {
			return errors.New("configure requires --origin, --alias or --clear-aliases")
		}
		if err := app.ConfigureOrigins(*state, *origin, []string(aliases), *clear || len(aliases) > 0); err != nil {
			return err
		}
		fmt.Println("Updated LemonGate origins. Restart LemonGate and update native Lemonade's allowed_origins to match.")
		updated, err := app.Load(*state)
		if err != nil {
			return fmt.Errorf("origins saved but readback failed: %w", err)
		}
		for _, value := range updated.Origins() {
			fmt.Println("HTTPS address:", value)
		}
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

// originsFlag accepts repeated, explicit origins instead of parsing a comma-delimited authority.
type originsFlag []string

func (o *originsFlag) String() string         { return fmt.Sprint([]string(*o)) }
func (o *originsFlag) Set(value string) error { *o = append(*o, value); return nil }
