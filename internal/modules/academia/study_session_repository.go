package academia

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// StudySessionQuery narrows a List. Zero-value fields mean "no filter".
type StudySessionQuery struct {
	From, To string
	BlockID  *uuid.UUID
	CourseID *uuid.UUID
	Status   domain.Status
}

// StudySessionRepository is the study_sessions repository: the generic
// scheduling engine's write-path (embedded) plus domain reads and mutations.
type StudySessionRepository interface {
	scheduling.OccurrenceStore[*models.StudySession]
	scheduling.OccurrenceReader
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.StudySession, error)
	List(ctx context.Context, q StudySessionQuery) ([]*models.StudySession, error)
	SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error
	SetLog(ctx context.Context, id uuid.UUID, hours *float64, notes string, completedAt *time.Time) error
	DeleteFutureByBlock(ctx context.Context, blockID uuid.UUID, from string) error
}

type studySessionRepository struct {
	*scheduling.OccurrenceRepo[*models.StudySession] // engine write-path + (templateId,date) index
	coll                                             *mongo.Collection
	logger                                           *logging.Logger
}

func NewStudySessionRepository(db *mongo.Database, logger *logging.Logger) StudySessionRepository {
	name := models.StudySessionCollection()
	r := &studySessionRepository{
		OccurrenceRepo: scheduling.NewOccurrenceRepo[*models.StudySession](db, name, logger),
		coll:           db.Collection(name),
		logger:         logger,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"blockId": 1}, Options: options.Index().SetName("blockId_index")},
		{Keys: bson.M{"courseId": 1}, Options: options.Index().SetName("courseId_index")},
		{Keys: bson.M{"status": 1}, Options: options.Index().SetName("status_index")},
	}); err != nil {
		panic("academia: failed to create study_sessions indexes: " + err.Error())
	}
	return r
}

func (r *studySessionRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.StudySession, error) {
	var s models.StudySession
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&s)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &s, nil
}

func (r *studySessionRepository) List(ctx context.Context, q StudySessionQuery) ([]*models.StudySession, error) {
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
	if q.BlockID != nil {
		filter["blockId"] = *q.BlockID
	}
	if q.CourseID != nil {
		filter["courseId"] = *q.CourseID
	}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}, {Key: "time", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.StudySession
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *studySessionRepository) SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, completedAt *time.Time) error {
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

// SetLog records the study log and marks the session done.
func (r *studySessionRepository) SetLog(ctx context.Context, id uuid.UUID, hours *float64, notes string, completedAt *time.Time) error {
	set := bson.M{"status": domain.StatusDone, "notes": notes, "updated_at": time.Now().UTC()}
	unset := bson.M{}
	if hours != nil {
		set["hoursLogged"] = *hours
	} else {
		unset["hoursLogged"] = ""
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

// DeleteFutureByBlock deletes a block's sessions with date >= from that are not
// done (future, unprotected). Done sessions are kept as history.
func (r *studySessionRepository) DeleteFutureByBlock(ctx context.Context, blockID uuid.UUID, from string) error {
	_, err := r.coll.DeleteMany(ctx, bson.M{
		"blockId": blockID,
		"date":    bson.M{"$gte": from},
		"status":  bson.M{"$ne": domain.StatusDone},
	})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *studySessionRepository) Occurrences(ctx context.Context, from, to string, f scheduling.Filter) ([]scheduling.CalendarItem, error) {
	items, err := r.List(ctx, StudySessionQuery{From: from, To: to, Status: f.Status})
	if err != nil {
		return nil, err
	}
	out := make([]scheduling.CalendarItem, 0, len(items))
	for _, s := range items {
		out = append(out, scheduling.CalendarItem{
			ID: s.UUID, Date: s.Date, Time: s.Time, Title: s.Title,
			Module: domain.ModuleAcademia, Kind: "study", Status: s.Status,
		})
	}
	return out, nil
}

func (r *studySessionRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
