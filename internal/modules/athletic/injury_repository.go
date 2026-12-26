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

// InjuryRepository is the Mongo CRUD interface over injuries.
type InjuryRepository interface {
	Create(ctx context.Context, i *models.Injury) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Injury, error)
	List(ctx context.Context, status string) ([]*models.Injury, error)
	Update(ctx context.Context, i *models.Injury) error
	Delete(ctx context.Context, id uuid.UUID) error
	AppendUpdate(ctx context.Context, id uuid.UUID, u models.InjuryUpdate) error
}

type injuryRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewInjuryRepository(db *mongo.Database, logger *logging.Logger) InjuryRepository {
	r := &injuryRepository{coll: db.Collection(models.InjuryCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"status": 1}, Options: options.Index().SetName("status_index")},
	}); err != nil {
		panic("athletic: failed to create injuries indexes: " + err.Error())
	}
	return r
}

func (r *injuryRepository) Create(ctx context.Context, i *models.Injury) error {
	i.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, i); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *injuryRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Injury, error) {
	var i models.Injury
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&i)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &i, nil
}

func (r *injuryRepository) List(ctx context.Context, status string) ([]*models.Injury, error) {
	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Injury
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *injuryRepository) Update(ctx context.Context, i *models.Injury) error {
	i.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": i.UUID}, i)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *injuryRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *injuryRepository) AppendUpdate(ctx context.Context, id uuid.UUID, u models.InjuryUpdate) error {
	res, err := r.coll.UpdateOne(ctx, bson.M{"uuid": id},
		bson.M{"$push": bson.M{"updates": u}, "$set": bson.M{"updated_at": time.Now().UTC()}})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *injuryRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
