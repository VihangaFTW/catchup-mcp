package google

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

const (
	statePublished = "PUBLISHED"
	stateDraft     = "DRAFT"
)

type newMaterialJSON struct {
	Link      *newLinkJSON      `json:"link,omitempty"`
	DriveFile *newDriveFileJSON `json:"driveFile,omitempty"`
}

type newLinkJSON struct {
	URL string `json:"url"`
}

type newDriveFileJSON struct {
	DriveFile struct {
		ID string `json:"id"`
	} `json:"driveFile"`
	ShareMode string `json:"shareMode"`
}

type newCourseworkJSON struct {
	Title                  string                      `json:"title"`
	Description            string                      `json:"description,omitempty"`
	WorkType               string                      `json:"workType"`
	State                  string                      `json:"state"`
	MaxPoints              float64                     `json:"maxPoints,omitempty"`
	DueDate                *dateJSON                   `json:"dueDate,omitempty"`
	DueTime                *timeOfDayJSON              `json:"dueTime,omitempty"`
	TopicID                string                      `json:"topicId,omitempty"`
	MultipleChoiceQuestion *multipleChoiceQuestionJSON `json:"multipleChoiceQuestion,omitempty"`
	Materials              []newMaterialJSON           `json:"materials,omitempty"`
}

type courseworkPatchJSON struct {
	Title       *string        `json:"title,omitempty"`
	Description *string        `json:"description,omitempty"`
	State       string         `json:"state,omitempty"`
	MaxPoints   *float64       `json:"maxPoints,omitempty"`
	DueDate     *dateJSON      `json:"dueDate,omitempty"`
	DueTime     *timeOfDayJSON `json:"dueTime,omitempty"`
	TopicID     *string        `json:"topicId,omitempty"`
}

type newAnnouncementJSON struct {
	Text      string            `json:"text"`
	State     string            `json:"state"`
	Materials []newMaterialJSON `json:"materials,omitempty"`
}

