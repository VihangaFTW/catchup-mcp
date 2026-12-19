package classroom

import (
	"errors"
	"time"
)

var (
	ErrPermissionDenied   = errors.New("permission denied")
	ErrAlreadyExists      = errors.New("already exists")
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrFailedPrecondition = errors.New("failed precondition")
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

type Level struct {
	Title       string
	Description string
	Points      *float64
}

type Criterion struct {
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
