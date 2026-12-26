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

// GoalQuery narrows a List. Zero-value fields mean "no filter".
type GoalQuery struct {
	Status   models.GoalStatus
	Category string
}

// GoalRepository is the Mongo CRUD interface over goals.
type GoalRepository interface {
	Create(ctx context.Context, g *models.Goal) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Goal, error)
	List(ctx context.Context, q GoalQuery) ([]*models.Goal, error)
	Update(ctx context.Context, g *models.Goal) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type goalRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewGoalRepository(db *mongo.Database, logger *logging.Logger) GoalRepository {
	r := &goalRepository{coll: db.Collection(models.GoalCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.D{{Key: "status", Value: 1}, {Key: "dueDate", Value: 1}}, Options: options.Index().SetName("status_dueDate_index")},
		{Keys: bson.M{"category": 1}, Options: options.Index().SetName("category_index")},
	}); err != nil {
		panic("goals: failed to create goals indexes: " + err.Error())
	}
	return r
}

func (r *goalRepository) Create(ctx context.Context, g *models.Goal) error {
	g.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, g); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *goalRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Goal, error) {
	var g models.Goal
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&g)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &g, nil
}

func (r *goalRepository) List(ctx context.Context, q GoalQuery) ([]*models.Goal, error) {
	filter := bson.M{}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	if q.Category != "" {
		filter["category"] = q.Category
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "dueDate", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Goal
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *goalRepository) Update(ctx context.Context, g *models.Goal) error {
	g.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": g.UUID}, g)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *goalRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *goalRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