type levelJSON struct {
	ID          string   `json:"id,omitempty"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Points      *float64 `json:"points,omitempty"`
}

type criterionJSON struct {
	ID          string      `json:"id,omitempty"`
	Title       string      `json:"title"`
	Description string      `json:"description,omitempty"`
	Levels      []levelJSON `json:"levels"`
}

type rubricJSON struct {
	ID           string          `json:"id,omitempty"`
	CourseID     string          `json:"courseId,omitempty"`
	CourseWorkID string          `json:"courseWorkId,omitempty"`
	Criteria     []criterionJSON `json:"criteria"`
}

func state(publish bool) string {
	if publish {
		return statePublished
	}
	return stateDraft
}

func newMaterials(links, driveFileIDs []string) []newMaterialJSON {
	var materials []newMaterialJSON

	for _, l := range links {
		materials = append(materials, newMaterialJSON{Link: &newLinkJSON{URL: l}})
	}

	for _, id := range driveFileIDs {
		df := &newDriveFileJSON{ShareMode: "VIEW"}
		df.DriveFile.ID = id
		materials = append(materials, newMaterialJSON{DriveFile: df})
	}

	return materials
}

func dueJSON(due time.Time) (*dateJSON, *timeOfDayJSON) {
	u := due.UTC()
	return &dateJSON{Year: u.Year(), Month: int(u.Month()), Day: u.Day()}, &timeOfDayJSON{Hours: u.Hour(), Minutes: u.Minute()}
}

func (gc *Classroom) CreateCoursework(ctx context.Context, cw classroom.NewCoursework) (classroom.Coursework, error) {
	path := pathCourses + url.PathEscape(cw.CourseID) + "/courseWork"

	body := newCourseworkJSON{
		Title:       cw.Title,
		Description: cw.Description,
		WorkType:    string(cw.WorkType),
		State:       state(cw.Publish),
		MaxPoints:   cw.MaxPoints,
		TopicID:     cw.TopicID,
		Materials:   newMaterials(cw.Links, cw.DriveFileIDs),
	}

	if !cw.Due.IsZero() {
		body.DueDate, body.DueTime = dueJSON(cw.Due)
	}

	if cw.WorkType == classroom.WorkMultipleChoice {
		body.MultipleChoiceQuestion = &multipleChoiceQuestionJSON{Choices: cw.Choices}
	}

	var created courseworkJSON

	if err := gc.do(ctx, http.MethodPost, path, nil, body, &created); err != nil {
		return classroom.Coursework{}, err
	}

	slog.InfoContext(ctx, "created coursework", "course", cw.CourseID, "coursework", created.ID, "state", created.State)

	return created.coursework(), nil
}

func (gc *Classroom) UpdateCoursework(ctx context.Context, courseID, id string, change classroom.CourseworkChange) (classroom.Coursework, error) {
	path := pathCourses + url.PathEscape(courseID) + "/courseWork/" + url.PathEscape(id)

	var body courseworkPatchJSON
	var mask []string

	if change.Title != nil {
		body.Title = change.Title
		mask = append(mask, "title")
	}

	if change.Description != nil {
		body.Description = change.Description
		mask = append(mask, "description")
	}

	if change.MaxPoints != nil {
		body.MaxPoints = change.MaxPoints
		mask = append(mask, "maxPoints")
	}

	if change.Due != nil {
		body.DueDate, body.DueTime = dueJSON(*change.Due)
		mask = append(mask, "dueDate", "dueTime")
	}

	if change.TopicID != nil {
		body.TopicID = change.TopicID
		mask = append(mask, "topicId")
	}

	if change.Publish {
		body.State = statePublished
		mask = append(mask, "state")
	}

	q := url.Values{}
	q.Set("updateMask", strings.Join(mask, ","))

	var updated courseworkJSON

	if err := gc.do(ctx, http.MethodPatch, path, q, body, &updated); err != nil {
		return classroom.Coursework{}, err
	}

	slog.InfoContext(ctx, "updated coursework", "course", courseID, "coursework", id, "fields", mask)

	return updated.coursework(), nil
}

func (gc *Classroom) CreateTopic(ctx context.Context, courseID, name string) (classroom.Topic, error) {
	path := pathCourses + url.PathEscape(courseID) + "/topics"

	var created struct {
		TopicID string `json:"topicId"`
		Name    string `json:"name"`
	}

	if err := gc.do(ctx, http.MethodPost, path, nil, map[string]string{"name": name}, &created); err != nil {
		return classroom.Topic{}, err
	}

	slog.InfoContext(ctx, "created topic", "course", courseID, "topic", created.TopicID)

	return classroom.Topic{ID: created.TopicID, Name: created.Name}, nil
}

func (gc *Classroom) CreateAnnouncement(ctx context.Context, a classroom.NewAnnouncement) (classroom.Post, error) {
	path := pathCourses + url.PathEscape(a.CourseID) + "/announcements"

	body := newAnnouncementJSON{
		Text:      a.Text,
		State:     state(a.Publish),
		Materials: newMaterials(a.Links, a.DriveFileIDs),
	}

	var created announcementJSON

	if err := gc.do(ctx, http.MethodPost, path, nil, body, &created); err != nil {
		return classroom.Post{}, err
	}

	slog.InfoContext(ctx, "created announcement", "course", a.CourseID, "announcement", created.ID)

	return created.post(), nil
}

func (gc *Classroom) CreateRubric(ctx context.Context, courseID, courseworkID string, criteria []classroom.Criterion) (classroom.Rubric, error) {
	path := pathCourses + url.PathEscape(courseID) + "/courseWork/" + url.PathEscape(courseworkID) + "/rubrics"

	body := rubricJSON{Criteria: criteriaJSON(criteria, false)}

	var created rubricJSON

	if err := gc.do(ctx, http.MethodPost, path, nil, body, &created); err != nil {
		return classroom.Rubric{}, err
	}

	slog.InfoContext(ctx, "created rubric", "course", courseID, "coursework", courseworkID, "rubric", created.ID)

	return created.rubric(), nil
}

func (gc *Classroom) DeleteCoursework(ctx context.Context, courseID, id string) error {
	path := pathCourses + url.PathEscape(courseID) + "/courseWork/" + url.PathEscape(id)

	if err := gc.do(ctx, http.MethodDelete, path, nil, nil, nil); err != nil {
		return err
	}

	slog.InfoContext(ctx, "deleted coursework", "course", courseID, "coursework", id)

	return nil
}

func (gc *Classroom) DeleteAnnouncement(ctx context.Context, courseID, id string) error {
	path := pathCourses + url.PathEscape(courseID) + "/announcements/" + url.PathEscape(id)

	if err := gc.do(ctx, http.MethodDelete, path, nil, nil, nil); err != nil {
		return err
	}

	slog.InfoContext(ctx, "deleted announcement", "course", courseID, "announcement", id)

	return nil
}

func (gc *Classroom) DeleteTopic(ctx context.Context, courseID, id string) error {
	path := pathCourses + url.PathEscape(courseID) + "/topics/" + url.PathEscape(id)

	if err := gc.do(ctx, http.MethodDelete, path, nil, nil, nil); err != nil {
		return err
	}

	slog.InfoContext(ctx, "deleted topic", "course", courseID, "topic", id)

	return nil
}

func criteriaJSON(criteria []classroom.Criterion, keepIDs bool) []criterionJSON {
	out := make([]criterionJSON, 0, len(criteria))

	for _, c := range criteria {
		cj := criterionJSON{Title: c.Title, Description: c.Description}

		if keepIDs {
			cj.ID = c.ID
		}

		for _, l := range c.Levels {
			lj := levelJSON{Title: l.Title, Description: l.Description, Points: l.Points}

			if keepIDs {
				lj.ID = l.ID
			}

			cj.Levels = append(cj.Levels, lj)
		}

		out = append(out, cj)
	}

	return out
}

func (rj rubricJSON) rubric() classroom.Rubric {
	r := classroom.Rubric{ID: rj.ID, CourseID: rj.CourseID, CourseworkID: rj.CourseWorkID}

	for _, c := range rj.Criteria {
		crit := classroom.Criterion{ID: c.ID, Title: c.Title, Description: c.Description}

		for _, l := range c.Levels {
			crit.Levels = append(crit.Levels, classroom.Level{ID: l.ID, Title: l.Title, Description: l.Description, Points: l.Points})
		}

		r.Criteria = append(r.Criteria, crit)
	}

	return r
}
