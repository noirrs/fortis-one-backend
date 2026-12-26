package lms

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/modules/lms/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// LinkRepository persists CourseLink allowlist entries.
type LinkRepository interface {
	Create(ctx context.Context, l *models.CourseLink) error
	GetByCanvasID(ctx context.Context, canvasID int64) (*models.CourseLink, error)
	List(ctx context.Context) ([]*models.CourseLink, error)
	Update(ctx context.Context, l *models.CourseLink) error
	DeleteByCanvasID(ctx context.Context, canvasID int64) error
}

type linkRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewLinkRepository(db *mongo.Database, logger *logging.Logger) LinkRepository {
	r := &linkRepository{coll: db.Collection(models.CourseLinkCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"canvasCourseId": 1}, Options: options.Index().SetName("canvas_course_id_index").SetUnique(true)},
	}); err != nil {
		panic("lms: failed to create lms_links indexes: " + err.Error())
	}
	return r
}

func (r *linkRepository) Create(ctx context.Context, l *models.CourseLink) error {
	l.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, l); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return errs.ErrConflict
		}
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *linkRepository) GetByCanvasID(ctx context.Context, canvasID int64) (*models.CourseLink, error) {
	var l models.CourseLink
	err := r.coll.FindOne(ctx, bson.M{"canvasCourseId": canvasID}).Decode(&l)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &l, nil
}

func (r *linkRepository) List(ctx context.Context) ([]*models.CourseLink, error) {
	cur, err := r.coll.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "canvasName", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.CourseLink
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *linkRepository) Update(ctx context.Context, l *models.CourseLink) error {
	l.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": l.UUID}, l)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *linkRepository) DeleteByCanvasID(ctx context.Context, canvasID int64) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"canvasCourseId": canvasID})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.DeletedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *linkRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
