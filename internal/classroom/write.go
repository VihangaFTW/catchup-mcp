package classroom

import (
	"errors"
	"slices"
	"time"
)

var (
	ErrPermissionDenied   = errors.New("permission denied")
	ErrAlreadyExists      = errors.New("already exists")
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrFailedPrecondition = errors.New("failed precondition")
	ErrInternal           = errors.New("internal error")
)

type NewCoursework struct {
	CourseID     string
	Title        string
	Description  string
	WorkType     WorkType
	Choices      []string
	MaxPoints    float64
	Due          time.Time
	TopicID      string
	Links        []string
	DriveFileIDs []string
	Publish      bool
}

type CourseworkChange struct {
	Title       *string
	Description *string
	Due         *time.Time
	MaxPoints   *float64
	TopicID     *string
	Publish     bool
}

func (c CourseworkChange) Empty() bool {
	return c.Title == nil && c.Description == nil && c.Due == nil && c.MaxPoints == nil && c.TopicID == nil && !c.Publish
}

type NewAnnouncement struct {
	CourseID     string
	Text         string
	Links        []string
	DriveFileIDs []string
	Publish      bool
}

type AnnouncementChange struct {
	Text    *string
	Publish bool
}

func (c AnnouncementChange) Empty() bool {
	return c.Text == nil && !c.Publish
}

type NewMaterial struct {
	CourseID     string
	Title        string
	Description  string
	TopicID      string
	Links        []string
	DriveFileIDs []string
	Publish      bool
}

type MaterialChange struct {
	Title       *string
	Description *string
	TopicID     *string
	Publish     bool
}

func (c MaterialChange) Empty() bool {
	return c.Title == nil && c.Description == nil && c.TopicID == nil && !c.Publish
}

type GradeChange struct {
	Draft    *float64
	Assigned *float64
}

type Level struct {
	ID          string
	Title       string
	Description string
	Points      *float64
}

type Criterion struct {
	ID          string
	Title       string
	Description string
	Levels      []Level
}

type Rubric struct {
	ID           string
	CourseID     string
	CourseworkID string
	Criteria     []Criterion
}

func (r Rubric) Clone() Rubric {
	r.Criteria = slices.Clone(r.Criteria)

	for i := range r.Criteria {
		r.Criteria[i].Levels = slices.Clone(r.Criteria[i].Levels)
	}

	return r
}
