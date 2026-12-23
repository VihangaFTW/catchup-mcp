package cache

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type TTL struct {
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]entry
	epoch   int
}

type entry struct {
	value   any
	expires time.Time
}

func New(ttl time.Duration, now func() time.Time) *TTL {
	return &TTL{ttl: ttl, now: now, entries: map[string]entry{}}
}

func (c *TTL) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	slog.Debug("cache cleared", "entries", len(c.entries))

	clear(c.entries)
	c.epoch++
}

func cached[T any](ctx context.Context, c *TTL, key string, fetch func() (T, error)) (T, error) {
	c.mu.Lock()
	e, ok := c.entries[key]
	epoch := c.epoch
	c.mu.Unlock()

	if ok && c.now().Before(e.expires) {
		slog.DebugContext(ctx, "cache hit", "key", key)
		return e.value.(T), nil
	}

	slog.DebugContext(ctx, "cache miss", "key", key)

	v, err := fetch()

	if err != nil {
		return v, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.epoch != epoch {
		slog.DebugContext(ctx, "cache was cleared during the fetch, so the result is not kept", "key", key)
		return v, nil
	}

	now := c.now()

	for k, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, k)
		}
	}

	c.entries[key] = entry{value: v, expires: now.Add(c.ttl)}

	return v, nil
}

type Classroom struct {
	next  classroom.Classroom
	cache *TTL

	mu          sync.Mutex
	topicWrites map[string][]topicWrite
}

type topicWrite struct {
	topic   classroom.Topic
	deleted bool
	expires time.Time
}

var _ classroom.Classroom = (*Classroom)(nil)

func NewClassroom(next classroom.Classroom, cache *TTL) *Classroom {
	return &Classroom{next: next, cache: cache, topicWrites: map[string][]topicWrite{}}
}

func (c *Classroom) ListCourses(ctx context.Context, role classroom.CourseRole, states []classroom.CourseState) ([]classroom.Course, error) {
	key := fmt.Sprintf("courses.list|%s|%v", role, states)

	courses, err := cached(ctx, c.cache, key, func() ([]classroom.Course, error) {
		return c.next.ListCourses(ctx, role, states)
	})

	return slices.Clone(courses), err
}

func (c *Classroom) ListTopics(ctx context.Context, courseID string) ([]classroom.Topic, error) {
	topics, err := cached(ctx, c.cache, "topics.list|"+courseID, func() ([]classroom.Topic, error) {
		return c.next.ListTopics(ctx, courseID)
	})

	if err != nil {
		return nil, err
	}

	return c.applyTopicWrites(courseID, slices.Clone(topics)), nil
}

func (c *Classroom) applyTopicWrites(courseID string, topics []classroom.Topic) []classroom.Topic {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.cache.now()

	for _, w := range c.topicWrites[courseID] {
		if !now.Before(w.expires) {
			continue
		}

		i := slices.IndexFunc(topics, func(t classroom.Topic) bool { return t.ID == w.topic.ID })

		switch {
		case w.deleted && i >= 0:
			topics = slices.Delete(topics, i, i+1)
		case !w.deleted && i >= 0:
			topics[i] = w.topic
		case !w.deleted:
			topics = append(topics, w.topic)
		}
	}

	return topics
}

func (c *Classroom) recordTopicWrite(courseID string, topic classroom.Topic, deleted bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.cache.now()

	kept := slices.DeleteFunc(c.topicWrites[courseID], func(w topicWrite) bool {
		return !now.Before(w.expires) || w.topic.ID == topic.ID
	})

	c.topicWrites[courseID] = append(kept, topicWrite{topic: topic, deleted: deleted, expires: now.Add(c.cache.ttl)})
}

func (c *Classroom) ListCoursework(ctx context.Context, courseID string) ([]classroom.Coursework, error) {
	work, err := cached(ctx, c.cache, "coursework.list|"+courseID, func() ([]classroom.Coursework, error) {
		return c.next.ListCoursework(ctx, courseID)
	})

	if work == nil {
		return nil, err
	}

	cloned := make([]classroom.Coursework, len(work))

	for i, cw := range work {
		cloned[i] = cw.Clone()
	}

	return cloned, err
}

