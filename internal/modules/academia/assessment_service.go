package academia

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	logimodels "github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const assessLayout = "2006-01-02"

// CreateAssessmentReq carries the client-controllable fields of a new assessment.
type CreateAssessmentReq struct {
	CourseID   uuid.UUID
	Kind       models.AssessmentKind
	Title      string
	Date       string
	Time       *string
	Weight     *float64
	Score      *float64
	ScoreOutOf *float64
	Notes      string
	Priority   domain.Priority
}

// UpdateAssessmentReq is a partial update; nil fields are left unchanged. The
// four optional pointer fields (Time/Weight/Score/ScoreOutOf) also support
// explicit clearing: a nil value with the matching Clear* flag set unsets the
// field (vs. nil + flag false = leave unchanged). The handler derives the flag
// from a JSON null, so the operator can reset a mark — "unscored" and
// "scored zero" stay distinct states.
type UpdateAssessmentReq struct {
	Kind       *models.AssessmentKind
	Title      *string
	Date       *string
	Time       *string
	Weight     *float64
	Score      *float64
	ScoreOutOf *float64
	Notes      *string
	Priority   *domain.Priority

	ClearTime       bool
	ClearWeight     bool
	ClearScore      bool
	ClearScoreOutOf bool
}

// AddPrepReq carries a new prep task (created as a one-time GroundOps mission
// linked to the assessment).
type AddPrepReq struct {
	Title    string
	Notes    string
	Category string
	Date     string
	Time     *string
}

// AssessmentService owns the Assessment lifecycle: CRUD, prep-task creation as
// linked GroundOps missions, and date-move recompute of open prep dates.
type AssessmentService struct {
	assessments AssessmentRepository
	prep        PrepStore
	logger      *logging.Logger
}

func NewAssessmentService(assessments AssessmentRepository, prep PrepStore, logger *logging.Logger) *AssessmentService {
	return &AssessmentService{assessments: assessments, prep: prep, logger: logger}
}

func (s *AssessmentService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

func (s *AssessmentService) CreateAssessment(ctx context.Context, req CreateAssessmentReq) (*models.Assessment, error) {
	a := &models.Assessment{
		CourseID:   req.CourseID,
		Kind:       req.Kind,
		Weight:     req.Weight,
		Score:      req.Score,
		ScoreOutOf: req.ScoreOutOf,
		Notes:      req.Notes,
		Priority:   req.Priority,
	}
	a.Title = req.Title
	a.Type = string(req.Kind)
	a.Date = req.Date
	a.Time = req.Time
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.assessments.Create(ctx, a); err != nil {
		return nil, err
	}
	s.log(types.MsgAssessmentCreated, map[string]any{"assessmentId": a.UUID, "courseId": a.CourseID})
	return a, nil
}

func (s *AssessmentService) GetAssessment(ctx context.Context, id uuid.UUID) (*models.Assessment, error) {
	a, err := s.assessments.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errs.ErrNotFound
	}
	return a, nil
}

func (s *AssessmentService) ListAssessments(ctx context.Context, q AssessmentQuery) ([]*models.Assessment, error) {
	if q.From != "" {
		if _, err := time.Parse(assessLayout, q.From); err != nil {
			return nil, fmt.Errorf("%w: invalid 'from' date %q", errs.ErrInvalidInput, q.From)
		}
	}
	if q.To != "" {
		if _, err := time.Parse(assessLayout, q.To); err != nil {
			return nil, fmt.Errorf("%w: invalid 'to' date %q", errs.ErrInvalidInput, q.To)
		}
	}
	return s.assessments.List(ctx, q)
}

