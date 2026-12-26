package passcode

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type PasscodeRepository interface {
	CreatePasscode(ctx context.Context, passcode *models.Passcode) error
	GetPasscodeByUUID(ctx context.Context, id uuid.UUID) (*models.Passcode, error)
	GetPasscodeByName(ctx context.Context, name string) (*models.Passcode, error)
	GetPasscodeByAccessLevel(ctx context.Context, accessLevel models.AccessLevel) ([]*models.Passcode, error)
	DeletePasscodeByUUID(ctx context.Context, id uuid.UUID) error
	IncrementUsedCount(ctx context.Context, id uuid.UUID) error
}

type passcodeRepository struct {
	logger     *logging.Logger
	collection *mongo.Collection
}

func NewPasscodeRepository(db *mongo.Database, logger *logging.Logger) PasscodeRepository {
	collection := db.Collection(models.GetCollectionName())

	repo := &passcodeRepository{
		collection: collection,
		logger:     logger,
	}

	repo.createIndexes()

	return repo
}

func (r *passcodeRepository) createIndexes() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	indexes := []mongo.IndexModel{
		{
			Keys:    bson.M{"uuid": 1},
			Options: options.Index().SetName("uuid_index").SetUnique(true),
		},
		{
			Keys:    bson.M{"name": 1},
			Options: options.Index().SetName("name_index").SetUnique(true),
		},
		{
			Keys:    bson.M{"accessLevel": 1},
			Options: options.Index().SetName("accessLevel_index"),
		},
		{
			// Enforces at most one root document at the DB level, preventing TOCTOU races
			// in CreateRootPasscode where two concurrent inserts could both pass the
			// application-level uniqueness check.
			Keys: bson.M{"accessLevel": 1},
			Options: options.Index().
				SetName("root_unique_index").
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"accessLevel": "root"}),
		},
		{
			Keys:    bson.M{"expiresAt": 1},
			Options: options.Index().SetName("expiresAt_ttl").SetExpireAfterSeconds(0),
		},
		{
			Keys:    bson.M{"createdAt": 1},
			Options: options.Index().SetName("createdAt_index"),
		},
		{
			Keys:    bson.D{{Key: "name", Value: "text"}},
			Options: options.Index().SetName("search_text"),
		},
	}

	_, err := r.collection.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		panic("Failed to create indexes on passcodes collection: " + err.Error())
	}
}

func (r *passcodeRepository) CreatePasscode(ctx context.Context, passcode *models.Passcode) error {
	passcode.BeforeCreate()

	_, err := r.collection.InsertOne(ctx, passcode)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrPasscodeAlreadyExists
		}
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeCreateFailed)
		return err
	}

	return nil
}

func (r *passcodeRepository) GetPasscodeByUUID(ctx context.Context, id uuid.UUID) (*models.Passcode, error) {
	var passcode models.Passcode

	err := r.collection.FindOne(ctx, bson.M{"uuid": id}).Decode(&passcode)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetFailed)
		return nil, err
	}

	return &passcode, nil
}

func (r *passcodeRepository) GetPasscodeByName(ctx context.Context, name string) (*models.Passcode, error) {
	var passcode models.Passcode

	err := r.collection.FindOne(ctx, bson.M{"name": name}).Decode(&passcode)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByNameFailed)
		return nil, err
	}

	return &passcode, nil
}

func (r *passcodeRepository) DeletePasscodeByUUID(ctx context.Context, id uuid.UUID) error {
	_, err := r.collection.DeleteOne(ctx, bson.M{"uuid": id})
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeDeleteFailed)
		return err
	}
	return nil
}

func (r *passcodeRepository) IncrementUsedCount(ctx context.Context, id uuid.UUID) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"uuid": id}, bson.M{"$inc": bson.M{"usedCount": 1}})
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeUpdateFailed)
		return err
	}
	return nil
}

func (r *passcodeRepository) GetPasscodeByAccessLevel(ctx context.Context, accessLevel models.AccessLevel) ([]*models.Passcode, error) {
	var passcodes []*models.Passcode

	cursor, err := r.collection.Find(ctx, bson.M{"accessLevel": accessLevel})
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByAccessLevelFailed)
		return nil, err
	}

	if err = cursor.All(ctx, &passcodes); err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgPasscodeDecodeFailed)
		return nil, err
	}

	return passcodes, nil
}
