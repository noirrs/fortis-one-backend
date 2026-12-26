// Package macros persists the standing macro template (singleton) and its
// lazily-created daily instances.
package macros

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	logtypes "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// MacroRepository is the persistence contract over both the macrotemplates
// (singleton, most-recent-active-wins) and macroinstances (one per calendar
// day, created lazily) collections.
type MacroRepository interface {
	GetActiveTemplate(ctx context.Context) (*models.MacroTemplate, error)
	CreateTemplate(ctx context.Context, t *models.MacroTemplate) error
	UpdateTemplate(ctx context.Context, t *models.MacroTemplate) error

	GetInstanceByUUID(ctx context.Context, id uuid.UUID) (*models.MacroInstance, error)
	GetInstanceByDate(ctx context.Context, date string) (*models.MacroInstance, error)
	InsertInstance(ctx context.Context, m *models.MacroInstance) error
	UpdateInstance(ctx context.Context, m *models.MacroInstance) error
	ListInstances(ctx context.Context, from, to string, limit, offset int) ([]*models.MacroInstance, error)
	UpdateFutureUnloggedTargets(ctx context.Context, from string, snapshot bson.M) error
}

type mongoMacroRepository struct {
	logger    *logging.Logger
	templates *mongo.Collection
	instances *mongo.Collection
}

// NewMacroRepository wires the repository and creates its indexes. Index
// creation failure is treated as fatal (panics), matching the rest of the
// codebase's construction-time invariant checks.
func NewMacroRepository(db *mongo.Database, logger *logging.Logger) MacroRepository {
	r := &mongoMacroRepository{
		logger:    logger,
		templates: db.Collection(models.MacroTemplateCollection()),
		instances: db.Collection(models.MacroInstanceCollection()),
	}

	r.createIndexes()

	return r
}

func (r *mongoMacroRepository) createIndexes() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := r.templates.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.M{"uuid": 1},
			Options: options.Index().SetName("uuid_index").SetUnique(true),
		},
		{
			// Enforces at most one active MacroTemplate at the DB level, preventing a
			// TOCTOU race where two concurrent GetTemplate calls both observe no active
			// template and both insert one. Partial so inactive (superseded) templates
			// are unconstrained. Mirrors passcode's root_unique_index.
			Keys: bson.M{"active": 1},
			Options: options.Index().
				SetName("active_unique_index").
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"active": true}),
		},
	})
	if err != nil {
		panic("macros: failed to create indexes on macrotemplates: " + err.Error())
	}

	_, err = r.instances.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.M{"uuid": 1},
			Options: options.Index().SetName("uuid_index").SetUnique(true),
		},
		{
			Keys:    bson.M{"date": 1},
			Options: options.Index().SetName("date_index").SetUnique(true),
		},
	})
	if err != nil {
		panic("macros: failed to create indexes on macroinstances: " + err.Error())
	}
}

func (r *mongoMacroRepository) logErr(err error, collection string) {
	r.logger.WithField("error", err.Error()).WithField("collection", collection).Error(logtypes.MsgServiceError)
}

// ── Template (singleton) ────────────────────────────────────────────────────

func (r *mongoMacroRepository) GetActiveTemplate(ctx context.Context) (*models.MacroTemplate, error) {
	var t models.MacroTemplate

	opts := options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})
	err := r.templates.FindOne(ctx, bson.M{"active": true}, opts).Decode(&t)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logErr(err, r.templates.Name())
		return nil, err
	}

	return &t, nil
}

// CreateTemplate maps a duplicate `active:true` key to ErrConflict — the
// service relies on this to resolve the singleton-create race (two
// concurrent requests both trying to materialize the standing template).
func (r *mongoMacroRepository) CreateTemplate(ctx context.Context, t *models.MacroTemplate) error {
	t.BeforeCreate()

	_, err := r.templates.InsertOne(ctx, t)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return errs.ErrConflict
		}
		r.logErr(err, r.templates.Name())
		return err
	}

	return nil
}

