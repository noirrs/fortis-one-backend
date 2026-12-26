package logistics

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// CreateDocumentReq carries the client-controllable fields of a new document.
type CreateDocumentReq struct {
	Title          string
	DocumentType   models.DocumentType
	Expiry         string // "YYYY-MM-DD" -> Milestone.Date
	Time           *string
	IssuingCountry string
	IssuedDate     string
	Notes          string
}

// UpdateDocumentReq is a partial update; nil fields are left unchanged.
type UpdateDocumentReq struct {
	Title          *string
	DocumentType   *models.DocumentType
	Expiry         *string
	Time           *string
	IssuingCountry *string
	IssuedDate     *string
	Notes          *string
}

// AddPrepReq carries a new prep task (created as a one-time GroundOps mission
// linked to the document).
type AddPrepReq struct {
	Title    string
	Notes    string
	Category string
	Date     string
	Time     *string
}

// DocumentService owns the Document lifecycle: CRUD, prep-task creation as
// linked GroundOps missions, and expiry-move recompute of open prep dates.
type DocumentService struct {
	docs     DocumentRepository
	missions MissionRepository
	loc      *time.Location
	logger   *logging.Logger
	now      func() time.Time
}

func NewDocumentService(docs DocumentRepository, missions MissionRepository, loc *time.Location, logger *logging.Logger) *DocumentService {
	return &DocumentService{docs: docs, missions: missions, loc: loc, logger: logger, now: time.Now}
}

// SetNow overrides the clock. Tests only.
func (s *DocumentService) SetNow(now func() time.Time) { s.now = now }

func (s *DocumentService) today() string { return s.now().In(s.loc).Format(docLayout) }

const docLayout = "2006-01-02"

func (s *DocumentService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// withStatus stamps the derived status onto a document before returning it.
func (s *DocumentService) withStatus(d *models.Document) *models.Document {
	d.Status = d.DeriveStatus(s.today())
	return d
}

func (s *DocumentService) CreateDocument(ctx context.Context, req CreateDocumentReq) (*models.Document, error) {
	d := &models.Document{
		DocumentType:   req.DocumentType,
		IssuingCountry: req.IssuingCountry,
		IssuedDate:     req.IssuedDate,
		Notes:          req.Notes,
	}
	d.Title = req.Title
	d.Type = string(req.DocumentType)
	d.Date = req.Expiry
	d.Time = req.Time
	if err := d.Validate(); err != nil {
		return nil, err
	}
	if err := s.docs.Create(ctx, d); err != nil {
		return nil, err
	}
	s.log(types.MsgDocumentCreated, map[string]any{"documentId": d.UUID})
	return s.withStatus(d), nil
}

func (s *DocumentService) GetDocument(ctx context.Context, id uuid.UUID) (*models.Document, error) {
	d, err := s.docs.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errs.ErrNotFound
	}
	return s.withStatus(d), nil
}

func (s *DocumentService) ListDocuments(ctx context.Context, q DocumentQuery) ([]*models.Document, error) {
	ds, err := s.docs.List(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		s.withStatus(d)
	}
	return ds, nil
}

// UpdateDocument applies the non-nil fields. If the expiry changes, it shifts
// the document's open prep tasks by the same number of days.
func (s *DocumentService) UpdateDocument(ctx context.Context, id uuid.UUID, req UpdateDocumentReq) (*models.Document, error) {
	d, err := s.docs.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errs.ErrNotFound
	}
	oldExpiry := d.Date

	if req.Title != nil {
		d.Title = *req.Title
	}
	if req.DocumentType != nil {
		d.DocumentType = *req.DocumentType
		d.Type = string(*req.DocumentType)
	}
	if req.Expiry != nil {
		d.Date = *req.Expiry
	}
	if req.Time != nil {
		d.Time = req.Time
	}
	if req.IssuingCountry != nil {
		d.IssuingCountry = *req.IssuingCountry
	}
	if req.IssuedDate != nil {
		d.IssuedDate = *req.IssuedDate
	}
	if req.Notes != nil {
		d.Notes = *req.Notes
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	if err := s.docs.Update(ctx, d); err != nil {
		return nil, err
	}
	s.log(types.MsgDocumentUpdated, map[string]any{"documentId": d.UUID})

	if req.Expiry != nil && *req.Expiry != oldExpiry {
		delta, derr := daysBetween(oldExpiry, *req.Expiry)
		if derr == nil && delta != 0 {
			moved, serr := s.missions.ShiftLinkedOpenOccurrences(ctx, d.UUID, delta)
			if serr != nil {
				return nil, serr
			}
			s.log(types.MsgDocumentExpiryRecomputed, map[string]any{"documentId": d.UUID, "deltaDays": delta, "moved": moved})
		}
	}
	return s.withStatus(d), nil
}

