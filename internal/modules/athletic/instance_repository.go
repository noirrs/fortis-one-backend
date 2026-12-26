package athletic

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// InstanceQuery narrows a List query. Zero-value fields mean "no filter".
type InstanceQuery struct {
	From, To  string
	ProgramID *uuid.UUID
	Status    domain.Status
}

// InstanceRepository is the training_instances repository: the generic
// scheduling engine's write-path (embedded via the generic OccurrenceRepo)
// plus domain reads and single-item mutations.
type InstanceRepository interface {
	scheduling.OccurrenceStore[*models.TrainingInstance]
	scheduling.OccurrenceReader
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.TrainingInstance, error)
	List(ctx context.Context, q InstanceQuery) ([]*models.TrainingInstance, error)
	SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error
	SetLog(ctx context.Context, id uuid.UUID, actual *int, rpe *int, notes string, completedAt *time.Time) error
	DeleteFutureByProgram(ctx context.Context, programID uuid.UUID, from string) error
}

type instanceRepository struct {
	*scheduling.OccurrenceRepo[*models.TrainingInstance] // engine write-path + (templateId,date) index
	coll                                                 *mongo.Collection
	logger                                               *logging.Logger
}

// NewInstanceRepository wires an InstanceRepository and ensures domain indexes.
func NewInstanceRepository(db *mongo.Database, logger *logging.Logger) InstanceRepository {
	name := models.TrainingInstanceCollection()
	r := &instanceRepository{
		OccurrenceRepo: scheduling.NewOccurrenceRepo[*models.TrainingInstance](db, name, logger),
		coll:           db.Collection(name),
		logger:         logger,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"programId": 1}, Options: options.Index().SetName("programId_index")},
		{Keys: bson.M{"status": 1}, Options: options.Index().SetName("status_index")},
	}); err != nil {
		panic("athletic: failed to create training_instances indexes: " + err.Error())
	}
	return r
}

func (r *instanceRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.TrainingInstance, error) {
	var m models.TrainingInstance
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

func (r *instanceRepository) List(ctx context.Context, q InstanceQuery) ([]*models.TrainingInstance, error) {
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
	if q.ProgramID != nil {
		filter["programId"] = *q.ProgramID
	}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}, {Key: "sessionTime", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.TrainingInstance
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *instanceRepository) SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error {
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

// SetLog records the post-session log and marks the instance done.
func (r *instanceRepository) SetLog(ctx context.Context, id uuid.UUID, actual *int, rpe *int, notes string, completedAt *time.Time) error {
	set := bson.M{"status": domain.StatusDone, "logNotes": notes, "updated_at": time.Now().UTC()}
	unset := bson.M{}
	if actual != nil {
		set["actualDuration"] = *actual
	} else {
		unset["actualDuration"] = ""
	}
	if rpe != nil {
		set["rpe"] = *rpe
	} else {
		unset["rpe"] = ""
	}
	if completedAt != nil {
		set["completedAt"] = completedAt
	}
	upd := bson.M{"$set": set}
	if len(unset) > 0 {
		upd["$unset"] = unset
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

// DeleteFutureByProgram deletes a program's instances with date >= from that
// are not yet done (future, unprotected). Done rows are kept as history.
func (r *instanceRepository) DeleteFutureByProgram(ctx context.Context, programID uuid.UUID, from string) error {
	_, err := r.coll.DeleteMany(ctx, bson.M{
		"programId": programID,
		"date":      bson.M{"$gte": from},
		"status":    bson.M{"$ne": domain.StatusDone},
	})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *instanceRepository) Occurrences(ctx context.Context, from, to string, f scheduling.Filter) ([]scheduling.CalendarItem, error) {
	items, err := r.List(ctx, InstanceQuery{From: from, To: to, Status: f.Status})
	if err != nil {
		return nil, err
	}
	out := make([]scheduling.CalendarItem, 0, len(items))
	for _, m := range items {
		out = append(out, scheduling.CalendarItem{
			ID: m.UUID, Date: m.Date, Title: m.Title, Subtitle: m.Focus,
			Module: domain.ModuleAthletic, Kind: "training", Status: m.Status,
		})
	}
	return out, nil
}

func (r *instanceRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
