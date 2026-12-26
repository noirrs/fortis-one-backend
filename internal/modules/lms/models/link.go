// Package models holds the lms module's own persisted types. The academic
// data synced from Canvas lives in the academia module's collections; this
// package stores only the allowlist/link bookkeeping that is lms's domain.
package models

import (
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
)

// CourseLinkCollection is the Mongo collection name for course links.
func CourseLinkCollection() string { return "lms_links" }

// Sync status values recorded on a CourseLink after each sync attempt.
const (
	SyncStatusOK    = "ok"
	SyncStatusError = "error"
)

// CourseLink is the opt-in allowlist entry tying one approved Canvas course to
// the Fortis academia Course it syncs into. The existence of a link == the
// course is approved for sync; no link == the Canvas course is a discovery
// candidate the operator has not approved (and may never, e.g. an orientation shell).
type CourseLink struct {
	models.BaseModel `bson:",inline"`
	CanvasCourseID   int64      `bson:"canvasCourseId" json:"canvasCourseId"`
	CanvasName       string     `bson:"canvasName" json:"canvasName"`
	FortisCourseID   uuid.UUID  `bson:"fortisCourseId" json:"fortisCourseId"`
	LastSyncedAt     *time.Time `bson:"lastSyncedAt,omitempty" json:"lastSyncedAt,omitempty"`
	LastSyncStatus   string     `bson:"lastSyncStatus,omitempty" json:"lastSyncStatus,omitempty"`
	LastSyncError    string     `bson:"lastSyncError,omitempty" json:"lastSyncError,omitempty"`
}
