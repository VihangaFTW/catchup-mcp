package google

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

func TestCreateCourseworkSendsDraftWithUTCDue(t *testing.T) {
	var got map[string]any

	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/courses/c1/courseWork" {
			http.NotFound(w, r)
			return
		}

		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)

		w.Write([]byte(`{"courseId":"c1","id":"w9","title":"Quiz","state":"DRAFT","workType":"MULTIPLE_CHOICE_QUESTION","dueDate":{"year":2026,"month":12,"day":24},"dueTime":{"hours":12,"minutes":59}}`))
	})

	loc, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}

	cw, err := gc.CreateCoursework(context.Background(), classroom.NewCoursework{
		CourseID: "c1", Title: "Quiz", WorkType: classroom.WorkMultipleChoice, Choices: []string{"A", "B"},
		Due:   time.Date(2026, 12, 24, 23, 59, 0, 0, loc),
		Links: []string{"https://example.com"}, DriveFileIDs: []string{"d1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if cw.ID != "w9" || cw.State != classroom.WorkDraft {
		t.Errorf("got %+v", cw)
	}

	if got["state"] != "DRAFT" || got["workType"] != "MULTIPLE_CHOICE_QUESTION" {
		t.Errorf("state and type = %v, %v", got["state"], got["workType"])
	}

	if d := got["dueDate"].(map[string]any); d["day"] != float64(24) {
		t.Errorf("dueDate = %v, want day 24 in UTC", d)
	}

	if tm := got["dueTime"].(map[string]any); tm["hours"] != float64(12) || tm["minutes"] != float64(59) {
		t.Errorf("dueTime = %v, want 12:59 UTC", tm)
	}

	if _, ok := got["maxPoints"]; ok {
		t.Error("an ungraded request sent maxPoints")
	}

	materials := got["materials"].([]any)

	if len(materials) != 2 {
		t.Fatalf("materials = %v", materials)
	}

	drive := materials[1].(map[string]any)["driveFile"].(map[string]any)

	if drive["shareMode"] != "VIEW" || drive["driveFile"].(map[string]any)["id"] != "d1" {
		t.Errorf("drive material = %v", drive)
	}
}

func TestUpdateCourseworkSendsMask(t *testing.T) {
	var mask string
	var got map[string]any

	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			http.NotFound(w, r)
			return
		}

		mask = r.URL.Query().Get("updateMask")
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)

		w.Write([]byte(`{"courseId":"c1","id":"w1","title":"New","state":"PUBLISHED","maxPoints":0}`))
	})

	title := "New"
	zero := 0.0
	none := ""

	_, err := gc.UpdateCoursework(context.Background(), "c1", "w1", classroom.CourseworkChange{Title: &title, MaxPoints: &zero, TopicID: &none, Publish: true})
	if err != nil {
		t.Fatal(err)
	}

	if mask != "title,maxPoints,topicId,state" {
		t.Errorf("updateMask = %q", mask)
	}

	if got["maxPoints"] != float64(0) || got["topicId"] != "" || got["state"] != "PUBLISHED" {
		t.Errorf("body = %v", got)
	}

	if _, ok := got["description"]; ok {
		t.Error("an unchanged field was sent")
	}
}

func TestWriteErrorsMatchClassroomErrors(t *testing.T) {
	tests := []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusForbidden, `{"error":{"code":403,"message":"ProjectPermissionDenied","status":"PERMISSION_DENIED"}}`, classroom.ErrPermissionDenied},
		{http.StatusConflict, `{"error":{"code":409,"message":"Requested entity already exists","status":"ALREADY_EXISTS"}}`, classroom.ErrAlreadyExists},
		{http.StatusBadRequest, `{"error":{"code":400,"message":"Invalid due date","status":"INVALID_ARGUMENT"}}`, classroom.ErrInvalidArgument},
		{http.StatusBadRequest, `{"error":{"code":400,"message":"Precondition check failed.","status":"FAILED_PRECONDITION"}}`, classroom.ErrFailedPrecondition},
	}

	for _, tt := range tests {
		gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tt.status)
			w.Write([]byte(tt.body))
		})

		_, err := gc.CreateTopic(context.Background(), "c1", "Forces")

		if !errors.Is(err, tt.want) {
			t.Errorf("http %d: got %v, want %v", tt.status, err, tt.want)
		}
	}

	scope := &APIError{status: http.StatusForbidden, reason: reasonScopeInsufficient}

	if errors.Is(scope, classroom.ErrPermissionDenied) {
		t.Error("a scope error must not count as a permission error")
	}
}

func TestCreateRubricSendsLevels(t *testing.T) {
	var got rubricJSON

	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/courses/c1/courseWork/w1/rubrics" {
			http.NotFound(w, r)
			return
		}

		json.NewDecoder(r.Body).Decode(&got)

		got.ID = "r1"
		json.NewEncoder(w).Encode(got)
	})

	four := 4.0

	r, err := gc.CreateRubric(context.Background(), "c1", "w1", []classroom.Criterion{{
		Title:  "Working",
		Levels: []classroom.Level{{Title: "Full", Points: &four}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	if r.ID != "r1" || len(got.Criteria) != 1 || *got.Criteria[0].Levels[0].Points != 4 {
		t.Errorf("sent %+v, got %+v", got, r)
	}
}

func TestDeleteSendsDelete(t *testing.T) {
	var got []string

	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Write([]byte(`{}`))
	})

	ctx := context.Background()

	if err := gc.DeleteCoursework(ctx, "c1", "w1"); err != nil {
		t.Fatal(err)
	}

	if err := gc.DeleteAnnouncement(ctx, "c1", "a1"); err != nil {
		t.Fatal(err)
	}

	if err := gc.DeleteTopic(ctx, "c1", "t1"); err != nil {
		t.Fatal(err)
	}

	want := []string{"DELETE /v1/courses/c1/courseWork/w1", "DELETE /v1/courses/c1/announcements/a1", "DELETE /v1/courses/c1/topics/t1"}

	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("requests = %v, want %v", got, want)
		}
	}
}
