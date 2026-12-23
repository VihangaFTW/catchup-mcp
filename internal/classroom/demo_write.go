package classroom

import (
	"context"
	"slices"
	"strings"
	"time"
)

func (f *Fake) ListDrafts(ctx context.Context, courseID string) ([]Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return nil, f.Err
	}

	var drafts []Post

	for _, w := range f.Coursework[courseID] {
		if w.State == WorkDraft {
			drafts = append(drafts, w.Post())
		}
	}

	for _, p := range slices.Concat(f.Materials[courseID], f.Announcements[courseID]) {
		if p.State == WorkDraft {
			drafts = append(drafts, p.Clone())
		}
	}

	return drafts, nil
}

func (f *Fake) GetMaterial(ctx context.Context, courseID, id string) (Post, error) {
	return f.getPost(f.Materials, courseID, id)
}

func (f *Fake) GetAnnouncement(ctx context.Context, courseID, id string) (Post, error) {
	return f.getPost(f.Announcements, courseID, id)
}

func (f *Fake) getPost(posts map[string][]Post, courseID, id string) (Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Post{}, f.Err
	}

	i := slices.IndexFunc(posts[courseID], func(p Post) bool { return p.ID == id })

	if i < 0 {
		return Post{}, ErrNotFound
	}

	p := posts[courseID][i].Clone()

	if p.State == "" {
		p.State = WorkPublished
	}

	return p, nil
}

func (f *Fake) UpdateTopic(ctx context.Context, courseID, id, name string) (Topic, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Topic{}, f.Err
	}

	topics := f.Topics[courseID]
	i := slices.IndexFunc(topics, func(t Topic) bool { return t.ID == id })

	if i < 0 {
		return Topic{}, ErrNotFound
	}

	if slices.ContainsFunc(topics, func(t Topic) bool { return t.ID != id && strings.EqualFold(t.Name, name) }) {
		return Topic{}, ErrFailedPrecondition
	}

	topics[i].Name = name

	return topics[i], nil
}

func (f *Fake) UpdateAnnouncement(ctx context.Context, courseID, id string, change AnnouncementChange) (Post, error) {
	return f.updatePost(f.Announcements, courseID, id, func(p *Post) {
		if change.Text != nil {
			p.Description = *change.Text
		}

		if change.Publish {
			p.State = WorkPublished
		}
	})
}

func (f *Fake) CreateMaterial(ctx context.Context, m NewMaterial) (Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Post{}, f.Err
	}

	if !f.courseExists(m.CourseID) {
		return Post{}, ErrNotFound
	}

	id := f.newID("m")

	p := Post{
		Kind:        PostMaterial,
		ID:          id,
		CourseID:    m.CourseID,
		TopicID:     m.TopicID,
		Title:       m.Title,
		Description: m.Description,
		State:       fakeState(m.Publish),
		Created:     time.Now().UTC(),
		Link:        "https://classroom.google.com/c/demo" + m.CourseID + "/m/demo" + id + "/details",
		Resources:   fakeResources(m.Links, m.DriveFileIDs),
	}

	if f.ClientMade == nil {
		f.ClientMade = map[string]bool{}
	}

	if f.Materials == nil {
		f.Materials = map[string][]Post{}
	}

	f.ClientMade[m.CourseID+"/"+id] = true
	f.Materials[m.CourseID] = append(f.Materials[m.CourseID], p)

	return p.Clone(), nil
}

func (f *Fake) UpdateMaterial(ctx context.Context, courseID, id string, change MaterialChange) (Post, error) {
	return f.updatePost(f.Materials, courseID, id, func(p *Post) {
		if change.Title != nil {
			p.Title = *change.Title
		}

		if change.Description != nil {
			p.Description = *change.Description
		}

		if change.TopicID != nil {
			p.TopicID = *change.TopicID
		}

		if change.Publish {
			p.State = WorkPublished
		}
	})
}

func (f *Fake) updatePost(posts map[string][]Post, courseID, id string, apply func(*Post)) (Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Post{}, f.Err
	}

	i := slices.IndexFunc(posts[courseID], func(p Post) bool { return p.ID == id })

	if i < 0 {
		return Post{}, ErrNotFound
	}

	if !f.ClientMade[courseID+"/"+id] {
		return Post{}, ErrPermissionDenied
	}

	apply(&posts[courseID][i])

	return posts[courseID][i].Clone(), nil
}

func (f *Fake) DeleteMaterial(ctx context.Context, courseID, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return f.Err
	}

	return f.deletePost(f.Materials, courseID, id)
}

