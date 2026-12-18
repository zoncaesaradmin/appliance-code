package sdk

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// OpenLogger creates a JSON logger writing to stdout and, if configured, the
// existing app log directory provided by the appliance. Call closeLog on exit.
func OpenLogger(path string) (logger *slog.Logger, closeLog func() error, err error) {
	if path == "" {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil)), func() error { return nil }, nil
	}
	if !filepath.IsAbs(path) {
		return nil, nil, errors.New("application log path must be absolute")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0644)
	if err != nil {
		return nil, nil, err
	}
	output := io.MultiWriter(file, os.Stdout)
	return slog.New(slog.NewJSONHandler(output, nil)), file.Close, nil
}
