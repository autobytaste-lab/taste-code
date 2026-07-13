// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Config struct and Logger implementation: initialization from env vars (TASTECODE_LOG_PATH/LEVEL), structured JSONL write to disk, session-scoped sub-loggers with per-session file routing, and trace path generation.
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Config controls the TasteCode operational logger.
type Config struct {
	Path       string
	Level      string
	AlsoStderr bool
	AddSource  bool
	Disabled   bool
}

// Logger writes structured JSONL operational events for monitoring and debugging.
type Logger struct {
	mu         sync.Mutex
	logger     *slog.Logger
	file       *os.File
	path       string
	rootDir    string
	level      string
	alsoStderr bool
	addSource  bool
	enabled    bool
}

var (
	defaultMu     sync.RWMutex
	defaultLogger = NewNop()
)

// InitFromEnv configures the process-wide logger from TASTECODE_LOG_* variables.
func InitFromEnv() (*Logger, error) {
	disabled := parseBoolEnv("TASTECODE_LOG_DISABLED") || strings.EqualFold(os.Getenv("TASTECODE_LOG_LEVEL"), "off")
	cfg := Config{
		Path:       os.Getenv("TASTECODE_LOG_FILE"),
		Level:      os.Getenv("TASTECODE_LOG_LEVEL"),
		AlsoStderr: parseBoolEnv("TASTECODE_LOG_STDERR"),
		AddSource:  parseBoolEnv("TASTECODE_LOG_SOURCE"),
		Disabled:   disabled,
	}
	l, err := New(cfg)
	if err != nil {
		return nil, err
	}
	SetDefault(l)
	return l, nil
}

// New creates a structured JSONL logger.
func New(cfg Config) (*Logger, error) {
	if cfg.Disabled {
		return NewNop(), nil
	}
	path := strings.TrimSpace(cfg.Path)
	if path == "" {
		path = DefaultLogPath()
	}
	rootDir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}

	var writer io.Writer = file
	if cfg.AlsoStderr {
		writer = io.MultiWriter(file, os.Stderr)
	}
	handler := slog.NewJSONHandler(writer, &slog.HandlerOptions{
		AddSource: cfg.AddSource,
		Level:     parseLevel(cfg.Level),
	})
	return &Logger{
		logger:     slog.New(handler),
		file:       file,
		path:       path,
		rootDir:    rootDir,
		level:      cfg.Level,
		alsoStderr: cfg.AlsoStderr,
		addSource:  cfg.AddSource,
		enabled:    true,
	}, nil
}

// NewNop returns a disabled logger.
func NewNop() *Logger {
	return &Logger{logger: slog.New(slog.NewJSONHandler(io.Discard, nil))}
}

// SetDefault replaces the process-wide logger.
func SetDefault(l *Logger) {
	if l == nil {
		l = NewNop()
	}
	defaultMu.Lock()
	defaultLogger = l
	defaultMu.Unlock()
}

// Default returns the process-wide logger.
func Default() *Logger {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultLogger
}

// DefaultLogPath returns the default operational log path.
func DefaultLogPath() string {
	return filepath.Join(DefaultLogDir(), "tastecode.jsonl")
}

// DefaultLogDir returns the default TasteCode log directory.
func DefaultLogDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".tastecode", "logs")
	}
	return filepath.Join(os.TempDir(), "tastecode", "logs")
}

// DefaultTracePath returns the default per-session trace path.
func DefaultTracePath(sessionID string) string {
	return tracePath(DefaultLogDir(), sessionID)
}

// DefaultSessionLogPath returns the default per-session operational log path.
func DefaultSessionLogPath(sessionID string) string {
	return sessionLogPath(DefaultLogDir(), sessionID)
}

// TracePath returns a per-session trace path next to this logger's log file.
func (l *Logger) TracePath(sessionID string) string {
	if l != nil && l.path != "" {
		return tracePath(filepath.Dir(l.path), sessionID)
	}
	return DefaultTracePath(sessionID)
}

// SessionLogPath returns the operational log path for a session using this logger's root directory.
func (l *Logger) SessionLogPath(sessionID string) string {
	if l != nil && l.rootDir != "" {
		return sessionLogPath(l.rootDir, sessionID)
	}
	return DefaultSessionLogPath(sessionID)
}

// ForSession creates a logger that writes to logs/sessions/<session-id>/tastecode.jsonl.
func (l *Logger) ForSession(sessionID string) (*Logger, error) {
	if l == nil || !l.enabled {
		return NewNop(), nil
	}
	return New(Config{
		Path:       l.SessionLogPath(sessionID),
		Level:      l.level,
		AlsoStderr: l.alsoStderr,
		AddSource:  l.addSource,
	})
}

// tracePath implements the trace path operation.
func tracePath(baseDir, sessionID string) string {
	name := sanitizePathComponent(sessionID)
	if name == "" {
		name = fmt.Sprintf("session-%d", time.Now().UnixMilli())
	}
	return filepath.Join(baseDir, "traces", name+".jsonl")
}

// sessionLogPath implements the session log path operation.
func sessionLogPath(baseDir, sessionID string) string {
	name := sanitizePathComponent(sessionID)
	if name == "" {
		name = fmt.Sprintf("session-%d", time.Now().UnixMilli())
	}
	return filepath.Join(baseDir, "sessions", name, "tastecode.jsonl")
}

// Path returns the active log file path, if file logging is enabled.
func (l *Logger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Enabled reports whether this logger writes events.
func (l *Logger) Enabled() bool {
	return l != nil && l.enabled
}

// Info records an informational monitoring event.
func (l *Logger) Info(msg string, args ...any) {
	if l == nil || !l.enabled {
		return
	}
	l.logger.Info(msg, args...)
}

// Debug records a debug monitoring event.
func (l *Logger) Debug(msg string, args ...any) {
	if l == nil || !l.enabled {
		return
	}
	l.logger.Debug(msg, args...)
}

// Error records an error monitoring event.
func (l *Logger) Error(msg string, err error, args ...any) {
	if l == nil || !l.enabled {
		return
	}
	if err != nil {
		args = append(args, slog.String("error", err.Error()))
	}
	l.logger.Error(msg, args...)
}

// Close closes the backing file.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

// Ctx returns a context annotated with common logger attributes.
func (l *Logger) Ctx(args ...any) *slog.Logger {
	if l == nil || l.logger == nil {
		return slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return l.logger.With(args...)
}

// FromContext returns a slog logger from context when one is present.
func FromContext(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return Default().logger
	}
	if l, ok := ctx.Value(contextKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return Default().logger
}

// IntoContext stores a slog logger in context.
func IntoContext(ctx context.Context, l *slog.Logger) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if l == nil {
		l = Default().logger
	}
	return context.WithValue(ctx, contextKey{}, l)
}

type contextKey struct{}

// parseLevel implements the parse level operation.
func parseLevel(value string) slog.Leveler {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// parseBoolEnv implements the parse bool env operation.
func parseBoolEnv(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// sanitizePathComponent implements the sanitize path component operation.
func sanitizePathComponent(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "._-")
}
