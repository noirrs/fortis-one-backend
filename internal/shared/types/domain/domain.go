// Package domain holds the shared enums used across every domain module.
package domain

// Module is the life-area an item belongs to. There are exactly four — there is
// no "general" bucket (Logistics GroundOps missions are the catch-all).
type Module string

const (
	ModuleAthletic  Module = "athletic"
	ModuleLogistics Module = "logistics"
	ModuleAcademia  Module = "academia"
	ModuleCareer    Module = "career"
)

func (m Module) Valid() bool {
	switch m {
	case ModuleAthletic, ModuleLogistics, ModuleAcademia, ModuleCareer:
		return true
	default:
		return false
	}
}

// Priority ranks an actionable item.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

func (p Priority) Valid() bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent:
		return true
	default:
		return false
	}
}

// Status is the completion lifecycle of a schedulable occurrence.
type Status string

const (
	StatusPending    Status = "pending"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusSkipped    Status = "skipped"
)

func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusInProgress, StatusDone, StatusSkipped:
		return true
	default:
		return false
	}
}
