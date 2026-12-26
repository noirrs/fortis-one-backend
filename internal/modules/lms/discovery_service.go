package lms

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/lms/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

// DiscoveredCourse is a Canvas enrollment the operator has not approved. These
// are the opt-in candidates (including non-course shells the operator will
// ignore).
type DiscoveredCourse struct {
	CanvasCourseID int64  `json:"canvasCourseId"`
	Name           string `json:"name"`
	Code           string `json:"code"`
	Term           string `json:"term"`
}

// ApprovedCourse is an allowlisted course, with its last-sync bookkeeping.
type ApprovedCourse struct {
	CanvasCourseID int64      `json:"canvasCourseId"`
	Name           string     `json:"name"`
	FortisCourseID uuid.UUID  `json:"fortisCourseId"`
	LastSyncedAt   *time.Time `json:"lastSyncedAt,omitempty"`
	LastSyncStatus string     `json:"lastSyncStatus,omitempty"`
	LastSyncError  string     `json:"lastSyncError,omitempty"`
}

// Discovery is the result of a discovery scan.
type Discovery struct {
	Approved   []ApprovedCourse   `json:"approved"`
	Candidates []DiscoveredCourse `json:"candidates"`
}

// DiscoveryService lists Canvas enrollments and classifies each as approved
// (has a CourseLink) or a candidate (no link yet).
type DiscoveryService struct {
	canvas CanvasAPI
	links  LinkRepository
	logger *logging.Logger
}

func NewDiscoveryService(c CanvasAPI, links LinkRepository, logger *logging.Logger) *DiscoveryService {
	return &DiscoveryService{canvas: c, links: links, logger: logger}
}

// Discover fetches the operator's active Canvas courses and splits them into
// approved vs. candidate by diffing against the link store.
func (s *DiscoveryService) Discover(ctx context.Context) (*Discovery, error) {
	courses, err := s.canvas.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	links, err := s.links.List(ctx)
	if err != nil {
		return nil, err
	}
	linkByCanvas := make(map[int64]*models.CourseLink, len(links))
	for _, l := range links {
		linkByCanvas[l.CanvasCourseID] = l
	}

	out := &Discovery{}
	for _, c := range courses {
		if l, ok := linkByCanvas[c.ID]; ok {
			out.Approved = append(out.Approved, ApprovedCourse{
				CanvasCourseID: c.ID,
				Name:           c.Name,
				FortisCourseID: l.FortisCourseID,
				LastSyncedAt:   l.LastSyncedAt,
				LastSyncStatus: l.LastSyncStatus,
				LastSyncError:  l.LastSyncError,
			})
			continue
		}
		term := ""
		if c.Term != nil {
			term = c.Term.Name
		}
		out.Candidates = append(out.Candidates, DiscoveredCourse{
			CanvasCourseID: c.ID,
			Name:           c.Name,
			Code:           c.CourseCode,
			Term:           term,
		})
	}
	return out, nil
}
