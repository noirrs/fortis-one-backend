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
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// StudyBlockQuery narrows a List. Zero-value fields mean "no filter".
type StudyBlockQuery struct {
	CourseID *uuid.UUID
}

// StudyBlockRepository is the Mongo CRUD interface over study_blocks. Unlike the
// athletic program repo there is no single-active constraint: many blocks may be
// active, and ListActive returns all of them.
type StudyBlockRepository interface {
	Create(ctx context.Context, b *models.StudyBlock) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.StudyBlock, error)
	List(ctx context.Context, activeOnly bool, q StudyBlockQuery) ([]*models.StudyBlock, error)
	ListActive(ctx context.Context) ([]*models.StudyBlock, error)
	Update(ctx context.Context, b *models.StudyBlock) error
	Delete(ctx context.Context, id uuid.UUID) error
	Deactivate(ctx context.Context, id uuid.UUID) error
	SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error
}

type studyBlockRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewStudyBlockRepository(db *mongo.Database, logger *logging.Logger) StudyBlockRepository {
	r := &studyBlockRepository{coll: db.Collection(models.StudyBlockCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"active": 1}, Options: options.Index().SetName("active_index")},
		{Keys: bson.M{"courseId": 1}, Options: options.Index().SetName("courseId_index")},
	}); err != nil {
		panic("academia: failed to create study_blocks indexes: " + err.Error())
	}
	return r
}

func (r *studyBlockRepository) Create(ctx context.Context, b *models.StudyBlock) error {
	b.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, b); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *studyBlockRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.StudyBlock, error) {
	var b models.StudyBlock
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&b)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &b, nil
}

func (r *studyBlockRepository) List(ctx context.Context, activeOnly bool, q StudyBlockQuery) ([]*models.StudyBlock, error) {
	filter := bson.M{}
	if activeOnly {
		filter["active"] = true
	}
	if q.CourseID != nil {
		filter["courseId"] = *q.CourseID
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.StudyBlock
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *studyBlockRepository) ListActive(ctx context.Context) ([]*models.StudyBlock, error) {
	return r.List(ctx, true, StudyBlockQuery{})
}

func (r *studyBlockRepository) Update(ctx context.Context, b *models.StudyBlock) error {
	b.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": b.UUID}, b)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *studyBlockRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *studyBlockRepository) Deactivate(ctx context.Context, id uuid.UUID) error {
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

func (r *studyBlockRepository) SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error {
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

func (r *studyBlockRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
