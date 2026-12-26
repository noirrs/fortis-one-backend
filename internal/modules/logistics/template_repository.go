// Package logistics holds the Logistics module's repositories and services —
// GroundOps templates/missions and their scheduling plumbing.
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

// TemplateRepository is the plain Mongo CRUD interface over the
// groundops_templates collection.
type TemplateRepository interface {
	Create(ctx context.Context, t *models.GroundOpsTemplate) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.GroundOpsTemplate, error)
	List(ctx context.Context, activeOnly bool) ([]*models.GroundOpsTemplate, error)
	ListActive(ctx context.Context) ([]*models.GroundOpsTemplate, error)
	Update(ctx context.Context, t *models.GroundOpsTemplate) error
	SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error
	Deactivate(ctx context.Context, id uuid.UUID) error
}

type templateRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

// NewTemplateRepository wires a TemplateRepository over the given database
// and ensures its indexes exist.
func NewTemplateRepository(db *mongo.Database, logger *logging.Logger) TemplateRepository {
	r := &templateRepository{coll: db.Collection(models.GroundOpsTemplateCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"active": 1}, Options: options.Index().SetName("active_index")},
	}); err != nil {
		panic("logistics: failed to create groundops_templates indexes: " + err.Error())
	}
	return r
}

func (r *templateRepository) Create(ctx context.Context, t *models.GroundOpsTemplate) error {
	t.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, t); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *templateRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.GroundOpsTemplate, error) {
	var t models.GroundOpsTemplate
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&t)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &t, nil
}

func (r *templateRepository) List(ctx context.Context, activeOnly bool) ([]*models.GroundOpsTemplate, error) {
	filter := bson.M{}
	if activeOnly {
		filter["active"] = true
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.GroundOpsTemplate
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *templateRepository) ListActive(ctx context.Context) ([]*models.GroundOpsTemplate, error) {
	return r.List(ctx, true)
}

func (r *templateRepository) Update(ctx context.Context, t *models.GroundOpsTemplate) error {
	t.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": t.UUID}, t)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *templateRepository) SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error {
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

func (r *templateRepository) Deactivate(ctx context.Context, id uuid.UUID) error {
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

func (r *templateRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
