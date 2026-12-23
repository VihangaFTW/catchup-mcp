package google

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type announcementPatchJSON struct {
	Text  *string `json:"text,omitempty"`
	State string  `json:"state,omitempty"`
}

type newCourseworkMaterialJSON struct {
	Title       string            `json:"title"`
	Description string            `json:"description,omitempty"`
	State       string            `json:"state"`
	TopicID     string            `json:"topicId,omitempty"`
	Materials   []newMaterialJSON `json:"materials,omitempty"`
}

type courseworkMaterialPatchJSON struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	State       string  `json:"state,omitempty"`
	TopicID     *string `json:"topicId,omitempty"`
}

type gradePatchJSON struct {
	DraftGrade    *float64 `json:"draftGrade,omitempty"`
	AssignedGrade *float64 `json:"assignedGrade,omitempty"`
}

func coursePath(courseID string, parts ...string) string {
	path := pathCourses + url.PathEscape(courseID)

	for _, p := range parts {
		path += "/" + url.PathEscape(p)
	}

	return path
}

func maskQuery(fields ...string) url.Values {
	return url.Values{"updateMask": {strings.Join(fields, ",")}}
}

func (gc *Classroom) ListDrafts(ctx context.Context, courseID string) ([]classroom.Post, error) {
	work, _, err := listAll[courseworkJSON](ctx, gc, coursePath(courseID, "courseWork"), "courseWork", url.Values{"courseWorkStates": {stateDraft}})

	if err != nil {
		return nil, err
	}

	materials, _, err := listAll[courseworkMaterialJSON](ctx, gc, coursePath(courseID, "courseWorkMaterials"), "courseWorkMaterial", url.Values{"courseWorkMaterialStates": {stateDraft}})

	if err != nil {
		return nil, err
	}

	announcements, _, err := listAll[announcementJSON](ctx, gc, coursePath(courseID, "announcements"), "announcements", url.Values{"announcementStates": {stateDraft}})

	if err != nil {
		return nil, err
	}

	drafts := make([]classroom.Post, 0, len(work)+len(materials)+len(announcements))

	for _, cj := range work {
		drafts = append(drafts, cj.coursework().Post())
	}

	for _, mj := range materials {
		drafts = append(drafts, mj.post())
	}

	for _, aj := range announcements {
		drafts = append(drafts, aj.post())
	}

	slog.DebugContext(ctx, "listed drafts", "course", courseID, "drafts", len(drafts))

	return drafts, nil
}

func (gc *Classroom) GetMaterial(ctx context.Context, courseID, id string) (classroom.Post, error) {
	var mj courseworkMaterialJSON

	if err := gc.get(ctx, coursePath(courseID, "courseWorkMaterials", id), nil, &mj); err != nil {
		return classroom.Post{}, err
	}

	return mj.post(), nil
}

func (gc *Classroom) GetAnnouncement(ctx context.Context, courseID, id string) (classroom.Post, error) {
	var aj announcementJSON

	if err := gc.get(ctx, coursePath(courseID, "announcements", id), nil, &aj); err != nil {
		return classroom.Post{}, err
	}

	return aj.post(), nil
}

func (gc *Classroom) GetSubmission(ctx context.Context, courseID, courseworkID, id string) (classroom.Submission, error) {
	var sj submissionJSON

	if err := gc.get(ctx, coursePath(courseID, "courseWork", courseworkID, "studentSubmissions", id), nil, &sj); err != nil {
		return classroom.Submission{}, err
	}

	return sj.submission(), nil
}

func (gc *Classroom) ListRubrics(ctx context.Context, courseID, courseworkID string) ([]classroom.Rubric, error) {
	items, _, err := listAll[rubricJSON](ctx, gc, coursePath(courseID, "courseWork", courseworkID, "rubrics"), "rubrics", url.Values{})

	if err != nil {
		return nil, err
	}

	rubrics := make([]classroom.Rubric, 0, len(items))

	for _, rj := range items {
		rubrics = append(rubrics, rj.rubric())
	}

	slog.DebugContext(ctx, "listed rubrics", "course", courseID, "coursework", courseworkID, "rubrics", len(rubrics))

	return rubrics, nil
}

func (gc *Classroom) UpdateTopic(ctx context.Context, courseID, id, name string) (classroom.Topic, error) {
	var updated struct {
		TopicID string `json:"topicId"`
		Name    string `json:"name"`
	}

	if err := gc.do(ctx, http.MethodPatch, coursePath(courseID, "topics", id), maskQuery("name"), map[string]string{"name": name}, &updated); err != nil {
		return classroom.Topic{}, err
	}

	slog.InfoContext(ctx, "updated topic", "course", courseID, "topic", id)

	return classroom.Topic{ID: updated.TopicID, Name: updated.Name}, nil
}

