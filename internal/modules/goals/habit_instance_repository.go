package goals

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// HabitInstanceQuery narrows a List. Zero-value fields mean "no filter".
type HabitInstanceQuery struct {
	From, To string
	HabitID  *uuid.UUID
	Status   domain.Status
}

// HabitInstanceRepository is the habit_instances repository: the generic engine
// write-path (embedded) plus domain reads and status mutation. (No SetLog —
// habits log via status only; no OccurrenceReader yet — habits aren't in the
// calendar fan-out until a domain value for a cross-module habit exists.)
type HabitInstanceRepository interface {
	scheduling.OccurrenceStore[*models.HabitInstance]
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.HabitInstance, error)
	List(ctx context.Context, q HabitInstanceQuery) ([]*models.HabitInstance, error)
	// ListByHabits returns every instance for any of ids, date-ascending, in one
	// query (used to compute list stats without an N+1 per habit).
	ListByHabits(ctx context.Context, ids []uuid.UUID) ([]*models.HabitInstance, error)
	SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error
	DeleteFutureByHabit(ctx context.Context, habitID uuid.UUID, from string) error
}

type habitInstanceRepository struct {
	*scheduling.OccurrenceRepo[*models.HabitInstance]
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewHabitInstanceRepository(db *mongo.Database, logger *logging.Logger) HabitInstanceRepository {
	name := models.HabitInstanceCollection()
	r := &habitInstanceRepository{
		OccurrenceRepo: scheduling.NewOccurrenceRepo[*models.HabitInstance](db, name, logger),
		coll:           db.Collection(name),
		logger:         logger,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"habitId": 1}, Options: options.Index().SetName("habitId_index")},
		{Keys: bson.M{"status": 1}, Options: options.Index().SetName("status_index")},
	}); err != nil {
		panic("goals: failed to create habit_instances indexes: " + err.Error())
	}
	return r
}

func (r *habitInstanceRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.HabitInstance, error) {
	var m models.HabitInstance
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

func (r *habitInstanceRepository) List(ctx context.Context, q HabitInstanceQuery) ([]*models.HabitInstance, error) {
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
	if q.HabitID != nil {
		filter["habitId"] = *q.HabitID
	}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.HabitInstance
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *habitInstanceRepository) ListByHabits(ctx context.Context, ids []uuid.UUID) ([]*models.HabitInstance, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	cur, err := r.coll.Find(ctx,
		bson.M{"habitId": bson.M{"$in": ids}},
		options.Find().SetSort(bson.D{{Key: "date", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.HabitInstance
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *habitInstanceRepository) SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error {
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

func (r *habitInstanceRepository) DeleteFutureByHabit(ctx context.Context, habitID uuid.UUID, from string) error {
	_, err := r.coll.DeleteMany(ctx, bson.M{
		"habitId": habitID,
		"date":    bson.M{"$gte": from},
		"status":  bson.M{"$ne": domain.StatusDone},
	})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *habitInstanceRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
