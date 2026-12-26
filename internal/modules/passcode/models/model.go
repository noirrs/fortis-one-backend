package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/shared/models"
)

type AccessLevel string

const (
	AccessLevelRead  AccessLevel = "read"  // cannot create any passcode, but can use its accessibleModules to access modules with read-only access
	AccessLevelWrite AccessLevel = "write" // cannot create any passcode, but can use its accessibleModules to access modules with read/write access
	AccessLevelAdmin AccessLevel = "admin" // can only create passcodes with an expiration date and cannot create passcodes with AccessLevelRoot but can create passcodes with AccessLevelAdmin or lower
	AccessLevelRoot  AccessLevel = "root"  // Highest level of access, the root key
)

var accessLevelRank = map[AccessLevel]int{
	AccessLevelRead:  0,
	AccessLevelWrite: 1,
	AccessLevelAdmin: 2,
	AccessLevelRoot:  3,
}

// AtLeast reports whether a is at or above min in the read < write < admin < root hierarchy.
func (a AccessLevel) AtLeast(min AccessLevel) bool {
	return accessLevelRank[a] >= accessLevelRank[min]
}

// GridPosition is a zero-indexed row/column coordinate in a matrix challenge grid.
// Stored on root and login-capable passcodes for future challenge-response authentication.
type GridPosition struct {
	Row int `bson:"row" json:"row"`
	Col int `bson:"col" json:"col"`
}

type Passcode struct {
	models.BaseModel  `bson:",inline"` // uuid will be used as passcode ID
	Name              string           `bson:"name" json:"name" validate:"required,min=3,max=50"` // unique name for the passcode, used for auditing purposes. it is not the passcode itself. it is just a name to identify the passcode. it can be the same as the passcode, but it is not recommended. it should be unique to avoid confusion.
	CreatedBy         uuid.UUID        `bson:"createdBy" json:"createdBy"`                        // passcode id which was used to create this passcode. nil for root passcode
	AccessLevel       AccessLevel      `bson:"accessLevel" json:"accessLevel" validate:"required,oneof=read write admin root"`
	AccessibleModules []string         `bson:"accessibleModules" json:"accessibleModules"`
	EncryptedPasscode string           `bson:"encryptedPasscode" json:"encryptedPasscode"`
	EncryptionType    string           `bson:"encryptionType" json:"encryptionType"`                   // default is argon2id, but can be changed to other encryption types in the future
	ExpiresAt         *time.Time       `bson:"expiresAt,omitempty" json:"expiresAt,omitempty"`         // after this date, the passcode will be expired and deleted from db. the auto deletion will be handled by a cron job.
	Location          string           `bson:"location" json:"location" validate:"required"`           // the location where the passcode was created. can be used for auditing purposes
	UsedCount         int              `bson:"usedCount" json:"usedCount"`                             // the number of times the passcode has been used, for auditing purposes.
	GridPositions     []GridPosition   `bson:"gridPositions,omitempty" json:"gridPositions,omitempty"` // remembered positions for matrix challenge-response login;
}

func (p *Passcode) BeforeCreate() {
	p.BaseModel.BeforeCreate()
	p.UsedCount = 0

	if p.AccessLevel != AccessLevelRoot {
		p.GridPositions = nil // only root passcodes can have grid positions
	}
}

func GetCollectionName() string {
	return "passcodes"
}

func (p *Passcode) BeforeUpdate() {
	p.BaseModel.BeforeUpdate()
}

// no soft delete. all passcodes are hard deleted.
