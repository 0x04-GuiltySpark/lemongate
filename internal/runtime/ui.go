package runtime

import (
	"embed"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
)

//go:embed ui/*
var portalFiles embed.FS

// writePortalFiles refreshes release-owned public assets on every start, so an
// existing state volume receives the same UI as a fresh installation.
func writePortalFiles(state, username string) error {
	dir := filepath.Join(state, "ui")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create portal assets: %w", err)
	}
	entries, err := portalFiles.ReadDir("ui")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		data, err := portalFiles.ReadFile("ui/" + entry.Name())
		if err != nil {
			return err
		}
		if entry.Name() == "login.template" {
			data = []byte(strings.ReplaceAll(string(data), "@@LOCAL_USERNAME@@", html.EscapeString(username)))
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), data, 0600); err != nil {
			return fmt.Errorf("write portal asset %s: %w", entry.Name(), err)
		}
	}
	return nil
}
