package aadmanager

// aad: additional authenticated data for AEAD encryption of logs and audits sent to sinks

type ContextType string

const (
	ContextLog   ContextType = "log"
	ContextAudit ContextType = "audit"
)

type AAD struct {
	Version   string
	Context   ContextType
	Service   string
	Component string
	Env       string
}
