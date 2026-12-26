package scheduling

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	logtypes "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// OccurrenceRepo is a generic Mongo repository for any type T that embeds
// Occurrence + a `templateId` field. It implements OccurrenceStore and creates
// the standard index set on construction, so "one collection per entity type"
// costs one line per entity, not a hand-written repo.
type OccurrenceRepo[T any] struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

func NewOccurrenceRepo[T any](db *mongo.Database, collection string, logger *logging.Logger) *OccurrenceRepo[T] {
	r := &OccurrenceRepo[T]{coll: db.Collection(collection), logger: logger}
	r.ensureIndexes()
	return r
}

func (r *OccurrenceRepo[T]) ensureIndexes() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			// Partial: one-time occurrences (no templateId) are exempt, so multiple
			// one-offs can share a date; only template-materialized occurrences are
			// constrained to one per (templateId, date).
			Keys: bson.D{{Key: "templateId", Value: 1}, {Key: "date", Value: 1}},
			Options: options.Index().
				SetName("templateId_date_unique").
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"templateId": bson.M{"$exists": true}}),
		},
		{
			Keys:    bson.D{{Key: "date", Value: 1}, {Key: "status", Value: 1}}, // index to support queries by date range and status
			Options: options.Index().SetName("date_status"),
		},
	})
	if err != nil {
		panic("scheduling: failed to create indexes on " + r.coll.Name() + ": " + err.Error())
	}
}

func (r *OccurrenceRepo[T]) UpsertOccurrence(ctx context.Context, key OccurrenceKey, doc T) error { // this is the "insert if not exists" operation; it must never overwrite an existing occurrence.
	_, err := r.coll.UpdateOne(ctx,
		bson.M{"templateId": key.TemplateID, "date": key.Date},
		bson.M{"$setOnInsert": doc},      // $setOnInsert: if no document matches the filter, insert a new document with the update fields; if a document matches, do nothing (no overwrite)
		options.Update().SetUpsert(true), // upsert: if no document matches the filter, insert a new document with the update fields
	)
	if err != nil {
		r.logError(err)
	}
	return err
}

// protectedFilter matches occurrences that a cascade for templateID is ALLOWED
// to touch: same template, future (date >= from), not detached, not done. The
// templateId clause is what keeps a cascade from reaching another template's
// occurrences or one-off (nil templateId) occurrences in the same collection.
func protectedFilter(templateID uuid.UUID, from string) bson.M {
	return bson.M{
		"templateId": templateID,                       // scope: only this template's occurrences
		"date":       bson.M{"$gte": from},             // gte = greater than or equal
		"detached":   false,                            // false = not detached
		"status":     bson.M{"$ne": domain.StatusDone}, // ne = not equal
	}
}

func (r *OccurrenceRepo[T]) DeleteFutureUnprotected(ctx context.Context, templateID uuid.UUID, from string) error { // deletes only templateID's future, not-detached, not-done occurrences.
	_, err := r.coll.DeleteMany(ctx, protectedFilter(templateID, from))
	if err != nil {
		r.logError(err)
	}
	return err
}

// UpdateFutureUnprotected cascades patch onto templateID's future, not-detached,
// not-done occurrences; it must never touch detached, done, other templates', or
// one-off occurrences.
func (r *OccurrenceRepo[T]) UpdateFutureUnprotected(ctx context.Context, templateID uuid.UUID, from string, patch Patch) error {
	if len(patch) == 0 {
		return nil
	}
	_, err := r.coll.UpdateMany(ctx, protectedFilter(templateID, from), bson.M{"$set": bson.M(patch)}) // $set: create/update each patch field on the matched docs
	if err != nil {
		r.logError(err)
	}
	return err
}

// ShiftLinkedOpenOccurrences shifts the dates of milestoneID's open occurrences
// by deltaDays in a single atomic pipeline UpdateMany. Dates are stored as
// "YYYY-MM-DD" strings, so the pipeline parses -> $dateAdd(day) -> reformats.
// Done and detached occurrences are excluded by the filter.
func (r *OccurrenceRepo[T]) ShiftLinkedOpenOccurrences(ctx context.Context, milestoneID uuid.UUID, deltaDays int) (int, error) {
	if deltaDays == 0 {
		return 0, nil
	}
	filter := bson.M{
		"linkedMilestoneId": milestoneID,
		"status":            bson.M{"$ne": domain.StatusDone},
		"detached":          false,
	}
	pipeline := mongo.Pipeline{
		{{Key: "$set", Value: bson.M{
			"date": bson.M{"$dateToString": bson.M{
				"format": "%Y-%m-%d",
				"date": bson.M{"$dateAdd": bson.M{
					"startDate": bson.M{"$dateFromString": bson.M{"dateString": "$date", "format": "%Y-%m-%d"}},
					"unit":      "day",
					"amount":    deltaDays,
				}},
			}},
		}}},
	}
	res, err := r.coll.UpdateMany(ctx, filter, pipeline)
	if err != nil {
		r.logError(err)
		return 0, err
	}
	return int(res.ModifiedCount), nil
}

func (r *OccurrenceRepo[T]) logError(err error) {
	if r.logger != nil {
		r.logger.Error(logtypes.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}

// Compile-time assertion that the repo satisfies the engine's store contract.
var _ OccurrenceStore[struct{}] = (*OccurrenceRepo[struct{}])(nil)
