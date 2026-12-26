package types

type Mode string

const (
	// === NORMAL OPERATION ===
	ModeNormal Mode = "NORMAL"

	// === DEGRADED BUT FUNCTIONAL ===
	// Non-critical subsystems are disabled
	ModeDegraded Mode = "DEGRADED"

	// === RESTRICTED ===
	// Write operations limited, safety-first
	ModeRestricted Mode = "RESTRICTED"

	// === READ ONLY / SAFE STATE ===
	// No mutations allowed
	ModeReadOnly Mode = "READ_ONLY"

	// === EMERGENCY ===
	// Active containment, isolation, human intervention required
	ModeEmergency Mode = "EMERGENCY"

	// === MAINTENANCE ===
	// Operator-initiated controlled downtime
	ModeMaintenance Mode = "MAINTENANCE"

	// === BOOTSTRAP ===
	// Initial startup phase
	ModeBootstrap Mode = "BOOTSTRAP"

	// === SHUTDOWN ===
	// Graceful shutdown in progress
	ModeShutdown Mode = "SHUTDOWN"
)
