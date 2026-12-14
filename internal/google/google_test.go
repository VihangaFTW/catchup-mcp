package google

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

func testClassroom(t *testing.T, handler http.HandlerFunc) *Classroom {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	gc := NewClassroom(func(context.Context) (*http.Client, error) { return srv.Client(), nil }, nil)
	gc.baseURL = srv.URL

	return gc
}

func TestListCourseworkFollowsPagesAndDecodes(t *testing.T) {
	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/courses/c1/courseWork" {
			http.NotFound(w, r)
			return
		}

		if r.URL.Query().Get("pageToken") == "" {
			w.Write([]byte(`{"courseWork":[{"courseId":"c1","id":"w1","title":"Worksheet","state":"PUBLISHED","workType":"ASSIGNMENT","maxPoints":20,
				"creationTime":"2026-11-01T08:00:00.123Z","dueDate":{"year":2026,"month":11,"day":5},"dueTime":{"hours":17,"minutes":59},
				"materials":[{"driveFile":{"driveFile":{"id":"d1","title":"Sheet.pdf","alternateLink":"https://drive/d1"}}},{"link":{"url":"https://x","title":"X"}},{"unknown":{}}]}],
				"nextPageToken":"p2"}`))
			return
		}

		w.Write([]byte(`{"courseWork":[{"courseId":"c1","id":"w2","title":"Quiz","workType":"MULTIPLE_CHOICE_QUESTION","multipleChoiceQuestion":{"choices":["A","B"]}}]}`))
	})

	work, err := gc.ListCoursework(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}

	if len(work) != 2 {
		t.Fatalf("got %d items, want 2", len(work))
	}

	w := work[0]

	if want := time.Date(2026, 11, 5, 17, 59, 0, 0, time.UTC); !w.Due.Equal(want) {
		t.Errorf("due = %s, want %s", w.Due, want)
	}

	if len(w.Resources) != 2 || w.Resources[0].DriveFileID != "d1" || w.Resources[1].Kind != classroom.ResourceLink {
		t.Errorf("resources = %+v", w.Resources)
	}

	if !work[1].Due.IsZero() || len(work[1].Choices) != 2 {
		t.Errorf("second item = %+v", work[1])
	}
}

func TestListMaterialsAnnouncementsStudentsAndSubmissions(t *testing.T) {
	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/courses/c1/courseWorkMaterials":
			w.Write([]byte(`{"courseWorkMaterial":[{"id":"m1","title":"Notes","topicId":"t1","materials":[{"youtubeVideo":{"title":"V","alternateLink":"https://yt"}}]}]}`))
		case "/v1/courses/c1/announcements":
			w.Write([]byte(`{"announcements":[{"id":"a1","text":"No class","scheduledTime":"2026-11-02T03:00:00Z"}]}`))
		case "/v1/courses/c1/students":
			w.Write([]byte(`{"students":[{"userId":"u1","profile":{"name":{"fullName":"Amina Rahman"}}}]}`))
		case "/v1/courses/c1/courseWork/w1/studentSubmissions":
			w.Write([]byte(`{"studentSubmissions":[{"id":"s1","courseWorkId":"w1","userId":"u1","state":"CREATED","late":true}]}`))
		default:
			http.NotFound(w, r)
		}
	})

	ctx := context.Background()

	materials, err := gc.ListMaterials(ctx, "c1")
	if err != nil || len(materials) != 1 || materials[0].Kind != classroom.PostMaterial || materials[0].Resources[0].Kind != classroom.ResourceYouTube {
		t.Errorf("ListMaterials = %+v, %v", materials, err)
	}

	announcements, err := gc.ListAnnouncements(ctx, "c1")
	if err != nil || len(announcements) != 1 || announcements[0].Description != "No class" || announcements[0].Posted().IsZero() {
		t.Errorf("ListAnnouncements = %+v, %v", announcements, err)
	}

	students, err := gc.ListStudents(ctx, "c1")
	if err != nil || len(students) != 1 || students[0].Name != "Amina Rahman" {
		t.Errorf("ListStudents = %+v, %v", students, err)
	}

	subs, err := gc.ListSubmissions(ctx, "c1", "w1")
	if err != nil || len(subs) != 1 || !subs[0].Outstanding() || !subs[0].Late {
		t.Errorf("ListSubmissions = %+v, %v", subs, err)
	}
}

func TestGetCourseworkNotFound(t *testing.T) {
	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND"}}`))
	})

	_, err := gc.GetCoursework(context.Background(), "c1", "missing")

	if !errors.Is(err, classroom.ErrNotFound) {
		t.Errorf("got %v, want an error that matches classroom.ErrNotFound", err)
	}

	if _, ok := errors.AsType[*APIError](err); !ok {
		t.Errorf("got %T, want *APIError", err)
	}
}
