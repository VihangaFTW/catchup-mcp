package classroom

type SubmissionState string

const (
	SubmissionNew       SubmissionState = "NEW"
	SubmissionCreated   SubmissionState = "CREATED"
	SubmissionTurnedIn  SubmissionState = "TURNED_IN"
	SubmissionReturned  SubmissionState = "RETURNED"
	SubmissionReclaimed SubmissionState = "RECLAIMED_BY_STUDENT"
)

type Submission struct {
	ID           string
	CourseID     string
	CourseworkID string
	UserID       string
	State        SubmissionState
	Late         bool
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
