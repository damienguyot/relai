package media

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/pion/logging"
)

// pionLoggerFactory branche les logs Pion (ICE, DTLS, SRTP) sur le logger du
// plugin. En mode debug, les traces ICE (pings STUN, paires de candidats) sont
// actives ; sinon seuls les avertissements et erreurs sont emis.
type pionLoggerFactory struct {
	debug   bool
	debugFn func() bool
	logger  *slog.Logger
}

func newPionLoggerFactory(debug bool, logger *slog.Logger) *pionLoggerFactory {
	return &pionLoggerFactory{debug: debug, logger: logger}
}

func newDynamicPionLoggerFactory(debugFn func() bool, logger *slog.Logger) *pionLoggerFactory {
	return &pionLoggerFactory{debugFn: debugFn, logger: logger}
}

func (f *pionLoggerFactory) debugActive() bool {
	if f.debugFn != nil {
		return f.debugFn()
	}
	return f.debug
}

func (f *pionLoggerFactory) NewLogger(scope string) logging.LeveledLogger {
	return &pionLogger{scope: scope, factory: f, logger: f.logger}
}

type pionLogger struct {
	scope   string
	factory *pionLoggerFactory
	logger  *slog.Logger
}

func (l *pionLogger) threshold() logging.LogLevel {
	if l.factory == nil || !l.factory.debugActive() {
		return logging.LogLevelWarn
	}
	switch strings.ToLower(l.scope) {
	case "agent", "ice", "mux", "udp":
		return logging.LogLevelTrace
	default:
		return logging.LogLevelDebug
	}
}

func (l *pionLogger) emit(level logging.LogLevel, msg string) {
	if l.logger == nil {
		return
	}
	if l.threshold() < level {
		return
	}
	switch level {
	case logging.LogLevelError:
		l.logger.Error("pion", "scope", l.scope, "msg", msg)
	case logging.LogLevelWarn:
		l.logger.Warn("pion", "scope", l.scope, "msg", msg)
	default:
		l.logger.Debug("pion", "scope", l.scope, "msg", msg)
	}
}

func (l *pionLogger) Trace(msg string) { l.emit(logging.LogLevelTrace, msg) }
func (l *pionLogger) Tracef(format string, args ...any) {
	l.emit(logging.LogLevelTrace, fmt.Sprintf(format, args...))
}
func (l *pionLogger) Debug(msg string) { l.emit(logging.LogLevelDebug, msg) }
func (l *pionLogger) Debugf(format string, args ...any) {
	l.emit(logging.LogLevelDebug, fmt.Sprintf(format, args...))
}
func (l *pionLogger) Info(msg string) { l.emit(logging.LogLevelInfo, msg) }
func (l *pionLogger) Infof(format string, args ...any) {
	l.emit(logging.LogLevelInfo, fmt.Sprintf(format, args...))
}
func (l *pionLogger) Warn(msg string) { l.emit(logging.LogLevelWarn, msg) }
func (l *pionLogger) Warnf(format string, args ...any) {
	l.emit(logging.LogLevelWarn, fmt.Sprintf(format, args...))
}
func (l *pionLogger) Error(msg string) { l.emit(logging.LogLevelError, msg) }
func (l *pionLogger) Errorf(format string, args ...any) {
	l.emit(logging.LogLevelError, fmt.Sprintf(format, args...))
}
