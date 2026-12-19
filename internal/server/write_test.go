package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/VihangaFTW/catchup-mcp/internal/google"
)

func ptr[T any](v T) *T {
	return &v
}

func TestCreateCourseworkThenUpdate(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createCoursework(ctx, nil, CreateCourseworkArgs{
		Class: "physics a2", Title: "Forces worksheet", MaxPoints: 10, Due: "2026-12-05 17:00",
		Topic: "week 1", Links: []string{"https://example.com/forces"},
	})
	got := resultText(t, res, err)

	checkText(t, got, []string{
		"Created a draft Forces worksheet (id w",
		"Topic: Week 1 – Mechanics (id 5001)",
		"Due: 2026-12-05 17:00",
		"Points: 10",
		"link: \"https://example.com/forces\"",
		draftNote,
	}, nil)

	id := regexp.MustCompile(`\(id (w\d+)\)`).FindStringSubmatch(got)[1]

	res, _, err = tk.updateCoursework(ctx, nil, UpdateCourseworkArgs{Class: "physics a2", CourseworkID: id, Title: ptr("Forces worksheet 2"), Topic: "none", Publish: true})
	got = resultText(t, res, err)

	checkText(t, got, []string{"Updated Forces worksheet 2", "Topic: none"}, []string{draftNote})

	res, _, err = tk.listCoursework(ctx, nil, ListCourseworkArgs{Class: "physics a2"})
	checkText(t, resultText(t, res, err), []string{"Forces worksheet 2 (id " + id + ")"}, nil)
}

func TestUpdateCourseworkRefusesOtherCoursework(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))

	res, _, err := tk.updateCoursework(context.Background(), nil, UpdateCourseworkArgs{Class: "1001", CourseworkID: "7001", Publish: true})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result")
	}

	checkText(t, got, []string{"Google refused it", "only coursework that Catchup created"}, nil)
}

func TestCreateCourseworkRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		args CreateCourseworkArgs
		want string
	}{
		{"no title", CreateCourseworkArgs{Class: "1001"}, "needs a title"},
		{"unknown type", CreateCourseworkArgs{Class: "1001", Title: "x", WorkType: "essay"}, "not one Catchup knows"},
		{"one choice", CreateCourseworkArgs{Class: "1001", Title: "x", WorkType: "multiple choice", Choices: []string{"A"}}, "at least two choices"},
		{"choices on assignment", CreateCourseworkArgs{Class: "1001", Title: "x", Choices: []string{"A", "B"}}, "Only a multiple_choice_question takes choices"},
		{"bad link", CreateCourseworkArgs{Class: "1001", Title: "x", Links: []string{"example.com"}}, "not a web address"},
		{"range due", CreateCourseworkArgs{Class: "1001", Title: "x", Due: "next week"}, "not one day"},
		{"unknown topic", CreateCourseworkArgs{Class: "1001", Title: "x", Topic: "optics"}, "Use create_topic to add it"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tk := demoToolkit(classroom.DemoCenter(demoNow))

			res, _, err := tk.createCoursework(context.Background(), nil, tt.args)
			got := resultText(t, res, err)

			if !res.IsError {
				t.Errorf("want an error result, got:\n%s", got)
			}

			checkText(t, got, []string{tt.want}, nil)
		})
	}
}

func TestCreateCourseworkDefaultsDueTo2359(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))

	res, _, err := tk.createCoursework(context.Background(), nil, CreateCourseworkArgs{Class: "1003", Title: "Limits", Due: "today", Publish: true})
	got := resultText(t, res, err)

	checkText(t, got, []string{"Posted Limits (id w", "Due: 2026-12-01 23:59"}, []string{draftNote})
}

func TestCreateTopic(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createTopic(ctx, nil, CreateTopicArgs{Class: "physics as1", Name: "Week 4 – Energy"})
	checkText(t, resultText(t, res, err), []string{"Created the topic Week 4 – Energy (id t"}, nil)

	res, _, err = tk.createTopic(ctx, nil, CreateTopicArgs{Class: "physics as1", Name: "forces"})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a duplicate name")
	}

	checkText(t, got, []string{"already has the topic Forces (id 5005)"}, nil)
}

