package types

import (
	"github.com/noirrs/fortis-one-backend/internal/shared/types/system"
	"time"
)

type LogEntry struct {
	ServiceName string         `json:"service_name"`
	Timestamp   time.Time      `json:"ts"`
	Level       LogLevel       `json:"level"`
	Message     LogMessage     `json:"msg"` // controlled, not free-text
	Fields      map[string]any `json:"fields,omitempty"`
	Component   string         `json:"component"`
	Mode        types.Mode     `json:"mode"`
	TraceID     string         `json:"trace_id,omitempty"`
	SpanID      string         `json:"span_id,omitempty"`
	Environment Environment    `json:"env"`
}