func (r *mongoMacroRepository) UpdateTemplate(ctx context.Context, t *models.MacroTemplate) error {
	t.BeforeUpdate()

	res, err := r.templates.ReplaceOne(ctx, bson.M{"uuid": t.UUID}, t)
	if err != nil {
		r.logErr(err, r.templates.Name())
		return err
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}

	return nil
}

// ── Instances (lazy, one per day) ───────────────────────────────────────────

func (r *mongoMacroRepository) GetInstanceByUUID(ctx context.Context, id uuid.UUID) (*models.MacroInstance, error) {
	var m models.MacroInstance

	err := r.instances.FindOne(ctx, bson.M{"uuid": id}).Decode(&m)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logErr(err, r.instances.Name())
		return nil, err
	}

	return &m, nil
}

func (r *mongoMacroRepository) GetInstanceByDate(ctx context.Context, date string) (*models.MacroInstance, error) {
	var m models.MacroInstance

	err := r.instances.FindOne(ctx, bson.M{"date": date}).Decode(&m)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logErr(err, r.instances.Name())
		return nil, err
	}

	return &m, nil
}

// InsertInstance maps a duplicate `date` key to ErrConflict — the service
// relies on this to resolve the lazy-create race (two concurrent requests
// both trying to materialize "today's" instance).
func (r *mongoMacroRepository) InsertInstance(ctx context.Context, m *models.MacroInstance) error {
	m.BeforeCreate()

	_, err := r.instances.InsertOne(ctx, m)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return errs.ErrConflict
		}
		r.logErr(err, r.instances.Name())
		return err
	}

	return nil
}

func (r *mongoMacroRepository) UpdateInstance(ctx context.Context, m *models.MacroInstance) error {
	m.BeforeUpdate()

	res, err := r.instances.ReplaceOne(ctx, bson.M{"uuid": m.UUID}, m)
	if err != nil {
		r.logErr(err, r.instances.Name())
		return err
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}

	return nil
}

func (r *mongoMacroRepository) ListInstances(ctx context.Context, from, to string, limit, offset int) ([]*models.MacroInstance, error) {
	filter := bson.M{"date": bson.M{"$gte": from, "$lte": to}}
	opts := options.Find().
		SetSort(bson.D{{Key: "date", Value: 1}}).
		SetSkip(int64(offset)).
		SetLimit(int64(limit))

	cursor, err := r.instances.Find(ctx, filter, opts)
	if err != nil {
		r.logErr(err, r.instances.Name())
		return nil, err
	}

	var out []*models.MacroInstance
	if err := cursor.All(ctx, &out); err != nil {
		r.logErr(err, r.instances.Name())
		return nil, err
	}

	return out, nil
}

// unloggedFilter is the exact Mongo-query inverse of MacroInstance.IsLogged():
// it matches instances on/after `from` where nothing has been recorded yet,
// i.e. every current* value is still at its zero default, no bed/wake time
// has been set, and no supplement has been marked taken.
func unloggedFilter(from string) bson.M {
	return bson.M{
		"date":              bson.M{"$gte": from},
		"currentCalories":   0,
		"currentProtein":    0,
		"currentCarbs":      0,
		"currentFat":        0,
		"currentWaterMl":    0,
		"currentSleepHours": 0,
		"currentWeightKg":   0,
		"bedTime":           bson.M{"$exists": false},
		"wakeTime":          bson.M{"$exists": false},
		"supplements":       bson.M{"$not": bson.M{"$elemMatch": bson.M{"taken": true}}},
	}
}

// UpdateFutureUnloggedTargets cascades a template edit's new target* values
// onto every future, not-yet-logged instance. Logged days are protected —
// they never appear in unloggedFilter's match set.
func (r *mongoMacroRepository) UpdateFutureUnloggedTargets(ctx context.Context, from string, snapshot bson.M) error {
	if len(snapshot) == 0 {
		return nil
	}

	_, err := r.instances.UpdateMany(ctx, unloggedFilter(from), bson.M{"$set": snapshot})
	if err != nil {
		r.logErr(err, r.instances.Name())
		return err
	}

	return nil
}
