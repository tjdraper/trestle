package service

import (
	"context"
	"log/slog"
	"sync"
)

// levelHandler passes each record's level to the writer under it, for a destination that files
// lines by level, such as the unified log or the journal. slog's text handler writes each record
// with one Write call, so the writer sees the level of the line it's given.
type levelHandler struct {
	slog.Handler
	w *levelWriter
}

type levelWriter struct {
	mu    sync.Mutex
	level slog.Level
	write func(level slog.Level, line []byte)
}

func newLevelHandler(write func(level slog.Level, line []byte), replace func([]string, slog.Attr) slog.Attr) slog.Handler {
	w := &levelWriter{write: write}
	return levelHandler{Handler: slog.NewTextHandler(w, &slog.HandlerOptions{ReplaceAttr: replace}), w: w}
}

func (w *levelWriter) Write(line []byte) (int, error) {
	w.write(w.level, line)
	return len(line), nil
}

func (h levelHandler) Handle(ctx context.Context, r slog.Record) error {
	h.w.mu.Lock()
	defer h.w.mu.Unlock()
	h.w.level = r.Level
	return h.Handler.Handle(ctx, r)
}

func (h levelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return levelHandler{Handler: h.Handler.WithAttrs(attrs), w: h.w}
}

func (h levelHandler) WithGroup(name string) slog.Handler {
	return levelHandler{Handler: h.Handler.WithGroup(name), w: h.w}
}

// withoutTimeAndLevel leaves out what the unified log and the journal record themselves.
func withoutTimeAndLevel(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey) {
		return slog.Attr{}
	}
	return a
}
