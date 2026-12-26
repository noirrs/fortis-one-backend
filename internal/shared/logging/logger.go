package logging

import (
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/keys"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

type Logger struct {
	mu    sync.Mutex
	sink  Sink
	level types.LogLevel // minimum log level
	ctx   Context
	kmu   *keys.KeyManager
}

type LogBuilder struct {
	logger *Logger
	fields map[string]any
}

func New(sink Sink, level types.LogLevel, kmu *keys.KeyManager, ctx Context) *Logger {
	return &Logger{
		sink:  sink,
		level: level,
		kmu:   kmu,
		ctx:   ctx,
	}
}

func (l *Logger) Log(level types.LogLevel, msg types.LogMessage, fields map[string]any) {
	if l == nil {
		return // no-op when logger is nil (e.g. in tests)
	}
	if level < l.level {
		return
	}

	entry := types.LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Message:   msg,
		Fields:    fields,
		Component: l.ctx.Component,
		Mode:      l.ctx.Mode,
		TraceID:   l.ctx.TraceID,
	}

	l.mu.Lock()

	defer l.mu.Unlock()

	l.sink.Write(entry)

	if level == types.Fatal {
		panic("fatal log emitted")
	}
}

func (l *Logger) Debug(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Debug, msg, fields)
}

func (l *Logger) Info(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Info, msg, fields)
}

func (l *Logger) Success(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Success, msg, fields)
}

func (l *Logger) Warn(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Warn, msg, fields)
}

func (l *Logger) Error(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Error, msg, fields)
}

func (l *Logger) Security(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Security, msg, fields)
}

func (l *Logger) Fatal(msg types.LogMessage, fields map[string]any) {
	l.Log(types.Fatal, msg, fields)
}

// WithField returns a LogBuilder for fluent-style field addition.
// Safe to call on a nil Logger — the resulting builder is a no-op.
func (l *Logger) WithField(key string, value any) *LogBuilder {
	return &LogBuilder{
		logger: l, // may be nil; LogBuilder methods guard against this
		fields: map[string]any{key: value},
	}
}

// Error logs an error message with accumulated fields
func (b *LogBuilder) Error(msg types.LogMessage) {
	b.logger.Log(types.Error, msg, b.fields)
}

// Info logs an info message with accumulated fields
func (b *LogBuilder) Info(msg types.LogMessage) {
	b.logger.Log(types.Info, msg, b.fields)
}

// Debug logs a debug message with accumulated fields
func (b *LogBuilder) Debug(msg types.LogMessage) {
	b.logger.Log(types.Debug, msg, b.fields)
}

// Warn logs a warn message with accumulated fields
func (b *LogBuilder) Warn(msg types.LogMessage) {
	b.logger.Log(types.Warn, msg, b.fields)
}

// Success logs a success message with accumulated fields
func (b *LogBuilder) Success(msg types.LogMessage) {
	b.logger.Log(types.Success, msg, b.fields)
}

// Security logs a security notice with accumulated fields
func (b *LogBuilder) Security(msg types.LogMessage) {
	b.logger.Log(types.Security, msg, b.fields)
}

// Fatal logs a fatal message with accumulated fields
func (b *LogBuilder) Fatal(msg types.LogMessage) {
	b.logger.Log(types.Fatal, msg, b.fields)
}

// WithField adds an additional field to the builder and returns itself for chaining
func (b *LogBuilder) WithField(key string, value any) *LogBuilder {
	b.fields[key] = value
	return b
}

func NewID() string {
	return uuid.NewString()
}
