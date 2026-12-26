package logistics

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// MissionQuery narrows a List query. Zero-value fields mean "no filter".
type MissionQuery struct {
	From, To          string
	Category          string
	Status            domain.Status
	LinkedMilestoneID *uuid.UUID
}

// MissionRepository is the groundops_missions repository: the generic
// scheduling engine's write-path (Upsert/DeleteFuture/UpdateFuture) plus
// domain reads and single-item mutations.
type MissionRepository interface {
	scheduling.OccurrenceStore[*models.GroundOpsMission] // Upsert/DeleteFuture/UpdateFuture (embedded via the generic repo)
	scheduling.OccurrenceReader                          // Occurrences(ctx, from, to, Filter)
	InsertOneTime(ctx context.Context, m *models.GroundOpsMission) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.GroundOpsMission, error)
	// DeleteByUUID hard-deletes a single mission by its application id. Zero
	// matches returns ErrNotFound. Callers (the service) decide whether a
	// mission is eligible to delete — this is an unconditional removal.
	DeleteByUUID(ctx context.Context, id uuid.UUID) error
	List(ctx context.Context, q MissionQuery) ([]*models.GroundOpsMission, error)
	PatchContent(ctx context.Context, id uuid.UUID, set bson.M) error
	SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error
	// UnlinkByMilestone clears linkedMilestoneId on every mission linked to
	// milestoneID (used when the linked milestone is deleted). Zero matches is
	// not an error.
	UnlinkByMilestone(ctx context.Context, milestoneID uuid.UUID) error
	// Template-scoped cascades come from the embedded OccurrenceStore
	// (DeleteFutureUnprotected / UpdateFutureUnprotected), which the base
	// generic repo now filters by templateId — no domain-specific workaround.
}

type missionRepository struct {
	*scheduling.OccurrenceRepo[*models.GroundOpsMission] // engine write-path + partial index
	coll                                                 *mongo.Collection
	logger                                               *logging.Logger
}

// NewMissionRepository wires a MissionRepository over the given database,
// building both the embedded generic OccurrenceRepo (write-path + index) and
// the domain-facing collection handle against the same collection.
func NewMissionRepository(db *mongo.Database, logger *logging.Logger) MissionRepository {
	name := models.GroundOpsMissionCollection()
	return &missionRepository{
		OccurrenceRepo: scheduling.NewOccurrenceRepo[*models.GroundOpsMission](db, name, logger),
		coll:           db.Collection(name),
		logger:         logger,
	}
}

func (r *missionRepository) InsertOneTime(ctx context.Context, m *models.GroundOpsMission) error {
	m.TemplateID = nil // guarantee one-time
	m.BeforeCreate()
	if m.Status == "" {
		m.Status = domain.StatusPending
	}
	if _, err := r.coll.InsertOne(ctx, m); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *missionRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.GroundOpsMission, error) {
	var m models.GroundOpsMission
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&m)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &m, nil
}

func (r *missionRepository) DeleteByUUID(ctx context.Context, id uuid.UUID) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"uuid": id})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.DeletedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *missionRepository) List(ctx context.Context, q MissionQuery) ([]*models.GroundOpsMission, error) {
	filter := bson.M{}
	if q.From != "" || q.To != "" {
		d := bson.M{}
		if q.From != "" {
			d["$gte"] = q.From
		}
		if q.To != "" {
			d["$lte"] = q.To
		}
		filter["date"] = d
	}
	if q.Category != "" {
		filter["category"] = q.Category
	}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	if q.LinkedMilestoneID != nil {
		filter["linkedMilestoneId"] = *q.LinkedMilestoneID
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}, {Key: "time", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.GroundOpsMission
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *missionRepository) PatchContent(ctx context.Context, id uuid.UUID, set bson.M) error {
	set["detached"] = true
	set["updated_at"] = time.Now().UTC()
	res, err := r.coll.UpdateOne(ctx, bson.M{"uuid": id}, bson.M{"$set": set})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *missionRepository) SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error {
	set := bson.M{"status": status, "updated_at": time.Now().UTC()}
	upd := bson.M{"$set": set}
	if completedAt != nil {
		set["completedAt"] = completedAt
	} else {
		upd["$unset"] = bson.M{"completedAt": ""}
	}
	res, err := r.coll.UpdateOne(ctx, bson.M{"uuid": id}, upd)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *missionRepository) UnlinkByMilestone(ctx context.Context, milestoneID uuid.UUID) error {
	_, err := r.coll.UpdateMany(ctx,
		bson.M{"linkedMilestoneId": milestoneID},
		bson.M{"$unset": bson.M{"linkedMilestoneId": ""}, "$set": bson.M{"updated_at": time.Now().UTC()}})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *missionRepository) Occurrences(ctx context.Context, from, to string, f scheduling.Filter) ([]scheduling.CalendarItem, error) {
	q := MissionQuery{From: from, To: to, Status: f.Status}
	missions, err := r.List(ctx, q)
	if err != nil {
		return nil, err
	}
	items := make([]scheduling.CalendarItem, 0, len(missions))
	for _, m := range missions {
		items = append(items, scheduling.CalendarItem{
			ID: m.UUID, Date: m.Date, Time: m.Time, Title: m.Title, Subtitle: m.Category,
			Module: domain.ModuleLogistics, Kind: "mission", Status: m.Status,
		})
	}
	return items, nil
}

func (r *missionRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
