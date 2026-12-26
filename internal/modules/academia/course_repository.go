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

// CourseQuery narrows a course List. Zero-value fields mean "no filter".
type CourseQuery struct {
	Status models.CourseStatus
}

type CourseRepository interface {
	Create(ctx context.Context, c *models.Course) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Course, error)
	// GetByExternal finds a course by its (source, externalId) pair. Returns
	// (nil, nil) when no such course exists — the "create it" signal for sync.
	GetByExternal(ctx context.Context, source, externalID string) (*models.Course, error)
	List(ctx context.Context, q CourseQuery) ([]*models.Course, error)
	Update(ctx context.Context, c *models.Course) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type courseRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewCourseRepository(db *mongo.Database, logger *logging.Logger) CourseRepository {
	r := &courseRepository{coll: db.Collection(models.CourseCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"status": 1}, Options: options.Index().SetName("status_index")},
		// Partial index: only documents that actually carry a source participate,
		// so manual courses (source == "") don't collide on a shared empty key.
		// Partial index over synced docs only: `source` is omitempty, so an
		// operator-created course omits the field entirely and $exists:true
		// selects exactly the LMS-synced courses. ($ne is NOT allowed in a
		// partial filter expression — it lowers to the unsupported $not.)
		{Keys: bson.D{{Key: "source", Value: 1}, {Key: "externalId", Value: 1}},
			Options: options.Index().SetName("source_external_index").
				SetPartialFilterExpression(bson.M{"source": bson.M{"$exists": true}})},
	}); err != nil {
		panic("academia: failed to create courses indexes: " + err.Error())
	}
	return r
}

func (r *courseRepository) Create(ctx context.Context, c *models.Course) error {
	c.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, c); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *courseRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Course, error) {
	var c models.Course
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &c, nil
}

func (r *courseRepository) GetByExternal(ctx context.Context, source, externalID string) (*models.Course, error) {
	var c models.Course
	err := r.coll.FindOne(ctx, bson.M{"source": source, "externalId": externalID}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &c, nil
}

func (r *courseRepository) List(ctx context.Context, q CourseQuery) ([]*models.Course, error) {
	filter := bson.M{}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Course
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *courseRepository) Update(ctx context.Context, c *models.Course) error {
	c.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": c.UUID}, c)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *courseRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *courseRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
