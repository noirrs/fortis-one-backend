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

// DocumentQuery narrows a document List. Zero-value fields mean "no filter".
type DocumentQuery struct {
	Type models.DocumentType
}

// DocumentRepository is plain Mongo CRUD over the documents collection.
type DocumentRepository interface {
	Create(ctx context.Context, d *models.Document) error
	GetByUUID(ctx context.Context, id uuid.UUID) (*models.Document, error)
	List(ctx context.Context, q DocumentQuery) ([]*models.Document, error)
	Update(ctx context.Context, d *models.Document) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type documentRepository struct {
	coll   *mongo.Collection
	logger *logging.Logger
}

// NewDocumentRepository wires a DocumentRepository and ensures its indexes.
func NewDocumentRepository(db *mongo.Database, logger *logging.Logger) DocumentRepository {
	r := &documentRepository{coll: db.Collection(models.DocumentCollection()), logger: logger}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.M{"uuid": 1}, Options: options.Index().SetName("uuid_index").SetUnique(true)},
		{Keys: bson.M{"documentType": 1}, Options: options.Index().SetName("documentType_index")},
		{Keys: bson.M{"date": 1}, Options: options.Index().SetName("expiry_index")},
	}); err != nil {
		panic("logistics: failed to create documents indexes: " + err.Error())
	}
	return r
}

func (r *documentRepository) Create(ctx context.Context, d *models.Document) error {
	d.BeforeCreate()
	if _, err := r.coll.InsertOne(ctx, d); err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	return nil
}

func (r *documentRepository) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Document, error) {
	var d models.Document
	err := r.coll.FindOne(ctx, bson.M{"uuid": id}).Decode(&d)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return &d, nil
}

func (r *documentRepository) List(ctx context.Context, q DocumentQuery) ([]*models.Document, error) {
	filter := bson.M{}
	if q.Type != "" {
		filter["documentType"] = q.Type
	}
	cur, err := r.coll.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "date", Value: 1}}))
	if err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	var out []*models.Document
	if err := cur.All(ctx, &out); err != nil {
		r.logErr(err)
		return nil, errs.ErrInternal
	}
	return out, nil
}

func (r *documentRepository) Update(ctx context.Context, d *models.Document) error {
	d.BeforeUpdate()
	res, err := r.coll.ReplaceOne(ctx, bson.M{"uuid": d.UUID}, d)
	if err != nil {
		r.logErr(err)
		return errs.ErrInternal
	}
	if res.MatchedCount == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *documentRepository) Delete(ctx context.Context, id uuid.UUID) error {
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

func (r *documentRepository) logErr(err error) {
	if r.logger != nil {
		r.logger.Error(types.MsgServiceError, map[string]any{"error": err.Error(), "collection": r.coll.Name()})
	}
}