func (f *Fake) deletePost(posts map[string][]Post, courseID, id string) error {
	i := slices.IndexFunc(posts[courseID], func(p Post) bool { return p.ID == id })

	if i < 0 {
		return ErrNotFound
	}

	if !f.ClientMade[courseID+"/"+id] {
		return ErrPermissionDenied
	}

	posts[courseID] = slices.Delete(posts[courseID], i, i+1)

	return nil
}

func (f *Fake) ListRubrics(ctx context.Context, courseID, courseworkID string) ([]Rubric, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return nil, f.Err
	}

	if !slices.ContainsFunc(f.Coursework[courseID], func(w Coursework) bool { return w.ID == courseworkID }) {
		return nil, ErrNotFound
	}

	var rubrics []Rubric

	for _, r := range f.Rubrics[courseID+"/"+courseworkID] {
		rubrics = append(rubrics, r.Clone())
	}

	return rubrics, nil
}

func (f *Fake) UpdateRubric(ctx context.Context, courseID, courseworkID, id string, criteria []Criterion) (Rubric, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Rubric{}, f.Err
	}

	rubrics := f.Rubrics[courseID+"/"+courseworkID]
	i := slices.IndexFunc(rubrics, func(r Rubric) bool { return r.ID == id })

	if i < 0 {
		return Rubric{}, ErrNotFound
	}

	rubrics[i].Criteria = f.identifyCriteria(criteria)

	return rubrics[i].Clone(), nil
}

func (f *Fake) DeleteRubric(ctx context.Context, courseID, courseworkID, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return f.Err
	}

	key := courseID + "/" + courseworkID
	i := slices.IndexFunc(f.Rubrics[key], func(r Rubric) bool { return r.ID == id })

	if i < 0 {
		return ErrNotFound
	}

	f.Rubrics[key] = slices.Delete(f.Rubrics[key], i, i+1)

	return nil
}

func (f *Fake) identifyCriteria(criteria []Criterion) []Criterion {
	identified := Rubric{Criteria: criteria}.Clone().Criteria

	for i := range identified {
		c := &identified[i]

		if c.ID == "" {
			c.ID = f.newID("c")
		}

		for j := range c.Levels {
			if c.Levels[j].ID == "" {
				c.Levels[j].ID = f.newID("l")
			}
		}
	}

	return identified
}

func (f *Fake) GetSubmission(ctx context.Context, courseID, courseworkID, id string) (Submission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Submission{}, f.Err
	}

	s := f.submission(courseID, courseworkID, id)

	if s == nil {
		return Submission{}, ErrNotFound
	}

	return s.Clone(), nil
}

func (f *Fake) GradeSubmission(ctx context.Context, courseID, courseworkID, id string, change GradeChange) (Submission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return Submission{}, f.Err
	}

	s := f.submission(courseID, courseworkID, id)

	if s == nil {
		return Submission{}, ErrNotFound
	}

	if !f.ClientMade[courseID+"/"+courseworkID] {
		return Submission{}, ErrPermissionDenied
	}

	if change.Draft != nil {
		s.DraftGrade = new(*change.Draft)
	}

	if change.Assigned != nil {
		s.AssignedGrade = new(*change.Assigned)
	}

	return s.Clone(), nil
}

func (f *Fake) ReturnSubmission(ctx context.Context, courseID, courseworkID, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.Err != nil {
		return f.Err
	}

	s := f.submission(courseID, courseworkID, id)

	if s == nil {
		return ErrNotFound
	}

	if !f.ClientMade[courseID+"/"+courseworkID] {
		return ErrPermissionDenied
	}

	if s.Outstanding() {
		return ErrFailedPrecondition
	}

	s.State = SubmissionReturned

	return nil
}

func (f *Fake) submission(courseID, courseworkID, id string) *Submission {
	subs := f.Submissions[courseID]

	i := slices.IndexFunc(subs, func(s Submission) bool { return s.ID == id && s.CourseworkID == courseworkID })

	if i < 0 {
		return nil
	}

	return &subs[i]
}

func (f *Fake) assign(courseID, courseworkID string) {
	if f.Submissions == nil {
		f.Submissions = map[string][]Submission{}
	}

	for _, s := range f.Students[courseID] {
		f.Submissions[courseID] = append(f.Submissions[courseID], Submission{
			ID:           courseworkID + "-" + s.UserID,
			CourseID:     courseID,
			CourseworkID: courseworkID,
			UserID:       s.UserID,
			State:        SubmissionNew,
		})
	}
}
