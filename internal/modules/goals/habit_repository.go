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
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// HabitRepository is the Mongo CRUD interface over habits. Many habits may be
// active at once; ListActive returns all of them.
type HabitRepository interface {
	Create(ctx context.Context, h *models.Habit) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Habit, error)
	List(ctx context.Context, activeOnly bool) ([]*models.Habit, error)
	ListActive(ctx context.Context) ([]*models.Habit, error)
	Update(ctx context.Context, h *models.Habit) error
	Delete(ctx context.Context, id uuid.UUID) error
	Deactivate(ctx context.Context, id uuid.UUID) error
	SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error
}

type habitRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewHabitRepository(db *mongo.Database, logger *logging.Logger) HabitRepository {
	r := &habitRepository{coll: db.Collection(models.HabitCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"active": 1}, Options: options.Index().SetName("active_index")},
	}); err != nil {
		panic("goals: failed to create habits indexes: " + err.Error())
	}
	return r
}

func (r *habitRepository) Create(ctx context.Context, h *models.Habit) error {
	h.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, h); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *habitRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Habit, error) {
	var h models.Habit
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&h)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &h, nil
}

func (r *habitRepository) List(ctx context.Context, activeOnly bool) ([]*models.Habit, error) {
	filter := bson.M{}
	if activeOnly {
		filter["active"] = true
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Habit
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *habitRepository) ListActive(ctx context.Context) ([]*models.Habit, error) {
	return r.List(ctx, true)
}

func (r *habitRepository) Update(ctx context.Context, h *models.Habit) error {
	h.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": h.UUID}, h)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *habitRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *habitRepository) Deactivate(ctx context.Context, id uuid.UUID) error {
	res, err := r.coll.UpdateOne(ctx, bson.M{"uuid": id},
		bson.M{"$set": bson.M{"active": false, "updated_at": time.Now().UTC()}})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *habitRepository) SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error {
	res, err := r.coll.UpdateOne(ctx, bson.M{"uuid": id},
		bson.M{"$set": bson.M{"horizonDate": horizonDate, "updated_at": time.Now().UTC()}})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *habitRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
