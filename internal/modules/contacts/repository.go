// Package contacts persists the shared Contact entity and its append-only
// ContactActivity interaction log.
package contacts

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	logtypes "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// ContactFilter narrows a List query. Zero-value fields impose no constraint.
type ContactFilter struct {
	Category models.ContactCategory
	Module   domain.Module
	Status   models.ContactStatus
	Search   string
}

// ContactRepository is the persistence contract over the contacts and
// contact_activities collections.
type ContactRepository interface {
	Create(ctx context.Context, c *models.Contact) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Contact, error)
	Update(ctx context.Context, c *models.Contact) error
	Delete(ctx context.Context, id uuid.UUID) error
	List(ctx context.Context, f ContactFilter, limit, offset int) ([]*models.Contact, error)

	AddActivity(ctx context.Context, a *models.ContactActivity) error
	ListActivities(ctx context.Context, contactID uuid.UUID, limit, offset int) ([]*models.ContactActivity, error)
	DeleteActivitiesByContact(ctx context.Context, contactID uuid.UUID) error
}

type mongoContactRepository struct {
	logger     *logging.Logger
	contacts   *mongo.Collection
	activities *mongo.Collection
}

// NewContactRepository wires the repository and creates its indexes. Index
// creation failure is fatal (panics), matching the codebase convention.
func NewContactRepository(db *mongo.Database, logger *logging.Logger) ContactRepository {
	r := &mongoContactRepository{
		logger:     logger,
		contacts:   db.Collection(models.ContactCollection()),
		activities: db.Collection(models.ContactActivityCollection()),
	}
	r.createIndexes()
	return r
}

func (r *mongoContactRepository) createIndexes() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := r.contacts.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"status": 1}, Options: options.Index().SetName("status_index")},
		{Keys: bson.M{"relatedModule": 1}, Options: options.Index().SetName("module_index")},
		{Keys: bson.M{"category": 1}, Options: options.Index().SetName("category_index")},
		{Keys: bson.M{"email": 1}, Options: options.Index().SetName("email_index")},
		{
			Keys:    bson.D{{Key: "name", Value: "text"}, {Key: "organization", Value: "text"}, {Key: "notes", Value: "text"}},
			Options: options.Index().SetName("contacts_text"),
		},
		{Keys: bson.M{"metadata.linkedTrialId": 1}, Options: options.Index().SetName("linked_trial_index")},
		{Keys: bson.M{"metadata.linkedJobAppId": 1}, Options: options.Index().SetName("linked_jobapp_index")},
	})
	if err != nil {
		panic("contacts: failed to create indexes on contacts: " + err.Error())
	}

	_, err = r.activities.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"contactId": 1}, Options: options.Index().SetName("contact_index")},
		{Keys: bson.D{{Key: "contactId", Value: 1}, {Key: "date", Value: -1}}, Options: options.Index().SetName("activity_contact_date")},
	})
	if err != nil {
		panic("contacts: failed to create indexes on contact_activities: " + err.Error())
	}
}

func (r *mongoContactRepository) logErr(err error, collection string) {
	r.logger.WithField("error", err.Error()).WithField("collection", collection).Error(logtypes.MsgServiceError)
}

func (r *mongoContactRepository) Create(ctx context.Context, c *models.Contact) error {
	c.BeforeCreate()
	if _, err := r.contacts.InsertOne(ctx, c); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return errs.ErrConflict
		}
		r.logErr(err, r.contacts.Name())
		return err
	}
	return nil
}

func (r *mongoContactRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Contact, error) {
	var c models.Contact
	err := r.contacts.FindOne(ctx, bson.M{"uuid": id}).Decode(&c)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logErr(err, r.contacts.Name())
		return nil, err
	}
	return &c, nil
}

func (r *mongoContactRepository) Update(ctx context.Context, c *models.Contact) error {
	c.BeforeUpdate()
	res, err := r.contacts.ReplaceOne(ctx, bson.M{"uuid": c.UUID}, c)
	if err != nil {
		r.logErr(err, r.contacts.Name())
		return err
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *mongoContactRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res, err := r.contacts.DeleteOne(ctx, bson.M{"uuid": id})
	if err != nil {
		r.logErr(err, r.contacts.Name())
		return err
	}
	if res.DeletedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *mongoContactRepository) List(ctx context.Context, f ContactFilter, limit, offset int) ([]*models.Contact, error) {
	filter := bson.M{}
	if f.Category != "" {
		filter["category"] = f.Category
	}
	if f.Module != "" {
		filter["relatedModule"] = f.Module
	}
	if f.Status != "" {
		filter["status"] = f.Status
	}
	if f.Search != "" {
		filter["$text"] = bson.M{"$search": f.Search}
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(int64(offset)).
		SetLimit(int64(limit))

	cursor, err := r.contacts.Find(ctx, filter, opts)
	if err != nil {
		r.logErr(err, r.contacts.Name())
		return nil, err
	}
	var out []*models.Contact
	if err := cursor.All(ctx, &out); err != nil {
		r.logErr(err, r.contacts.Name())
		return nil, err
	}
	return out, nil
}

func (r *mongoContactRepository) AddActivity(ctx context.Context, a *models.ContactActivity) error {
	a.BeforeCreate()
	if _, err := r.activities.InsertOne(ctx, a); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return errs.ErrConflict
		}
		r.logErr(err, r.activities.Name())
		return err
	}
	return nil
}

func (r *mongoContactRepository) ListActivities(ctx context.Context, contactID uuid.UUID, limit, offset int) ([]*models.ContactActivity, error) {
	opts := options.Find().
		SetSort(bson.D{{Key: "date", Value: -1}, {Key: "created_at", Value: -1}}).
		SetSkip(int64(offset)).
		SetLimit(int64(limit))

	cursor, err := r.activities.Find(ctx, bson.M{"contactId": contactID}, opts)
	if err != nil {
		r.logErr(err, r.activities.Name())
		return nil, err
	}
	var out []*models.ContactActivity
	if err := cursor.All(ctx, &out); err != nil {
		r.logErr(err, r.activities.Name())
		return nil, err
	}
	return out, nil
}

// DeleteActivitiesByContact removes every interaction-log entry for a contact.
// Called when the contact itself is deleted so its activity log does not
// linger as orphaned, API-unreachable documents. A no-op (no matching rows)
// is not an error.
func (r *mongoContactRepository) DeleteActivitiesByContact(ctx context.Context, contactID uuid.UUID) error {
	if _, err := r.activities.DeleteMany(ctx, bson.M{"contactId": contactID}); err != nil {
		r.logErr(err, r.activities.Name())
		return err
	}
	return nil
}