func TestCreateAnnouncement(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createAnnouncement(ctx, nil, CreateAnnouncementArgs{Class: "mathematics a2", Text: "Test on Friday.\nBring a calculator.", DriveFileIDs: []string{"demo-drive-1"}})
	checkText(t, resultText(t, res, err), []string{`Created a draft announcement "Test on Friday." (id p`, "Drive file id demo-drive-1", "Publish it in Classroom"}, nil)

	res, _, err = tk.createAnnouncement(ctx, nil, CreateAnnouncementArgs{Class: "mathematics a2", Text: "  "})
	resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for empty text")
	}
}

func TestCreateRubric(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createCoursework(ctx, nil, CreateCourseworkArgs{Class: "1001", Title: "Lab report"})
	id := regexp.MustCompile(`\(id (w\d+)\)`).FindStringSubmatch(resultText(t, res, err))[1]

	criteria := []RubricCriterionArg{{
		Title: "Method",
		Levels: []RubricLevelArg{
			{Title: "Clear", Points: ptr(4.0), Description: "Every step is shown"},
			{Title: "Unclear", Points: ptr(1.0)},
		},
	}}

	res, _, err = tk.createRubric(ctx, nil, CreateRubricArgs{Class: "1001", CourseworkID: id, Criteria: criteria})
	checkText(t, resultText(t, res, err), []string{"Added a rubric (id r", "with 1 criteria", "  - Clear, 4 points: Every step is shown"}, nil)

	res, _, err = tk.createRubric(ctx, nil, CreateRubricArgs{Class: "1001", CourseworkID: "7001", Criteria: criteria})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for coursework that Catchup did not create")
	}

	checkText(t, got, []string{"Workspace for Education Plus"}, nil)
}

func TestCheckCriteria(t *testing.T) {
	tests := []struct {
		name     string
		criteria []RubricCriterionArg
		want     string
	}{
		{"none", nil, "at least one criterion"},
		{"no title", []RubricCriterionArg{{Levels: []RubricLevelArg{{Title: "A"}}}}, "Criterion 1 needs a title"},
		{"no levels", []RubricCriterionArg{{Title: "A"}}, "at least one level"},
		{"level without points or title", []RubricCriterionArg{{Title: "A", Levels: []RubricLevelArg{{Description: "x"}}}}, "needs a title, because it has no points"},
		{"mixed points", []RubricCriterionArg{{Title: "A", Levels: []RubricLevelArg{{Title: "x", Points: ptr(1.0)}, {Title: "y"}}}}, "every level of the rubric, or to none"},
		{"same points", []RubricCriterionArg{{Title: "A", Levels: []RubricLevelArg{{Title: "x", Points: ptr(2.0)}, {Title: "y", Points: ptr(2.0)}}}}, "needs different points"},
		{"good", []RubricCriterionArg{{Title: "A", Levels: []RubricLevelArg{{Title: "x"}, {Title: "y"}}}}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, msg := checkCriteria(tt.criteria)

			if tt.want == "" && msg != "" || tt.want != "" && !regexp.MustCompile(regexp.QuoteMeta(tt.want)).MatchString(msg) {
				t.Errorf("got %q, want it to contain %q", msg, tt.want)
			}
		})
	}
}

func TestWriteFailureNamesTheCause(t *testing.T) {
	tests := []struct {
		message string
		want    string
		notWant string
	}{
		{"@ProjectPermissionDenied The Developer Console project is not permitted to make this request.", clientMadeNote, licenseNote},
		{"@UserIneligibleToModifyRubrics The eligibility criteria to modify rubrics for this course are not fulfilled.", licenseNote, clientMadeNote},
		{"The caller does not have permission", clientMadeNote, ""},
	}

	for _, tt := range tests {
		gc := googleError(t, 403, tt.message)

		res, _, err := writeFailure(context.Background(), "create the rubric", gc, clientMadeNote+" "+licenseNote)
		got := resultText(t, res, err)

		var notWant []string
		if tt.notWant != "" {
			notWant = []string{tt.notWant}
		}

		checkText(t, got, []string{tt.want, "Google said: " + tt.message}, notWant)
	}
}

func googleError(t *testing.T, status int, message string) error {
	t.Helper()

	body, err := json.Marshal(map[string]any{"error": map[string]any{"code": status, "message": message, "status": "PERMISSION_DENIED"}})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)

	return google.NewAPIError(&http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), Request: req})
}
