package logging

import (
	"io"
	"log/slog"
	"time"

	"github.com/lmittmann/tint"
)

func New(appEnv string, output io.Writer) *slog.Logger {
	if appEnv == "development" {
		return slog.New(tint.NewTextHandler(output, &tint.Options{TimeFormat: time.TimeOnly}))
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
