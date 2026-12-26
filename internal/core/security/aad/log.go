package aadmanager

import (
	"fmt"
)

// aad: additional authenticated data for AEAD encryption of logs and audits sent to sinks

func GenerateForLog(service, component, env string) []byte {
	return []byte(
		fmt.Sprintf(
			"v1|ctx=log|svc=%s|cmp=%s|env=%s",
			service,
			component,
			env,
		),
	)
}
