package main

import (
	"context"
	"log/slog"
	"sync/atomic"
)

// verboseLogging reflete l'option "Logging" du partage actif :
//   - desactive : seuls les niveaux INFO et ERROR sont journalises ;
//   - active : DEBUG, INFO, WARN et ERROR sont journalises, ainsi que toutes
//     les lignes rx/tx (dont les evenements sans rapport avec un stream).
//
// Le marqueur de developpement "debug" force le mode verbeux.
var verboseLogging atomic.Bool

// setStreamLogging applique l'option Logging d'un partage. Le marqueur de
// developpement debugEnabled garde la priorite (mode verbeux permanent).
func setStreamLogging(enabled bool) {
	verboseLogging.Store(debugEnabled || enabled)
}

func streamLoggingActive() bool {
	return verboseLogging.Load()
}

// allowedLogLevel filtre les niveaux a l'ecriture et a la lecture du journal.
// Hors mode verbeux, les avertissements (WARN) et traces de debogage (DEBUG)
// sont masques.
func allowedLogLevel(level slog.Level, verbose bool) bool {
	if verbose {
		return true
	}
	return level == slog.LevelInfo || level >= slog.LevelError
}

// levelFilterHandler enveloppe un handler slog et applique allowedLogLevel a
// chaque enregistrement. Le handler sous-jacent doit etre configure en
// LevelDebug pour que les records DEBUG atteignent ce filtre.
type levelFilterHandler struct {
	next    slog.Handler
	verbose *atomic.Bool
}

func (h *levelFilterHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if !allowedLogLevel(level, h.verbose.Load()) {
		return false
	}
	return h.next.Enabled(ctx, level)
}

func (h *levelFilterHandler) Handle(ctx context.Context, record slog.Record) error {
	if !allowedLogLevel(record.Level, h.verbose.Load()) {
		return nil
	}
	return h.next.Handle(ctx, record)
}

func (h *levelFilterHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &levelFilterHandler{next: h.next.WithAttrs(attrs), verbose: h.verbose}
}

func (h *levelFilterHandler) WithGroup(name string) slog.Handler {
	return &levelFilterHandler{next: h.next.WithGroup(name), verbose: h.verbose}
}
