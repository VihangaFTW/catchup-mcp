package cache

import (
	"context"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

func (c *Classroom) ListDrafts(ctx context.Context, courseID string) ([]classroom.Post, error) {
	posts, err := cached(ctx, c.cache, "drafts.list|"+courseID, func() ([]classroom.Post, error) {
		return c.next.ListDrafts(ctx, courseID)
	})

	return clonePosts(posts), err
}

func (c *Classroom) GetMaterial(ctx context.Context, courseID, id string) (classroom.Post, error) {
	post, err := cached(ctx, c.cache, "materials.get|"+courseID+"|"+id, func() (classroom.Post, error) {
		return c.next.GetMaterial(ctx, courseID, id)
	})

	return post.Clone(), err
}

func (c *Classroom) GetAnnouncement(ctx context.Context, courseID, id string) (classroom.Post, error) {
	post, err := cached(ctx, c.cache, "announcements.get|"+courseID+"|"+id, func() (classroom.Post, error) {
		return c.next.GetAnnouncement(ctx, courseID, id)
	})

	return post.Clone(), err
}

func (c *Classroom) GetSubmission(ctx context.Context, courseID, courseworkID, id string) (classroom.Submission, error) {
	return c.next.GetSubmission(ctx, courseID, courseworkID, id)
}

func (c *Classroom) ListRubrics(ctx context.Context, courseID, courseworkID string) ([]classroom.Rubric, error) {
	rubrics, err := cached(ctx, c.cache, "rubrics.list|"+courseID+"|"+courseworkID, func() ([]classroom.Rubric, error) {
		return c.next.ListRubrics(ctx, courseID, courseworkID)
	})

	if rubrics == nil {
		return nil, err
	}

	cloned := make([]classroom.Rubric, len(rubrics))

	for i, r := range rubrics {
		cloned[i] = r.Clone()
	}

	return cloned, err
}

func (c *Classroom) UpdateTopic(ctx context.Context, courseID, id, name string) (classroom.Topic, error) {
	updated, err := c.next.UpdateTopic(ctx, courseID, id, name)
	c.clearAfter(err)

	if err == nil {
		c.recordTopicWrite(courseID, updated, false)
	}

	return updated, err
}

func (c *Classroom) UpdateAnnouncement(ctx context.Context, courseID, id string, change classroom.AnnouncementChange) (classroom.Post, error) {
	updated, err := c.next.UpdateAnnouncement(ctx, courseID, id, change)
	c.clearAfter(err)
	return updated, err
}

func (c *Classroom) CreateMaterial(ctx context.Context, m classroom.NewMaterial) (classroom.Post, error) {
	created, err := c.next.CreateMaterial(ctx, m)
	c.clearAfter(err)
	return created, err
}

func (c *Classroom) UpdateMaterial(ctx context.Context, courseID, id string, change classroom.MaterialChange) (classroom.Post, error) {
	updated, err := c.next.UpdateMaterial(ctx, courseID, id, change)
	c.clearAfter(err)
	return updated, err
}

func (c *Classroom) DeleteMaterial(ctx context.Context, courseID, id string) error {
	err := c.next.DeleteMaterial(ctx, courseID, id)
	c.clearAfter(err)
	return err
}

func (c *Classroom) UpdateRubric(ctx context.Context, courseID, courseworkID, id string, criteria []classroom.Criterion) (classroom.Rubric, error) {
	updated, err := c.next.UpdateRubric(ctx, courseID, courseworkID, id, criteria)
	c.clearAfter(err)
	return updated, err
}

func (c *Classroom) DeleteRubric(ctx context.Context, courseID, courseworkID, id string) error {
	err := c.next.DeleteRubric(ctx, courseID, courseworkID, id)
	c.clearAfter(err)
	return err
}

func (c *Classroom) GradeSubmission(ctx context.Context, courseID, courseworkID, id string, change classroom.GradeChange) (classroom.Submission, error) {
	updated, err := c.next.GradeSubmission(ctx, courseID, courseworkID, id, change)
	c.clearAfter(err)
	return updated, err
}

func (c *Classroom) ReturnSubmission(ctx context.Context, courseID, courseworkID, id string) error {
	err := c.next.ReturnSubmission(ctx, courseID, courseworkID, id)
	c.clearAfter(err)
	return err
}
