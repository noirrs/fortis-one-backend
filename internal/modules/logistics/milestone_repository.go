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
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// MilestoneQuery narrows a milestone List. Zero-value fields mean "no filter".
type MilestoneQuery struct {
	Category string // normalized (uppercase) by the service before querying
}

// MilestoneRepository is plain Mongo CRUD over the logistics_milestones collection.
type MilestoneRepository interface {
	Create(ctx context.Context, m *models.Milestone) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Milestone, error)
	List(ctx context.Context, q MilestoneQuery) ([]*models.Milestone, error)
	Update(ctx context.Context, m *models.Milestone) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type milestoneRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

// NewMilestoneRepository wires a MilestoneRepository and ensures its indexes.
func NewMilestoneRepository(db *mongo.Database, logger *logging.Logger) MilestoneRepository {
	r := &milestoneRepository{coll: db.Collection(models.MilestoneCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"category": 1}, Options: options.Index().SetName("category_index")},
		{Keys: bson.M{"date": 1}, Options: options.Index().SetName("date_index")},
	}); err != nil {
		panic("logistics: failed to create milestones indexes: " + err.Error())
	}
	return r
}

func (r *milestoneRepository) Create(ctx context.Context, m *models.Milestone) error {
	m.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, m); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *milestoneRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Milestone, error) {
	var m models.Milestone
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

func (r *milestoneRepository) List(ctx context.Context, q MilestoneQuery) ([]*models.Milestone, error) {
	filter := bson.M{}
	if q.Category != "" {
		filter["category"] = q.Category
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Milestone
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *milestoneRepository) Update(ctx context.Context, m *models.Milestone) error {
	m.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": m.UUID}, m)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *milestoneRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *milestoneRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
