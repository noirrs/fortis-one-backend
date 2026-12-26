package logging

import "github.com/noirrs/fortis-one-backend/internal/shared/types/system"

type Context struct {
	Component string
	Mode      types.Mode
	TraceID   string
}

func (l *Logger) WithContext(ctx Context) *Logger {
	l.ctx = ctx
	return l
}