func (s *AssessmentService) UpdateAssessment(ctx context.Context, id uuid.UUID, req UpdateAssessmentReq) (*models.Assessment, error) {
	a, err := s.assessments.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errs.ErrNotFound
	}
	oldDate := a.Date

	if req.Kind != nil {
		a.Kind = *req.Kind
		a.Type = string(*req.Kind)
	}
	if req.Title != nil {
		a.Title = *req.Title
	}
	if req.Date != nil {
		a.Date = *req.Date
	}
	if req.Time != nil {
		a.Time = req.Time
	} else if req.ClearTime {
		a.Time = nil
	}
	if req.Weight != nil {
		a.Weight = req.Weight
	} else if req.ClearWeight {
		a.Weight = nil
	}
	if req.Score != nil {
		a.Score = req.Score
	} else if req.ClearScore {
		a.Score = nil
	}
	if req.ScoreOutOf != nil {
		a.ScoreOutOf = req.ScoreOutOf
	} else if req.ClearScoreOutOf {
		a.ScoreOutOf = nil
	}
	if req.Notes != nil {
		a.Notes = *req.Notes
	}
	if req.Priority != nil {
		a.Priority = *req.Priority
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.assessments.Update(ctx, a); err != nil {
		return nil, err
	}
	s.log(types.MsgAssessmentUpdated, map[string]any{"assessmentId": a.UUID})

	if req.Date != nil && *req.Date != oldDate {
		delta, derr := daysBetween(oldDate, *req.Date)
		if derr == nil && delta != 0 {
			moved, serr := s.prep.ShiftLinkedOpenOccurrences(ctx, a.UUID, delta)
			if serr != nil {
				return nil, serr
			}
			s.log(types.MsgAssessmentDateRecomputed, map[string]any{"assessmentId": a.UUID, "deltaDays": delta, "moved": moved})
		}
	}
	return a, nil
}

// DeleteAssessment unlinks the assessment's prep missions (they survive as
// standalone GroundOps errands) then deletes the assessment. Unlink-before-
// delete keeps a delete failure retryable (Phase 4 review finding #3); the 404
// gate is the assessments.Delete zero-match.
func (s *AssessmentService) DeleteAssessment(ctx context.Context, id uuid.UUID) error {
	if err := s.prep.UnlinkByMilestone(ctx, id); err != nil {
		return err
	}
	if err := s.assessments.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgAssessmentDeleted, map[string]any{"assessmentId": id})
	return nil
}

func (s *AssessmentService) AddPrep(ctx context.Context, assessmentID uuid.UUID, req AddPrepReq) (*logimodels.GroundOpsMission, error) {
	a, err := s.assessments.GetByUUID(ctx, assessmentID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errs.ErrNotFound
	}
	// Guard the prep date before insert: GroundOpsMission.Validate does not
	// check Date, and AddPrep calls InsertOneTime directly. A malformed date
	// would poison ShiftLinkedOpenOccurrences on every later date edit
	// (Phase 4 whole-branch finding #1).
	if _, err := time.Parse(assessLayout, req.Date); err != nil {
		return nil, fmt.Errorf("invalid prep date %q: want YYYY-MM-DD: %w", req.Date, errs.ErrInvalidInput)
	}
	m := &logimodels.GroundOpsMission{Title: req.Title, Notes: req.Notes, Category: req.Category, Priority: domain.PriorityMedium}
	m.Date = req.Date
	m.Time = req.Time
	m.Status = domain.StatusPending
	m.LinkedMilestoneID = &assessmentID
	m.Category = logimodels.NormalizeCategory(m.Category) // same casing rule as CreateMission; this path bypasses the service
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if err := s.prep.InsertOneTime(ctx, m); err != nil {
		return nil, err
	}
	a.LinkedTaskIDs = append(a.LinkedTaskIDs, m.UUID)
	if err := s.assessments.Update(ctx, a); err != nil {
		return nil, err
	}
	s.log(types.MsgAssessmentPrepAdded, map[string]any{"assessmentId": assessmentID, "missionId": m.UUID})
	return m, nil
}

func (s *AssessmentService) ListPrep(ctx context.Context, assessmentID uuid.UUID) ([]*logimodels.GroundOpsMission, error) {
	a, err := s.assessments.GetByUUID(ctx, assessmentID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errs.ErrNotFound
	}
	return s.prep.List(ctx, logistics.MissionQuery{LinkedMilestoneID: &assessmentID})
}

// daysBetween returns (to - from) in whole days for two "YYYY-MM-DD" dates.
func daysBetween(from, to string) (int, error) {
	f, err := time.Parse(assessLayout, from)
	if err != nil {
		return 0, err
	}
	t, err := time.Parse(assessLayout, to)
	if err != nil {
		return 0, err
	}
	return int(t.Sub(f).Hours() / 24), nil
}
