package native

import (
	"io"
	"log/slog"
)

func testNativeLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
