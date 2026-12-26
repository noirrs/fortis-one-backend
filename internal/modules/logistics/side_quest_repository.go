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

// SideQuestRepository is plain Mongo CRUD over the side_quests collection.
type SideQuestRepository interface {
	Create(ctx context.Context, s *models.SideQuest) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.SideQuest, error)
	List(ctx context.Context) ([]*models.SideQuest, error)
	Update(ctx context.Context, s *models.SideQuest) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type sideQuestRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

// NewSideQuestRepository wires a SideQuestRepository and ensures its indexes.
func NewSideQuestRepository(db *mongo.Database, logger *logging.Logger) SideQuestRepository {
	r := &sideQuestRepository{coll: db.Collection(models.SideQuestCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
	}); err != nil {
		panic("logistics: failed to create side_quests indexes: " + err.Error())
	}
	return r
}

func (r *sideQuestRepository) Create(ctx context.Context, s *models.SideQuest) error {
	s.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, s); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *sideQuestRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.SideQuest, error) {
	var s models.SideQuest
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&s)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &s, nil
}

func (r *sideQuestRepository) List(ctx context.Context) ([]*models.SideQuest, error) {
	cur, err := r.coll.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.SideQuest
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *sideQuestRepository) Update(ctx context.Context, s *models.SideQuest) error {
	s.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": s.UUID}, s)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *sideQuestRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *sideQuestRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
