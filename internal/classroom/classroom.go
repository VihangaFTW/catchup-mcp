package classroom

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var ErrNotFound = errors.New("not found")

type CourseRole string

const (
	RoleTeacher CourseRole = "teacher"
	RoleStudent CourseRole = "student"
)

func (r CourseRole) Other() CourseRole {
	if r == RoleTeacher {
		return RoleStudent
	}

	return RoleTeacher
}

type CourseState string

const (
	StateActive   CourseState = "ACTIVE"
	StateArchived CourseState = "ARCHIVED"
)

type Course struct {
	ID      string
	Name    string
	Section string
	// DescriptionHeading is the title shown above the description
	// on the "About" page of the course.
	DescriptionHeading string
	Description        string
	Level              string
	Subject            string
	Room               string
	State              CourseState
}

// Topic is a heading that groups the classwork of one course.
type Topic struct {
	ID   string
	Name string
}

func (t Topic) Label() string {
	return fmt.Sprintf("%s (id %s)", t.Name, t.ID)
}

// WorkType is a classwork type in the format accepted by the Google API.
type WorkType string

const (
	WorkAssignment     WorkType = "ASSIGNMENT"
	WorkShortAnswer    WorkType = "SHORT_ANSWER_QUESTION"
	WorkMultipleChoice WorkType = "MULTIPLE_CHOICE_QUESTION"
)

// Label gives the value in lower case with spaces.
func (w WorkType) Label() string {
	return strings.ToLower(strings.ReplaceAll(string(w), "_", " "))
}

type ResourceKind string

const (
	ResourceDriveFile ResourceKind = "Google Drive file"
	ResourceLink      ResourceKind = "link"
	ResourceYouTube   ResourceKind = "YouTube video"
	ResourceForm      ResourceKind = "form"
)

type Resource struct {
	Kind  ResourceKind
	Title string
	URL   string
	// DriveFileID is only set for a Google Drive resource.
	DriveFileID string
}

func (r Resource) Label() string {
	label := string(r.Kind)

	if r.Title != "" {
		label += fmt.Sprintf(": %q", r.Title)
	}

	if r.DriveFileID != "" {
		label += fmt.Sprintf(" (Drive file id %s)", r.DriveFileID)
	}

	if r.URL != "" {
		label += ": " + r.URL
	}

	return label
}

type AssigneeMode string

const (
	AssignAllStudents        AssigneeMode = "ALL_STUDENTS"
	AssignIndividualStudents AssigneeMode = "INDIVIDUAL_STUDENTS"
)

type CourseworkState string

const (
	WorkPublished CourseworkState = "PUBLISHED"
	WorkDraft     CourseworkState = "DRAFT"
	WorkDeleted   CourseworkState = "DELETED"
)

// Coursework is a post that can have a due date and student submissions.
// In most cases, this would be an assignment or a question.
type Coursework struct {
	ID       string
	CourseID string
	// TopicID is empty when the coursework has no topic.
	TopicID     string
	Title       string
	Description string
	WorkType    WorkType
	State       CourseworkState
	// MaxPoints is zero when the coursework is ungraded.
	MaxPoints float64
	// Due is zero when the coursework has no due date.
	Due       time.Time
	Created   time.Time
	Scheduled time.Time
	Assignees AssigneeMode
	// Link opens the coursework in the Classroom web app.
	Link string
	// Choices holds the options of a multiple-choice question.
	Choices   []string
	Resources []Resource
}

func (cw Coursework) Label() string {
	return fmt.Sprintf("%s (id %s)", cw.Title, cw.ID)
}

// Clone returns a copy of w that shares no slices with w.
func (cw Coursework) Clone() Coursework {
	cw.Choices = slices.Clone(cw.Choices)
	cw.Resources = slices.Clone(cw.Resources)
	return cw
}

