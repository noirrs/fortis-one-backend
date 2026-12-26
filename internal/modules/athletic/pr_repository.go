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
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// PRRepository is the Mongo CRUD interface over personal_records.
type PRRepository interface {
	Create(ctx context.Context, r *models.PersonalRecord) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.PersonalRecord, error)
	List(ctx context.Context, kind string) ([]*models.PersonalRecord, error)
	Update(ctx context.Context, r *models.PersonalRecord) error
	Delete(ctx context.Context, id uuid.UUID) error
	CountFeatured(ctx context.Context) (int, error)
}

type prRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewPRRepository(db *mongo.Database, logger *logging.Logger) PRRepository {
	r := &prRepository{coll: db.Collection(models.PersonalRecordCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"kind": 1}, Options: options.Index().SetName("kind_index")},
	}); err != nil {
		panic("athletic: failed to create personal_records indexes: " + err.Error())
	}
	return r
}

func (r *prRepository) Create(ctx context.Context, rec *models.PersonalRecord) error {
	rec.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, rec); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *prRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.PersonalRecord, error) {
	var rec models.PersonalRecord
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&rec)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &rec, nil
}

func (r *prRepository) List(ctx context.Context, kind string) ([]*models.PersonalRecord, error) {
	filter := bson.M{}
	if kind != "" {
		filter["kind"] = kind
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: -1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.PersonalRecord
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *prRepository) Update(ctx context.Context, rec *models.PersonalRecord) error {
	rec.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": rec.UUID}, rec)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *prRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *prRepository) CountFeatured(ctx context.Context) (int, error) {
	n, err := r.coll.CountDocuments(ctx, bson.M{"featured": true})
	if err != nil {
		r.logErr(err)
		return 0, errs.ErrInternal
	}
	return int(n), nil
}

func (r *prRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
