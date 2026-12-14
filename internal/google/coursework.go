package google

import (
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type courseworkJSON struct {
	CourseID      string    `json:"courseId"`
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	TopicID       string    `json:"topicId"`
	State         string    `json:"state"`
	WorkType      string    `json:"workType"`
	MaxPoints     float64   `json:"maxPoints"`
	AlternateLink string    `json:"alternateLink"`
	AssigneeMode  string    `json:"assigneeMode"`
	CreationTime  time.Time `json:"creationTime"`
	ScheduledTime time.Time `json:"scheduledTime"`
	// DueDate is nil when the coursework has no due date.
	DueDate                *dateJSON                  `json:"dueDate"`
	DueTime                timeOfDayJSON              `json:"dueTime"`
	MultipleChoiceQuestion multipleChoiceQuestionJSON `json:"multipleChoiceQuestion"`
	Materials              []materialJSON             `json:"materials"`
}

func (cj courseworkJSON) coursework() classroom.Coursework {
	cw := classroom.Coursework{
		CourseID:    cj.CourseID,
		ID:          cj.ID,
		Description: cj.Description,
		Title:       cj.Title,
		TopicID:     cj.TopicID,
		WorkType:    classroom.WorkType(cj.WorkType),
		State:       classroom.CourseworkState(cj.State),
		MaxPoints:   cj.MaxPoints,
		Created:     cj.CreationTime,
		Scheduled:   cj.ScheduledTime,
		Assignees:   classroom.AssigneeMode(cj.AssigneeMode),
		Link:        cj.AlternateLink,
		Choices:     cj.MultipleChoiceQuestion.Choices,
		Resources:   resources(cj.Materials),
	}

	if cj.DueDate != nil {
		cw.Due = cj.DueDate.at(cj.DueTime)
	}

	return cw
}

type multipleChoiceQuestionJSON struct {
	Choices []string `json:"choices"`
}

// dateJSON is a calendar date. The API leaves out a field that is zero.
type dateJSON struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

// timeOfDayJSON is a time of day. The API leaves out a field that is zero.
type timeOfDayJSON struct {
	Hours   int `json:"hours"`
	Minutes int `json:"minutes"`
	Seconds int `json:"seconds"`
}

// at joins the date and the time of day. The API gives both in UTC.
func (d dateJSON) at(t timeOfDayJSON) time.Time {
	return time.Date(d.Year, time.Month(d.Month), d.Day, t.Hours, t.Minutes, t.Seconds, 0, time.UTC)
}

// materialJSON is one attachment. Exactly one of its fields is set.
// In other languages, this would be modelled as an enum.
type materialJSON struct {
	DriveFile    *sharedDriveFileJSON `json:"driveFile"`
	YouTubeVideo *youtubeVideoJSON    `json:"youtubeVideo"`
	Link         *linkJSON            `json:"link"`
	Form         *formJSON            `json:"form"`
}

// sharedDriveFileJSON wraps a Drive file together with how it is shared with
// the students.
type sharedDriveFileJSON struct {
	DriveFile driveFileJSON `json:"driveFile"`
}

type driveFileJSON struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	AlternateLink string `json:"alternateLink"`
}

type youtubeVideoJSON struct {
	Title         string `json:"title"`
	AlternateLink string `json:"alternateLink"`
}

type linkJSON struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type formJSON struct {
	Title   string `json:"title"`
	FormURL string `json:"formUrl"`
}

// resource returns the material as a Resource. It returns false for unrecognized kinds.
func (mj materialJSON) resource() (classroom.Resource, bool) {
	switch {
	case mj.DriveFile != nil:
		f := mj.DriveFile.DriveFile
		return classroom.Resource{Kind: classroom.ResourceDriveFile, Title: f.Title, URL: f.AlternateLink, DriveFileID: f.ID}, true
	case mj.YouTubeVideo != nil:
		return classroom.Resource{Kind: classroom.ResourceYouTube, Title: mj.YouTubeVideo.Title, URL: mj.YouTubeVideo.AlternateLink}, true
	case mj.Link != nil:
		return classroom.Resource{Kind: classroom.ResourceLink, Title: mj.Link.Title, URL: mj.Link.URL}, true
	case mj.Form != nil:
		return classroom.Resource{Kind: classroom.ResourceForm, Title: mj.Form.Title, URL: mj.Form.FormURL}, true
	}

	return classroom.Resource{}, false
}

func resources(materials []materialJSON) []classroom.Resource {
	var res []classroom.Resource

	for _, m := range materials {
		if r, ok := m.resource(); ok {
			res = append(res, r)
		}
	}

	return res
}
