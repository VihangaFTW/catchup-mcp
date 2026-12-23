package google

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type sentRequest struct {
	method string
	path   string
	mask   string
	body   string
}

func recordingClassroom(t *testing.T, response string) (*Classroom, *sentRequest) {
	t.Helper()

	sent := &sentRequest{}

	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*sent = sentRequest{method: r.Method, path: r.URL.Path, mask: r.URL.Query().Get("updateMask"), body: string(b)}
		w.Write([]byte(response))
	})

	return gc, sent
}

func TestTeacherWritesSendExactRequests(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name string
		call func(gc *Classroom) error
		want sentRequest
	}{
		{"publish announcement", func(gc *Classroom) error {
			_, err := gc.UpdateAnnouncement(ctx, "c1", "a1", classroom.AnnouncementChange{Publish: true})
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/announcements/a1", "state", `{"state":"PUBLISHED"}`}},
		{"announcement text", func(gc *Classroom) error {
			_, err := gc.UpdateAnnouncement(ctx, "c1", "a1", classroom.AnnouncementChange{Text: new("Hi")})
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/announcements/a1", "text", `{"text":"Hi"}`}},
		{"create material", func(gc *Classroom) error {
			_, err := gc.CreateMaterial(ctx, classroom.NewMaterial{CourseID: "c1", Title: "Notes", TopicID: "t1", Links: []string{"https://example.com"}})
			return err
		}, sentRequest{"POST", "/v1/courses/c1/courseWorkMaterials", "", `{"title":"Notes","state":"DRAFT","topicId":"t1","materials":[{"link":{"url":"https://example.com"}}]}`}},
		{"update material", func(gc *Classroom) error {
			_, err := gc.UpdateMaterial(ctx, "c1", "m1", classroom.MaterialChange{Title: new("New"), TopicID: new(""), Publish: true})
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/courseWorkMaterials/m1", "title,topicId,state", `{"title":"New","state":"PUBLISHED","topicId":""}`}},
		{"delete material", func(gc *Classroom) error {
			return gc.DeleteMaterial(ctx, "c1", "m1")
		}, sentRequest{"DELETE", "/v1/courses/c1/courseWorkMaterials/m1", "", ""}},
		{"rename topic", func(gc *Classroom) error {
			_, err := gc.UpdateTopic(ctx, "c1", "t1", "Waves")
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/topics/t1", "name", `{"name":"Waves"}`}},
		{"draft grade of zero", func(gc *Classroom) error {
			_, err := gc.GradeSubmission(ctx, "c1", "w1", "s1", classroom.GradeChange{Draft: new(0.0)})
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/courseWork/w1/studentSubmissions/s1", "draftGrade", `{"draftGrade":0}`}},
		{"assigned grade", func(gc *Classroom) error {
			_, err := gc.GradeSubmission(ctx, "c1", "w1", "s1", classroom.GradeChange{Assigned: new(9.5)})
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/courseWork/w1/studentSubmissions/s1", "assignedGrade", `{"assignedGrade":9.5}`}},
		{"return", func(gc *Classroom) error {
			return gc.ReturnSubmission(ctx, "c1", "w1", "s1")
		}, sentRequest{"POST", "/v1/courses/c1/courseWork/w1/studentSubmissions/s1:return", "", `{}`}},
		{"update rubric", func(gc *Classroom) error {
			_, err := gc.UpdateRubric(ctx, "c1", "w1", "r1", []classroom.Criterion{{ID: "k1", Title: "Method", Levels: []classroom.Level{{ID: "l1", Title: "Good"}, {Title: "Bad"}}}})
			return err
		}, sentRequest{"PATCH", "/v1/courses/c1/courseWork/w1/rubrics/r1", "criteria", `{"criteria":[{"id":"k1","title":"Method","levels":[{"id":"l1","title":"Good"},{"title":"Bad"}]}]}`}},
		{"delete rubric", func(gc *Classroom) error {
			return gc.DeleteRubric(ctx, "c1", "w1", "r1")
		}, sentRequest{"DELETE", "/v1/courses/c1/courseWork/w1/rubrics/r1", "", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gc, sent := recordingClassroom(t, `{}`)

			if err := tt.call(gc); err != nil {
				t.Fatal(err)
			}

			if *sent != tt.want {
				t.Errorf("sent %+v\nwant %+v", *sent, tt.want)
			}
		})
	}
}

func TestListDraftsAsksForDraftsOfEveryKind(t *testing.T) {
	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		switch {
		case r.URL.Path == "/v1/courses/c1/courseWork" && q.Get("courseWorkStates") == "DRAFT":
			w.Write([]byte(`{"courseWork":[{"id":"w1","title":"Quiz","state":"DRAFT"}]}`))
		case r.URL.Path == "/v1/courses/c1/courseWorkMaterials" && q.Get("courseWorkMaterialStates") == "DRAFT":
			w.Write([]byte(`{"courseWorkMaterial":[{"id":"m1","title":"Notes","state":"DRAFT","scheduledTime":"2026-12-30T09:00:00Z"}]}`))
		case r.URL.Path == "/v1/courses/c1/announcements" && q.Get("announcementStates") == "DRAFT":
			w.Write([]byte(`{"announcements":[{"id":"a1","text":"Hi","state":"DRAFT"}]}`))
		default:
			http.NotFound(w, r)
		}
	})

	drafts, err := gc.ListDrafts(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}

	if len(drafts) != 3 {
		t.Fatalf("got %+v, want 3 drafts", drafts)
	}

	for i, kind := range []classroom.PostKind{classroom.PostCoursework, classroom.PostMaterial, classroom.PostAnnouncement} {
		if drafts[i].Kind != kind || drafts[i].State != classroom.WorkDraft {
			t.Errorf("draft %d = %+v, want a draft %s", i, drafts[i], kind)
		}
	}
}

func TestSubmissionDecodesGradesAndAttachments(t *testing.T) {
	var sj submissionJSON

	err := json.Unmarshal([]byte(`{"id":"s1","state":"TURNED_IN","draftGrade":0,"alternateLink":"https://classroom.google.com/s1",
		"assignmentSubmission":{"attachments":[
			{"driveFile":{"id":"d1","title":"Lab.pdf","alternateLink":"https://drive.google.com/d1"}},
			{"youTubeVideo":{"title":"Demo","alternateLink":"https://youtube.com/x"}},
			{"link":{"url":"https://example.com"}}]}}`), &sj)
	if err != nil {
		t.Fatal(err)
	}

	s := sj.submission()

	if s.DraftGrade == nil || *s.DraftGrade != 0 || s.AssignedGrade != nil {
		t.Errorf("grades = %v, %v, want a draft grade of 0 and no assigned grade", s.DraftGrade, s.AssignedGrade)
	}

	if len(s.Resources) != 3 || s.Resources[0].DriveFileID != "d1" || s.Resources[1].Kind != classroom.ResourceYouTube {
		t.Errorf("resources = %+v", s.Resources)
	}

	if err := json.Unmarshal([]byte(`{"shortAnswerSubmission":{"answer":"Scattering"}}`), &sj); err != nil {
		t.Fatal(err)
	}

	if got := sj.submission().Answer; got != "Scattering" {
		t.Errorf("answer = %q", got)
	}
}

func TestInternalErrorMatches(t *testing.T) {
	gc := testClassroom(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"code":500,"message":"Internal error","status":"INTERNAL"}}`))
	})

	if err := gc.DeleteRubric(context.Background(), "c1", "w1", "r1"); !errors.Is(err, classroom.ErrInternal) {
		t.Errorf("got %v, want an error that matches classroom.ErrInternal", err)
	}
}
