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

// AssessmentQuery narrows an assessment List. Zero-value fields mean "no filter".
type AssessmentQuery struct {
	CourseID *uuid.UUID // nil = across all courses
	Kind     models.AssessmentKind
	From     string // "YYYY-MM-DD" inclusive lower bound on date; "" = no bound
	To       string // "YYYY-MM-DD" inclusive upper bound on date; "" = no bound
}

type AssessmentRepository interface {
	Create(ctx context.Context, a *models.Assessment) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Assessment, error)
	// GetByExternal finds an assessment by its (source, externalId) pair. Canvas
	// assignment ids are globally unique, so no courseId is needed. Returns
	// (nil, nil) when none exists.
	GetByExternal(ctx context.Context, source, externalID string) (*models.Assessment, error)
	List(ctx context.Context, q AssessmentQuery) ([]*models.Assessment, error)
	Update(ctx context.Context, a *models.Assessment) error
	Delete(ctx context.Context, id uuid.UUID) error
	// DeleteByCourse removes every assessment for courseID and returns the count.
	// Zero matches is not an error.
	DeleteByCourse(ctx context.Context, courseID uuid.UUID) (int, error)
}

type assessmentRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewAssessmentRepository(db *mongo.Database, logger *logging.Logger) AssessmentRepository {
	r := &assessmentRepository{coll: db.Collection(models.AssessmentCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"courseId": 1}, Options: options.Index().SetName("courseId_index")},
		{Keys: bson.M{"date": 1}, Options: options.Index().SetName("date_index")},
		// Partial index over synced docs only; see the matching note in
		// course_repository.go ($ne is unsupported in a partial filter).
		{Keys: bson.D{{Key: "source", Value: 1}, {Key: "externalId", Value: 1}},
			Options: options.Index().SetName("source_external_index").
				SetPartialFilterExpression(bson.M{"source": bson.M{"$exists": true}})},
	}); err != nil {
		panic("academia: failed to create assessments indexes: " + err.Error())
	}
	return r
}

func (r *assessmentRepository) Create(ctx context.Context, a *models.Assessment) error {
	a.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, a); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *assessmentRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Assessment, error) {
	var a models.Assessment
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&a)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &a, nil
}

func (r *assessmentRepository) GetByExternal(ctx context.Context, source, externalID string) (*models.Assessment, error) {
	var a models.Assessment
	err := r.coll.FindOne(ctx, bson.M{"source": source, "externalId": externalID}).Decode(&a)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &a, nil
}

func (r *assessmentRepository) List(ctx context.Context, q AssessmentQuery) ([]*models.Assessment, error) {
	filter := bson.M{}
	if q.CourseID != nil {
		filter["courseId"] = *q.CourseID
	}
	if q.Kind != "" {
		filter["kind"] = q.Kind
	}
	if q.From != "" || q.To != "" {
		// Dates are "YYYY-MM-DD" strings, so lexicographic range == chronological.
		dateFilter := bson.M{}
		if q.From != "" {
			dateFilter["$gte"] = q.From
		}
		if q.To != "" {
			dateFilter["$lte"] = q.To
		}
		filter["date"] = dateFilter
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Assessment
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *assessmentRepository) Update(ctx context.Context, a *models.Assessment) error {
	a.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": a.UUID}, a)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *assessmentRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *assessmentRepository) DeleteByCourse(ctx context.Context, courseID uuid.UUID) (int, error) {
	res, err := r.coll.DeleteMany(ctx, bson.M{"courseId": courseID})
	if err != nil {
		r.logErr(err)
		return 0, errs.ErrInternal
	}
	return int(res.DeletedCount), nil
}

func (r *assessmentRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
