package classroom

import "slices"

type SubmissionState string

const (
	SubmissionNew       SubmissionState = "NEW"
	SubmissionCreated   SubmissionState = "CREATED"
	SubmissionTurnedIn  SubmissionState = "TURNED_IN"
	SubmissionReturned  SubmissionState = "RETURNED"
	SubmissionReclaimed SubmissionState = "RECLAIMED_BY_STUDENT"
)

type Submission struct {
	ID            string
	CourseID      string
	CourseworkID  string
	UserID        string
	State         SubmissionState
	Late          bool
	DraftGrade    *float64
	AssignedGrade *float64
	Answer        string
	Link          string
	Resources     []Resource
}

func (s Submission) Clone() Submission {
	s.Resources = slices.Clone(s.Resources)
	return s
}

func (s Submission) GradeToRelease() (float64, bool) {
	if s.DraftGrade == nil {
		return 0, false
	}

	if s.AssignedGrade != nil && *s.AssignedGrade == *s.DraftGrade {
		return 0, false
	}

	return *s.DraftGrade, true
}

func (s Submission) Outstanding() bool {
	switch s.State {
	case SubmissionNew, SubmissionCreated, SubmissionReclaimed:
		return true
	}
	return false
}

type Student struct {
	UserID string
	Name   string
}

func (s Student) Label() string {
	if s.Name == "" {
		return "student id " + s.UserID
	}
	return s.Name
}
