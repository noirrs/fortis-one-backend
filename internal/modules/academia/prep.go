package academia

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	logimodels "github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
)

// PrepStore is the narrow slice of logistics' MissionRepository that academia
// needs to attach ad-hoc prep tasks (one-time GroundOps missions) to an
// assessment milestone. logistics.MissionRepository satisfies it structurally;
// it is injected in bootstrap so academia never imports logistics behaviour,
// only the mission types it must pass. Mirrors auth.PasscodeLookup /
// passcode.SessionRevoker.
type PrepStore interface {
	InsertOneTime(ctx context.Context, m *logimodels.GroundOpsMission) error
	List(ctx context.Context, q logistics.MissionQuery) ([]*logimodels.GroundOpsMission, error)
	ShiftLinkedOpenOccurrences(ctx context.Context, milestoneID uuid.UUID, deltaDays int) (int, error)
	UnlinkByMilestone(ctx context.Context, milestoneID uuid.UUID) error
}
