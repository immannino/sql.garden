package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// writeReport puts a report in a new temporary folder only this user can read,
// and returns its path.
func writeReport(html string) (string, error) {
	dir, err := os.MkdirTemp("", "sqlgarden-report-*")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "report.html")
	return path, os.WriteFile(path, []byte(html), 0o600)
}

// PrintReport opens an exported report in the default browser, which shows its
// print dialog so it can be saved as a PDF. Not for templates: a browser would
// load the remote images their notes may link to.
func (a *App) PrintReport(ctx context.Context, html string) error {
	if a.locked(ctx) {
		return errors.New("PDF export isn't available in a template window; export HTML instead")
	}
	path, err := writeReport(html)
	if err != nil {
		return err
	}
	return application.Get().Browser.OpenFile(path)
}
