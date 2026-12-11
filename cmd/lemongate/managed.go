package main

import (
	"context"
	"errors"
	"time"

	app "github.com/0x04-GuiltySpark/lemongate/internal/runtime"
)

func initManaged(state string, c app.Config, authcrunch string) error {
	session, err := app.BeginSetup(state)
	if err != nil {
		return err
	}
	defer session.Close()
	if _, found := session.Existing(); found {
		return errors.New("managed file setup is for new installations; use interactive init to update existing credentials")
	}
	admin, err := app.ReadSecret(c.AdminKeyFile)
	if err != nil {
		return err
	}
	password, err := app.ReadSecret(c.PasswordFile)
	if err != nil {
		return err
	}
	if err = app.ValidateAdminSecret(admin); err != nil {
		return err
	}
	if err = app.ValidateBrowserPassword(password); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	hash, err := hashBrowserPassword(ctx, authcrunch, password)
	if err != nil {
		return err
	}
	return session.Commit(c, admin, password, hash)
}