// Posted is when the coursework became visible to the class: its scheduled
// time, or its creation time when it was not scheduled.
func (cw Coursework) Posted() time.Time {
	if !cw.Scheduled.IsZero() {
		return cw.Scheduled
	}
	return cw.Created
}

// Label returns a human readable identifier for a Course.
func (c Course) Label() string {
	label := c.Name

	if c.Section != "" {
		label += ", " + c.Section
	}

	if c.State == StateArchived {
		label += " [archived]"
	}

	return fmt.Sprintf("%s (id %s)", label, c.ID)
}

func (c Course) Meta() string {
	meta := c.Name

	if c.Section != "" {
		meta += ", " + c.Section
	}

	switch {
	case c.DescriptionHeading != "" && c.Description != "":
		meta += " - " + c.DescriptionHeading + ": " + c.Description
	case c.DescriptionHeading != "":
		meta += " - " + c.DescriptionHeading
	case c.Description != "":
		meta += " - " + c.Description
	}

	if c.Level != "" {
		meta += " [level: " + c.Level + "]"
	}

	if c.Subject != "" {
		meta += " [subject: " + c.Subject + "]"
	}

	if c.Room != "" {
		meta += " [room: " + c.Room + "]"
	}

	if c.State == StateArchived {
		meta += " [archived]"
	}

	return meta
}

type Classroom interface {
	ListCourses(ctx context.Context, role CourseRole, states []CourseState) ([]Course, error)
	ListTopics(ctx context.Context, courseID string) ([]Topic, error)
	ListCoursework(ctx context.Context, courseID string) ([]Coursework, error)
	GetCoursework(ctx context.Context, courseID, id string) (Coursework, error)
	ListMaterials(ctx context.Context, courseID string) ([]Post, error)
	ListAnnouncements(ctx context.Context, courseID string) ([]Post, error)
	ListSubmissions(ctx context.Context, courseID, courseworkID string) ([]Submission, error)
	ListStudents(ctx context.Context, courseID string) ([]Student, error)
	ListDrafts(ctx context.Context, courseID string) ([]Post, error)
	GetMaterial(ctx context.Context, courseID, id string) (Post, error)
	GetAnnouncement(ctx context.Context, courseID, id string) (Post, error)
	GetSubmission(ctx context.Context, courseID, courseworkID, id string) (Submission, error)
	ListRubrics(ctx context.Context, courseID, courseworkID string) ([]Rubric, error)
	CreateCoursework(ctx context.Context, cw NewCoursework) (Coursework, error)
	UpdateCoursework(ctx context.Context, courseID, id string, change CourseworkChange) (Coursework, error)
	CreateTopic(ctx context.Context, courseID, name string) (Topic, error)
	UpdateTopic(ctx context.Context, courseID, id, name string) (Topic, error)
	CreateAnnouncement(ctx context.Context, a NewAnnouncement) (Post, error)
	UpdateAnnouncement(ctx context.Context, courseID, id string, change AnnouncementChange) (Post, error)
	CreateMaterial(ctx context.Context, m NewMaterial) (Post, error)
	UpdateMaterial(ctx context.Context, courseID, id string, change MaterialChange) (Post, error)
	CreateRubric(ctx context.Context, courseID, courseworkID string, criteria []Criterion) (Rubric, error)
	UpdateRubric(ctx context.Context, courseID, courseworkID, id string, criteria []Criterion) (Rubric, error)
	GradeSubmission(ctx context.Context, courseID, courseworkID, id string, change GradeChange) (Submission, error)
	ReturnSubmission(ctx context.Context, courseID, courseworkID, id string) error
	DeleteCoursework(ctx context.Context, courseID, id string) error
	DeleteAnnouncement(ctx context.Context, courseID, id string) error
	DeleteMaterial(ctx context.Context, courseID, id string) error
	DeleteTopic(ctx context.Context, courseID, id string) error
	DeleteRubric(ctx context.Context, courseID, courseworkID, id string) error
}
