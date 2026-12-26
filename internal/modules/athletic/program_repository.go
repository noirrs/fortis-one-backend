// Package athletic holds the Athletic module's repositories and services —
// training programs/instances, personal records, injuries, and the discipline
// index. Structurally isomorphic to the logistics module.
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

// ProgramRepository is the plain Mongo CRUD interface over training_programs.
type ProgramRepository interface {
	Create(ctx context.Context, p *models.TrainingProgram) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.TrainingProgram, error)
	List(ctx context.Context, activeOnly bool) ([]*models.TrainingProgram, error)
	GetActive(ctx context.Context) (*models.TrainingProgram, error)
	Update(ctx context.Context, p *models.TrainingProgram) error
	Delete(ctx context.Context, id uuid.UUID) error
	DeactivateAll(ctx context.Context) error
	SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error
}

type programRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

// NewProgramRepository wires a ProgramRepository and ensures its indexes exist.
func NewProgramRepository(db *mongo.Database, logger *logging.Logger) ProgramRepository {
	r := &programRepository{coll: db.Collection(models.TrainingProgramCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"active": 1}, Options: options.Index().SetName("active_index")},
	}); err != nil {
		panic("athletic: failed to create training_programs indexes: " + err.Error())
	}
	return r
}

func (r *programRepository) Create(ctx context.Context, p *models.TrainingProgram) error {
	p.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, p); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *programRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.TrainingProgram, error) {
	var p models.TrainingProgram
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&p)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &p, nil
}

func (r *programRepository) List(ctx context.Context, activeOnly bool) ([]*models.TrainingProgram, error) {
	filter := bson.M{}
	if activeOnly {
		filter["active"] = true
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.TrainingProgram
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

// GetActive returns the single active program, or nil if none is active.
func (r *programRepository) GetActive(ctx context.Context) (*models.TrainingProgram, error) {
	active, err := r.List(ctx, true)
	if err != nil {
		return nil, err
	}
	if len(active) == 0 {
		return nil, nil
	}
	return active[0], nil
}

func (r *programRepository) Update(ctx context.Context, p *models.TrainingProgram) error {
	p.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": p.UUID}, p)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *programRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *programRepository) DeactivateAll(ctx context.Context) error {
	_, err := r.coll.UpdateMany(ctx, bson.M{"active": true},
		bson.M{"$set": bson.M{"active": false, "updated_at": time.Now().UTC()}})
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *programRepository) SetHorizon(ctx context.Context, id uuid.UUID, horizonDate string) error {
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

func (r *programRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
