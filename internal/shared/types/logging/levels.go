package types

type LogLevel int

const (
	Debug LogLevel = iota
	Info
	Success
	Warn
	Error
	Security
	Fatal
)

func (l LogLevel) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Info:
		return "INFO"
	case Success:
		return "SUCCESS"
	case Warn:
		return "WARN"
	case Error:
		return "ERROR"
	case Security:
		return "SECURITY"
	case Fatal:
		return "FATAL"
	default:
		return "UNKNOWN"
	}
}
