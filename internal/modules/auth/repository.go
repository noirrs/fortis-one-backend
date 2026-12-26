package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type SessionRepository interface {
	CreateSession(ctx context.Context, session *authModels.Session) error
	GetSessionByUUID(ctx context.Context, id uuid.UUID) (*authModels.Session, error)
	DeleteSessionByUUID(ctx context.Context, id uuid.UUID) error
	DeleteSessionsByPasscodeID(ctx context.Context, passcodeID uuid.UUID) error
	RotateRefreshToken(ctx context.Context, sessionID, newJTI uuid.UUID) error
}

type sessionRepository struct {
	logger     *logging.Logger
	collection *mongo.Collection
}

func NewSessionRepository(db *mongo.Database, logger *logging.Logger) SessionRepository {
	collection := db.Collection(authModels.GetCollectionName())

	repo := &sessionRepository{
		collection: collection,
		logger:     logger,
	}

	repo.createIndexes()

	return repo
}

func (r *sessionRepository) createIndexes() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	indexes := []mongo.IndexModel{
		{
			Keys:    bson.M{"uuid": 1},
			Options: options.Index().SetName("uuid_index").SetUnique(true),
		},
		{
			Keys:    bson.M{"passcodeId": 1},
			Options: options.Index().SetName("passcodeId_index"),
		},
		{
			Keys:    bson.M{"expiresAt": 1},
			Options: options.Index().SetName("expiresAt_ttl").SetExpireAfterSeconds(0),
		},
	}

	_, err := r.collection.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		panic("Failed to create indexes on sessions collection: " + err.Error())
	}
}

func (r *sessionRepository) CreateSession(ctx context.Context, session *authModels.Session) error {
	session.BeforeCreate()

	_, err := r.collection.InsertOne(ctx, session)
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgSessionCreateFailed)
		if mongo.IsDuplicateKeyError(err) {
			return ErrInternal
		}
		return err
	}

	return nil
}

func (r *sessionRepository) GetSessionByUUID(ctx context.Context, id uuid.UUID) (*authModels.Session, error) {
	var session authModels.Session

	err := r.collection.FindOne(ctx, bson.M{"uuid": id}).Decode(&session)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		r.logger.WithField("error", err.Error()).Error(types.MsgSessionGetFailed)
		return nil, err
	}

	return &session, nil
}

func (r *sessionRepository) DeleteSessionByUUID(ctx context.Context, id uuid.UUID) error {
	_, err := r.collection.DeleteOne(ctx, bson.M{"uuid": id})
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgSessionDeleteFailed)
		return err
	}

	return nil
}

func (r *sessionRepository) DeleteSessionsByPasscodeID(ctx context.Context, passcodeID uuid.UUID) error { // Bulk delete sessions by passcode ID
	_, err := r.collection.DeleteMany(ctx, bson.M{"passcodeId": passcodeID})
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgSessionDeleteByPasscodeFailed)
		return err
	}

	return nil
}

func (r *sessionRepository) RotateRefreshToken(ctx context.Context, sessionID, newJTI uuid.UUID) error {
	res, err := r.collection.UpdateOne(ctx,
		bson.M{"uuid": sessionID},
		bson.M{"$set": bson.M{"refreshTokenId": newJTI, "updated_at": time.Now().UTC()}},
	)
	if err != nil {
		r.logger.WithField("error", err.Error()).Error(types.MsgSessionUpdateFailed)
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}

	return nil
}
