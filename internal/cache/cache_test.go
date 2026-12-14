package cache

import (
	"context"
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