// DeleteDocument removes the document and unlinks (does not delete) its prep
// missions — they survive as standalone GroundOps errands.
//
// Unlink runs before delete on purpose: unlink is idempotent and its end-state
// (standalone missions) is the intended outcome anyway, so a delete failure
// leaves a still-retryable document. The reverse order — delete then unlink —
// could fail after the delete, leaving missions with a stale linkedMilestoneId
// pointing at a now-deleted document and no retryable path to fix it. The
// document-existence 404 is still gated by Delete, which returns ErrNotFound on
// zero matches (UnlinkByMilestone treats zero matches as success).
func (s *DocumentService) DeleteDocument(ctx context.Context, id uuid.UUID) error {
	if err := s.missions.UnlinkByMilestone(ctx, id); err != nil {
		return err
	}
	if err := s.docs.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgDocumentDeleted, map[string]any{"documentId": id})
	return nil
}

// AddPrep creates a one-time GroundOps mission linked to the document and
// records its id in the document's LinkedTaskIDs.
func (s *DocumentService) AddPrep(ctx context.Context, docID uuid.UUID, req AddPrepReq) (*models.GroundOpsMission, error) {
	d, err := s.docs.GetByUUID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errs.ErrNotFound
	}
	// A prep task is a one-time mission; its date must be a well-formed
	// "YYYY-MM-DD". GroundOpsMission.Validate does not check Date, and the
	// normal mission path guards it in GroundOpsService.CreateMission — but
	// AddPrep bypasses that service and calls InsertOneTime directly, so it
	// must guard the date itself. A malformed date persisted here would later
	// break ShiftLinkedOpenOccurrences' $dateFromString pipeline on every
	// expiry edit of this document.
	if _, err := time.Parse(docLayout, req.Date); err != nil {
		return nil, fmt.Errorf("invalid prep date %q: want YYYY-MM-DD: %w", req.Date, errs.ErrInvalidInput)
	}
	m := &models.GroundOpsMission{Title: req.Title, Notes: req.Notes, Category: req.Category, Priority: domain.PriorityMedium}
	m.Date = req.Date
	m.Time = req.Time
	m.Status = domain.StatusPending
	m.LinkedMilestoneID = &docID
	m.Category = models.NormalizeCategory(m.Category) // same casing rule as CreateMission; this path bypasses the service
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if err := s.missions.InsertOneTime(ctx, m); err != nil {
		return nil, err
	}
	d.LinkedTaskIDs = append(d.LinkedTaskIDs, m.UUID)
	if err := s.docs.Update(ctx, d); err != nil {
		return nil, err
	}
	s.log(types.MsgDocumentPrepAdded, map[string]any{"documentId": docID, "missionId": m.UUID})
	return m, nil
}

func (s *DocumentService) ListPrep(ctx context.Context, docID uuid.UUID) ([]*models.GroundOpsMission, error) {
	d, err := s.docs.GetByUUID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errs.ErrNotFound
	}
	return s.missions.List(ctx, MissionQuery{LinkedMilestoneID: &docID})
}

// daysBetween returns (to - from) in whole days for two "YYYY-MM-DD" dates.
func daysBetween(from, to string) (int, error) {
	f, err := time.Parse(docLayout, from)
	if err != nil {
		return 0, err
	}
	t, err := time.Parse(docLayout, to)
	if err != nil {
		return 0, err
	}
	return int(t.Sub(f).Hours() / 24), nil
}