func (c *Classroom) GetCoursework(ctx context.Context, courseID, id string) (classroom.Coursework, error) {
	cw, err := cached(ctx, c.cache, "coursework.get|"+courseID+"|"+id, func() (classroom.Coursework, error) {
		return c.next.GetCoursework(ctx, courseID, id)
	})

	return cw.Clone(), err
}

func (c *Classroom) ListMaterials(ctx context.Context, courseID string) ([]classroom.Post, error) {
	posts, err := cached(ctx, c.cache, "materials.list|"+courseID, func() ([]classroom.Post, error) {
		return c.next.ListMaterials(ctx, courseID)
	})

	return clonePosts(posts), err
}

func (c *Classroom) ListAnnouncements(ctx context.Context, courseID string) ([]classroom.Post, error) {
	posts, err := cached(ctx, c.cache, "announcements.list|"+courseID, func() ([]classroom.Post, error) {
		return c.next.ListAnnouncements(ctx, courseID)
	})

	return clonePosts(posts), err
}

func (c *Classroom) ListSubmissions(ctx context.Context, courseID, courseworkID string) ([]classroom.Submission, error) {
	subs, err := cached(ctx, c.cache, "submissions.list|"+courseID+"|"+courseworkID, func() ([]classroom.Submission, error) {
		return c.next.ListSubmissions(ctx, courseID, courseworkID)
	})

	if subs == nil {
		return nil, err
	}

	cloned := make([]classroom.Submission, len(subs))

	for i, s := range subs {
		cloned[i] = s.Clone()
	}

	return cloned, err
}

func (c *Classroom) ListStudents(ctx context.Context, courseID string) ([]classroom.Student, error) {
	students, err := cached(ctx, c.cache, "students.list|"+courseID, func() ([]classroom.Student, error) {
		return c.next.ListStudents(ctx, courseID)
	})

	return slices.Clone(students), err
}

func (c *Classroom) CreateCoursework(ctx context.Context, cw classroom.NewCoursework) (classroom.Coursework, error) {
	created, err := c.next.CreateCoursework(ctx, cw)
	c.clearAfter(err)
	return created, err
}

func (c *Classroom) UpdateCoursework(ctx context.Context, courseID, id string, change classroom.CourseworkChange) (classroom.Coursework, error) {
	updated, err := c.next.UpdateCoursework(ctx, courseID, id, change)
	c.clearAfter(err)
	return updated, err
}

func (c *Classroom) CreateTopic(ctx context.Context, courseID, name string) (classroom.Topic, error) {
	created, err := c.next.CreateTopic(ctx, courseID, name)
	c.clearAfter(err)

	if err == nil {
		c.recordTopicWrite(courseID, created, false)
	}

	return created, err
}

func (c *Classroom) CreateAnnouncement(ctx context.Context, a classroom.NewAnnouncement) (classroom.Post, error) {
	created, err := c.next.CreateAnnouncement(ctx, a)
	c.clearAfter(err)
	return created, err
}

func (c *Classroom) CreateRubric(ctx context.Context, courseID, courseworkID string, criteria []classroom.Criterion) (classroom.Rubric, error) {
	created, err := c.next.CreateRubric(ctx, courseID, courseworkID, criteria)
	c.clearAfter(err)
	return created, err
}

func (c *Classroom) DeleteCoursework(ctx context.Context, courseID, id string) error {
	err := c.next.DeleteCoursework(ctx, courseID, id)
	c.clearAfter(err)
	return err
}

func (c *Classroom) DeleteAnnouncement(ctx context.Context, courseID, id string) error {
	err := c.next.DeleteAnnouncement(ctx, courseID, id)
	c.clearAfter(err)
	return err
}

func (c *Classroom) DeleteTopic(ctx context.Context, courseID, id string) error {
	err := c.next.DeleteTopic(ctx, courseID, id)
	c.clearAfter(err)

	if err == nil {
		c.recordTopicWrite(courseID, classroom.Topic{ID: id}, true)
	}

	return err
}

func (c *Classroom) clearAfter(err error) {
	if err == nil {
		c.cache.Clear()
	}
}

func clonePosts(posts []classroom.Post) []classroom.Post {
	if posts == nil {
		return nil
	}

	cloned := make([]classroom.Post, len(posts))

	for i, p := range posts {
		cloned[i] = p.Clone()
	}

	return cloned
}
