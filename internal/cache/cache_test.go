package cache

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type countingClassroom struct {
	*classroom.Fake
	topicCalls int
}

func (c *countingClassroom) ListTopics(ctx context.Context, courseID string) ([]classroom.Topic, error) {
	c.topicCalls++
	return c.Fake.ListTopics(ctx, courseID)
}

func TestClassroomCachesAndExpires(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	next := &countingClassroom{Fake: &classroom.Fake{Topics: map[string][]classroom.Topic{"1": {{ID: "t", Name: "Waves"}}}}}
	ttl := New(5*time.Minute, clock)
	c := NewClassroom(next, ttl)
	ctx := context.Background()

	for range 3 {
		if _, err := c.ListTopics(ctx, "1"); err != nil {
			t.Fatal(err)
		}
	}

	if next.topicCalls != 1 {
		t.Fatalf("got %d calls within the TTL, want 1", next.topicCalls)
	}

	now = now.Add(5 * time.Minute)

	if _, err := c.ListTopics(ctx, "1"); err != nil {
		t.Fatal(err)
	}

	if next.topicCalls != 2 {
		t.Fatalf("got %d calls after the TTL, want 2", next.topicCalls)
	}

	ttl.Clear()

	if _, err := c.ListTopics(ctx, "1"); err != nil {
		t.Fatal(err)
	}

	if next.topicCalls != 3 {
		t.Fatalf("got %d calls after Clear, want 3", next.topicCalls)
	}
}

func TestClassroomReturnsCopies(t *testing.T) {
	fake := classroom.DemoCenter(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	c := NewClassroom(fake, New(time.Minute, time.Now))
	ctx := context.Background()

	first, err := c.ListCoursework(ctx, "1001")
	if err != nil {
		t.Fatal(err)
	}

	first[0].Title = "changed"
	first[0].Resources[0].Title = "changed"

	second, err := c.ListCoursework(ctx, "1001")
	if err != nil {
		t.Fatal(err)
	}

	if second[0].Title == "changed" || second[0].Resources[0].Title == "changed" {
		t.Error("a change to a returned value reached the cache")
	}
}

type laggingClassroom struct {
	*classroom.Fake
	listed []classroom.Topic
}

func (c *laggingClassroom) ListTopics(ctx context.Context, courseID string) ([]classroom.Topic, error) {
	return c.listed, nil
}

func TestClassroomListsOwnTopicWritesBeforeGoogle(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	waves := classroom.Topic{ID: "t1", Name: "Waves"}
	next := &laggingClassroom{
		Fake: &classroom.Fake{
			Courses: map[classroom.CourseRole][]classroom.Course{classroom.RoleTeacher: {{ID: "1", Name: "Physics"}}},
			Topics:  map[string][]classroom.Topic{"1": {waves}},
		},
		listed: []classroom.Topic{waves},
	}
	c := NewClassroom(next, New(5*time.Minute, clock))
	ctx := context.Background()

	created, err := c.CreateTopic(ctx, "1", "Forces")
	if err != nil {
		t.Fatal(err)
	}

	topics, err := c.ListTopics(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(topics, created) {
		t.Fatalf("got %v, want the created topic %v while Google lags", topics, created)
	}

	if err := c.DeleteTopic(ctx, "1", waves.ID); err != nil {
		t.Fatal(err)
	}

	topics, err = c.ListTopics(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}

	if slices.Contains(topics, waves) {
		t.Fatalf("got %v, want no deleted topic %v while Google lags", topics, waves)
	}

	next.listed = []classroom.Topic{waves, created}
	now = now.Add(5 * time.Minute)

	topics, err = c.ListTopics(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}

	if len(topics) != 2 {
		t.Fatalf("got %v after the TTL, want Google's list as it is", topics)
	}
}

func TestClassroomListsRenamedTopicBeforeGoogle(t *testing.T) {
	waves := classroom.Topic{ID: "t1", Name: "Waves"}
	next := &laggingClassroom{
		Fake:   &classroom.Fake{Topics: map[string][]classroom.Topic{"1": {waves}}},
		listed: []classroom.Topic{waves},
	}
	c := NewClassroom(next, New(5*time.Minute, time.Now))
	ctx := context.Background()

	if _, err := c.UpdateTopic(ctx, "1", "t1", "Optics"); err != nil {
		t.Fatal(err)
	}

	topics, err := c.ListTopics(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}

	if len(topics) != 1 || topics[0].Name != "Optics" {
		t.Errorf("got %v, want the new name while Google lags", topics)
	}
}