func (gc *Classroom) UpdateAnnouncement(ctx context.Context, courseID, id string, change classroom.AnnouncementChange) (classroom.Post, error) {
	var body announcementPatchJSON
	var mask []string

	if change.Text != nil {
		body.Text = change.Text
		mask = append(mask, "text")
	}

	if change.Publish {
		body.State = statePublished
		mask = append(mask, "state")
	}

	var updated announcementJSON

	if err := gc.do(ctx, http.MethodPatch, coursePath(courseID, "announcements", id), maskQuery(mask...), body, &updated); err != nil {
		return classroom.Post{}, err
	}

	slog.InfoContext(ctx, "updated announcement", "course", courseID, "announcement", id, "fields", mask)

	return updated.post(), nil
}

func (gc *Classroom) CreateMaterial(ctx context.Context, m classroom.NewMaterial) (classroom.Post, error) {
	body := newCourseworkMaterialJSON{
		Title:       m.Title,
		Description: m.Description,
		State:       state(m.Publish),
		TopicID:     m.TopicID,
		Materials:   newMaterials(m.Links, m.DriveFileIDs),
	}

	var created courseworkMaterialJSON

	if err := gc.do(ctx, http.MethodPost, coursePath(m.CourseID, "courseWorkMaterials"), nil, body, &created); err != nil {
		return classroom.Post{}, err
	}

	slog.InfoContext(ctx, "created material", "course", m.CourseID, "material", created.ID, "state", created.State)

	return created.post(), nil
}

func (gc *Classroom) UpdateMaterial(ctx context.Context, courseID, id string, change classroom.MaterialChange) (classroom.Post, error) {
	var body courseworkMaterialPatchJSON
	var mask []string

	if change.Title != nil {
		body.Title = change.Title
		mask = append(mask, "title")
	}

	if change.Description != nil {
		body.Description = change.Description
		mask = append(mask, "description")
	}

	if change.TopicID != nil {
		body.TopicID = change.TopicID
		mask = append(mask, "topicId")
	}

	if change.Publish {
		body.State = statePublished
		mask = append(mask, "state")
	}

	var updated courseworkMaterialJSON

	if err := gc.do(ctx, http.MethodPatch, coursePath(courseID, "courseWorkMaterials", id), maskQuery(mask...), body, &updated); err != nil {
		return classroom.Post{}, err
	}

	slog.InfoContext(ctx, "updated material", "course", courseID, "material", id, "fields", mask)

	return updated.post(), nil
}

func (gc *Classroom) DeleteMaterial(ctx context.Context, courseID, id string) error {
	if err := gc.do(ctx, http.MethodDelete, coursePath(courseID, "courseWorkMaterials", id), nil, nil, nil); err != nil {
		return err
	}

	slog.InfoContext(ctx, "deleted material", "course", courseID, "material", id)

	return nil
}

func (gc *Classroom) UpdateRubric(ctx context.Context, courseID, courseworkID, id string, criteria []classroom.Criterion) (classroom.Rubric, error) {
	body := rubricJSON{Criteria: criteriaJSON(criteria, true)}

	var updated rubricJSON

	if err := gc.do(ctx, http.MethodPatch, coursePath(courseID, "courseWork", courseworkID, "rubrics", id), maskQuery("criteria"), body, &updated); err != nil {
		return classroom.Rubric{}, err
	}

	slog.InfoContext(ctx, "updated rubric", "course", courseID, "coursework", courseworkID, "rubric", id)

	return updated.rubric(), nil
}

func (gc *Classroom) DeleteRubric(ctx context.Context, courseID, courseworkID, id string) error {
	if err := gc.do(ctx, http.MethodDelete, coursePath(courseID, "courseWork", courseworkID, "rubrics", id), nil, nil, nil); err != nil {
		return err
	}

	slog.InfoContext(ctx, "deleted rubric", "course", courseID, "coursework", courseworkID, "rubric", id)

	return nil
}

func (gc *Classroom) GradeSubmission(ctx context.Context, courseID, courseworkID, id string, change classroom.GradeChange) (classroom.Submission, error) {
	body := gradePatchJSON{DraftGrade: change.Draft, AssignedGrade: change.Assigned}

	var mask []string

	if change.Draft != nil {
		mask = append(mask, "draftGrade")
	}

	if change.Assigned != nil {
		mask = append(mask, "assignedGrade")
	}

	var updated submissionJSON

	if err := gc.do(ctx, http.MethodPatch, coursePath(courseID, "courseWork", courseworkID, "studentSubmissions", id), maskQuery(mask...), body, &updated); err != nil {
		return classroom.Submission{}, err
	}

	slog.InfoContext(ctx, "graded submission", "course", courseID, "coursework", courseworkID, "submission", id, "fields", mask)

	return updated.submission(), nil
}

func (gc *Classroom) ReturnSubmission(ctx context.Context, courseID, courseworkID, id string) error {
	path := coursePath(courseID, "courseWork", courseworkID, "studentSubmissions", id) + ":return"

	if err := gc.do(ctx, http.MethodPost, path, nil, struct{}{}, nil); err != nil {
		return err
	}

	slog.InfoContext(ctx, "returned submission", "course", courseID, "coursework", courseworkID, "submission", id)

	return nil
}
