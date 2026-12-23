package server

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/cache"
	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newItemID(t *testing.T, text string) string {
	t.Helper()

	m := regexp.MustCompile(`\(id ([a-z]\d+)\)`).FindStringSubmatch(text)

	if m == nil {
		t.Fatalf("no new id in:\n%s", text)
	}

	return m[1]
}

func TestListPosts(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.listPosts(ctx, nil, ListPostsArgs{Class: "physics a2"})
	got := resultText(t, res, err)

	checkText(t, got, []string{
		"Physics, Batch A2 (id 1001) has 9 published posts, newest first",
		`- announcement "No class on Thursday. Finish the circuit lab report at home." (id 9001): posted 2026-11-29`,
		`- material "Moments cheatsheet" (id 8001): posted 2026-11-13, topic Week 1 – Mechanics, attachments: 1`,
		`- coursework "Circuit lab report" (id 7003)`,
	}, []string{"magnetism"})

	if strings.Index(got, "Past paper bundle") > strings.Index(got, "Formula sheet") {
		t.Errorf("want the newest post first, got:\n%s", got)
	}

	res, _, err = tk.listPosts(ctx, nil, ListPostsArgs{Class: "physics a2", Kind: "materials"})
	checkText(t, resultText(t, res, err), []string{"3 published posts of the kind material"}, []string{"- announcement", "- coursework"})

	res, _, err = tk.listPosts(ctx, nil, ListPostsArgs{Class: "physics a2", Drafts: true})
	checkText(t, resultText(t, res, err), []string{"1 draft posts", `"Draft: magnetism quiz" (id 7006): draft created 2026-11-30`}, []string{"Circuit"})

	res, _, err = tk.listPosts(ctx, nil, ListPostsArgs{Class: "physics a2", Kind: "quiz"})
	checkText(t, resultText(t, res, err), []string{`The kind "quiz" is not one Catchup knows`}, nil)
}

func TestListPostsShowsScheduledDrafts(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)
	fake.Materials["1002"] = []classroom.Post{{
		Kind: classroom.PostMaterial, ID: "8201", CourseID: "1002", Title: "Forces notes",
		State: classroom.WorkDraft, Created: demoNow, Scheduled: demoNow.Add(48 * time.Hour),
	}}

	tk := demoToolkit(fake)

	res, _, err := tk.listPosts(context.Background(), nil, ListPostsArgs{Class: "1002", Drafts: true})
	checkText(t, resultText(t, res, err), []string{`"Forces notes" (id 8201): scheduled for 2026-12-03 09:00`}, nil)
}

func TestGetPost(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.getPost(ctx, nil, GetPostArgs{Class: "1001", Kind: "material", PostID: "8001"})
	checkText(t, resultText(t, res, err), []string{"State: published", "Topic: Week 1 – Mechanics (id 5001)", "Drive file id demo-drive-8001", "Scanned notes from the moments lesson.", driveNote}, nil)

	res, _, err = tk.getPost(ctx, nil, GetPostArgs{Class: "1001", Kind: "announcement", PostID: "9001"})
	checkText(t, resultText(t, res, err), []string{"No class on Thursday."}, []string{"Topic:"})

	res, _, err = tk.getPost(ctx, nil, GetPostArgs{Class: "1001", Kind: "coursework", PostID: "7001"})
	checkText(t, resultText(t, res, err), []string{"Projectile motion worksheet", "Points: 20"}, nil)

	res, _, err = tk.getPost(ctx, nil, GetPostArgs{Class: "1001", Kind: "announcement", PostID: "8001"})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a material id with the kind announcement")
	}

	checkText(t, got, []string{`has no announcement with id "8001"`, toolListPosts}, nil)
}

func TestPublishDraftAnnouncement(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createAnnouncement(ctx, nil, CreateAnnouncementArgs{Class: "1001", Text: "Test on Friday."})
	id := newItemID(t, resultText(t, res, err))

	res, _, err = tk.listPosts(ctx, nil, ListPostsArgs{Class: "1001", Kind: "announcement", Drafts: true})
	checkText(t, resultText(t, res, err), []string{id}, nil)

	res, _, err = tk.updateAnnouncement(ctx, nil, UpdateAnnouncementArgs{Class: "1001", AnnouncementID: id, Text: new("Test on Monday.")})
	checkText(t, resultText(t, res, err), []string{`Updated: announcement "Test on Monday."`, announcementDraftNote}, nil)

	res, _, err = tk.updateAnnouncement(ctx, nil, UpdateAnnouncementArgs{Class: "1001", AnnouncementID: id, Publish: true})
	checkText(t, resultText(t, res, err), []string{"Test on Monday."}, []string{announcementDraftNote})

	res, _, err = tk.listPosts(ctx, nil, ListPostsArgs{Class: "1001", Kind: "announcement"})
	checkText(t, resultText(t, res, err), []string{id}, nil)
}

func TestUpdateAnnouncementRefusals(t *testing.T) {
	tests := []struct {
		name string
		args UpdateAnnouncementArgs
		want string
	}{
		{"made in Classroom", UpdateAnnouncementArgs{Class: "1001", AnnouncementID: "9001", Publish: true}, "only announcements that Catchup created"},
		{"nothing to change", UpdateAnnouncementArgs{Class: "1001", AnnouncementID: "9001"}, "Nothing to change"},
		{"empty text", UpdateAnnouncementArgs{Class: "1001", AnnouncementID: "9001", Text: new(" ")}, "needs text"},
		{"no id", UpdateAnnouncementArgs{Class: "1001", Publish: true}, "Give the id"},
		{"unknown id", UpdateAnnouncementArgs{Class: "1001", AnnouncementID: "x", Publish: true}, `has no announcement with id "x"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tk := demoToolkit(classroom.DemoCenter(demoNow))

			res, _, err := tk.updateAnnouncement(context.Background(), nil, tt.args)
			got := resultText(t, res, err)

			if !res.IsError {
				t.Error("want an error result")
			}

			checkText(t, got, []string{tt.want}, nil)
		})
	}
}

func TestMaterialLifecycle(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createMaterial(ctx, nil, CreateMaterialArgs{Class: "1001", Title: "Forces notes", Topic: "week 1", Links: []string{"https://example.com/forces"}})
	got := resultText(t, res, err)
	id := newItemID(t, got)

	checkText(t, got, []string{`Created a draft: material "Forces notes"`, "Topic: Week 1 – Mechanics (id 5001)", "https://example.com/forces", materialDraftNote}, nil)

	res, _, err = tk.updateMaterial(ctx, nil, UpdateMaterialArgs{Class: "1001", MaterialID: id, Title: new("Forces notes 2"), Topic: "none", Publish: true})
	checkText(t, resultText(t, res, err), []string{`Updated: material "Forces notes 2"`, "Topic: none"}, []string{materialDraftNote})

	res, _, err = tk.listPosts(ctx, nil, ListPostsArgs{Class: "1001", Kind: "material"})
	checkText(t, resultText(t, res, err), []string{"Forces notes 2"}, nil)

	res, _, err = tk.deleteMaterial(ctx, nil, DeleteMaterialArgs{Class: "1001", MaterialID: id})
	checkText(t, resultText(t, res, err), []string{`Deleted material "Forces notes 2"`, deletedNote}, nil)

	res, _, err = tk.deleteMaterial(ctx, nil, DeleteMaterialArgs{Class: "1001", MaterialID: "8001"})
	got = resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for material that Catchup did not create")
	}

	checkText(t, got, []string{"only material that Catchup created"}, nil)
}

func TestUpdateTopic(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.updateTopic(ctx, nil, UpdateTopicArgs{Class: "physics as1", Topic: "forces", Name: "Week 2 – Forces"})
	checkText(t, resultText(t, res, err), []string{`Renamed the topic "Forces" to Week 2 – Forces (id 5005)`}, nil)

	res, _, err = tk.updateTopic(ctx, nil, UpdateTopicArgs{Class: "physics as1", Topic: "5004", Name: "KINEMATICS"})
	checkText(t, resultText(t, res, err), []string{"KINEMATICS (id 5004)"}, nil)

	res, _, err = tk.updateTopic(ctx, nil, UpdateTopicArgs{Class: "physics as1", Topic: "5004", Name: "week 2 – forces"})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a name that another topic has")
	}

	checkText(t, got, []string{"already has the topic Week 2 – Forces (id 5005)"}, nil)
}

func TestListStudents(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.listStudents(ctx, nil, ListStudentsArgs{Class: "physics a2"})
	got := resultText(t, res, err)

	checkText(t, got, []string{"Students in Physics, Batch A2 (id 1001): 4", "- Amina Rahman (student id s1)"}, nil)

	if !regexp.MustCompile(`(?s)Amina.*Nusrat.*Rafi.*Tahmid`).MatchString(got) {
		t.Errorf("want the students by name, got:\n%s", got)
	}
}

func TestListSubmissions(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)

	for i := range fake.Submissions["1001"] {
		s := &fake.Submissions["1001"][i]

		if s.ID == "7003-s1" {
			s.Late = true
			s.DraftGrade = new(41.5)
			s.Resources = []classroom.Resource{{Kind: classroom.ResourceDriveFile, Title: "Amina lab.pdf", DriveFileID: "demo-drive-amina"}}
		}
	}

	tk := demoToolkit(fake)
	ctx := context.Background()

	res, _, err := tk.listSubmissions(ctx, nil, ListSubmissionsArgs{Class: "1001", CourseworkID: "7003"})
	checkText(t, resultText(t, res, err), []string{
		"Turned in and not returned: 1. Returned: 0. Not turned in: 3.",
		"- Amina Rahman (student id s1): turned in, late, draft grade 41.5/50",
		"Drive file id demo-drive-amina",
		"- Nusrat Jahan (student id s3): not turned in, no grade",
		driveNote,
	}, nil)

	res, _, err = tk.listSubmissions(ctx, nil, ListSubmissionsArgs{Class: "1001", CourseworkID: "7004"})
	checkText(t, resultText(t, res, err), []string{"- Amina Rahman (student id s1): returned, grade 71/100"}, []string{"draft"})

	res, _, err = tk.listSubmissions(ctx, nil, ListSubmissionsArgs{Class: "1001", CourseworkID: "7006"})
	checkText(t, resultText(t, res, err), []string{"is a draft, so it has no student submissions yet", toolUpdateCoursework}, nil)
}

func TestGradeThenReturn(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	grade := func(points float64) string {
		res, _, err := tk.gradeSubmission(ctx, nil, GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina", Grade: points})
		return resultText(t, res, err)
	}

	give := func() string {
		res, _, err := tk.returnSubmission(ctx, nil, ReturnSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina"})
		return resultText(t, res, err)
	}

	checkText(t, grade(42), []string{"Saved the draft grade 42/50 for Amina Rahman (student id s1)", "Only teachers see a draft grade"}, []string{"above the maximum", "has not turned in"})
	checkText(t, give(), []string{"Returned the work of Amina Rahman", "with the grade 42/50"}, nil)
	checkText(t, give(), []string{"Nothing changed", "grade 42/50"}, nil)
	checkText(t, grade(55), []string{"above the maximum points", "still sees the grade 42/50"}, nil)
	checkText(t, give(), []string{"Gave the new grade 55/50"}, nil)
}

func TestGradeSubmissionRefusals(t *testing.T) {
	tests := []struct {
		name string
		args GradeSubmissionArgs
		want string
	}{
		{"made in Classroom", GradeSubmissionArgs{Class: "1001", CourseworkID: "7001", Student: "amina", Grade: 5}, "only the submissions of coursework that Catchup created"},
		{"ungraded", GradeSubmissionArgs{Class: "1001", CourseworkID: "7005", Student: "tahmid", Grade: 5}, "is ungraded"},
		{"negative", GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina", Grade: -1}, "cannot be negative"},
		{"unknown student", GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "zara", Grade: 5}, `No student in Physics, Batch A2 (id 1001) matches "zara"`},
		{"several students", GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "a", Grade: 5}, "Several students"},
		{"no student", GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Grade: 5}, "Give the student"},
		{"draft", GradeSubmissionArgs{Class: "1001", CourseworkID: "w-draft", Student: "amina", Grade: 5}, "is a draft"},
		{"empty class", GradeSubmissionArgs{Class: "1002", CourseworkID: "w-empty", Student: "amina", Grade: 5}, "has no students yet"},
		{"unknown coursework", GradeSubmissionArgs{Class: "1001", CourseworkID: "x", Student: "amina", Grade: 5}, `no coursework with id "x"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := classroom.DemoCenter(demoNow)
			fake.Coursework["1001"] = append(fake.Coursework["1001"], classroom.Coursework{ID: "w-draft", Title: "Quiz", State: classroom.WorkDraft, MaxPoints: 10})
			fake.Coursework["1002"] = []classroom.Coursework{{ID: "w-empty", Title: "Quiz", State: classroom.WorkPublished, MaxPoints: 10}}
			fake.Students["1002"] = nil

			tk := demoToolkit(fake)

			res, _, err := tk.gradeSubmission(context.Background(), nil, tt.args)
			got := resultText(t, res, err)

			if !res.IsError {
				t.Error("want an error result")
			}

			checkText(t, got, []string{tt.want}, nil)
		})
	}
}

func TestReturnRefusedKeepsGradeHidden(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)
	tk := demoToolkit(fake)
	ctx := context.Background()

	res, _, err := tk.gradeSubmission(ctx, nil, GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "nusrat", Grade: 30})
	checkText(t, resultText(t, res, err), []string{"has not turned in this work"}, nil)

	res, _, err = tk.returnSubmission(ctx, nil, ReturnSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "nusrat"})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result")
	}

	checkText(t, got, []string{"has not turned it in", "Nothing changed"}, nil)

	sub, err := fake.GetSubmission(ctx, "1001", "7003", "7003-s3")

	if err != nil || sub.AssignedGrade != nil {
		t.Errorf("got %+v, %v, want no grade that the student can see", sub, err)
	}
}

type failingGrades struct {
	*classroom.Fake
	fail bool
}

func (c *failingGrades) GradeSubmission(ctx context.Context, courseID, courseworkID, id string, change classroom.GradeChange) (classroom.Submission, error) {
	if c.fail && change.Assigned != nil {
		return classroom.Submission{}, errors.New("connection lost")
	}
	return c.Fake.GradeSubmission(ctx, courseID, courseworkID, id, change)
}

func TestReturnReportsLostGradeAndRecovers(t *testing.T) {
	cls := &failingGrades{Fake: classroom.DemoCenter(demoNow), fail: true}
	tk := demoToolkit(cls)
	ctx := context.Background()
	args := ReturnSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina"}

	res, _, err := tk.gradeSubmission(ctx, nil, GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina", Grade: 42})
	resultText(t, res, err)

	res, _, err = tk.returnSubmission(ctx, nil, args)
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result")
	}

	checkText(t, got, []string{"is returned, but the grade 42/50 did not reach the student"}, nil)

	cls.fail = false

	res, _, err = tk.returnSubmission(ctx, nil, args)
	checkText(t, resultText(t, res, err), []string{"Gave the new grade 42/50"}, nil)
}

func TestReturnUsesFreshDraftGrade(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)
	tk := demoToolkit(cache.NewClassroom(fake, cache.New(5*time.Minute, time.Now)))
	ctx := context.Background()

	res, _, err := tk.gradeSubmission(ctx, nil, GradeSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina", Grade: 20})
	resultText(t, res, err)

	res, _, err = tk.listSubmissions(ctx, nil, ListSubmissionsArgs{Class: "1001", CourseworkID: "7003"})
	checkText(t, resultText(t, res, err), []string{"draft grade 20/50"}, nil)

	if _, err := fake.GradeSubmission(ctx, "1001", "7003", "7003-s1", classroom.GradeChange{Draft: new(45.0)}); err != nil {
		t.Fatal(err)
	}

	res, _, err = tk.returnSubmission(ctx, nil, ReturnSubmissionArgs{Class: "1001", CourseworkID: "7003", Student: "amina"})
	checkText(t, resultText(t, res, err), []string{"with the grade 45/50"}, nil)
}

func TestRubricLifecycle(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()
	target := GetRubricArgs{Class: "1001", CourseworkID: "7003"}

	res, _, err := tk.getRubric(ctx, nil, target)
	checkText(t, resultText(t, res, err), []string{"has no rubric", toolCreateRubric}, nil)

	res, _, err = tk.createRubric(ctx, nil, CreateRubricArgs{Class: "1001", CourseworkID: "7003", Criteria: []RubricCriterionArg{{
		Title: "Method", Levels: []RubricLevelArg{{Title: "Clear", Points: new(4.0)}, {Title: "Unclear", Points: new(1.0)}},
	}}})
	resultText(t, res, err)

	res, _, err = tk.getRubric(ctx, nil, target)
	got := resultText(t, res, err)
	m := regexp.MustCompile(`(?s)- Method \(id (c\d+)\).*- Clear, 4 points \(id (l\d+)\)`).FindStringSubmatch(got)

	if m == nil {
		t.Fatalf("want criterion and level ids, got:\n%s", got)
	}

	res, _, err = tk.updateRubric(ctx, nil, UpdateRubricArgs{Class: "1001", CourseworkID: "7003", Criteria: []RubricCriterionArg{{
		ID: m[1], Title: "Working", Levels: []RubricLevelArg{{ID: m[2], Title: "Clear", Points: new(5.0)}},
	}}})
	checkText(t, resultText(t, res, err), []string{"Updated the rubric", "- Working (id " + m[1] + ")", "- Clear, 5 points (id " + m[2] + ")"}, []string{"Unclear"})

	res, _, err = tk.deleteRubric(ctx, nil, DeleteRubricArgs{Class: "1001", CourseworkID: "7003"})
	checkText(t, resultText(t, res, err), []string{"Deleted the rubric of Circuit lab report", "The coursework stays"}, nil)

	res, _, err = tk.getRubric(ctx, nil, target)
	checkText(t, resultText(t, res, err), []string{"has no rubric"}, nil)
}

func TestServerListsEveryTeacherTool(t *testing.T) {
	ctx := context.Background()
	server := newMCPServer(demoToolkit(classroom.DemoCenter(demoNow)))
	st, ct := mcp.NewInMemoryTransports()

	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}

	tools := map[string]*mcp.Tool{}

	for _, tool := range list.Tools {
		tools[tool.Name] = tool
	}

	reads := []string{"list_classes", "list_topics", "list_course_work", "get_course_work", "search_resources", "missing_submissions",
		toolListPosts, toolGetPost, toolListStudents, toolListSubmissions, toolGetRubric}
	writes := []string{toolCreateCoursework, toolUpdateCoursework, toolDeleteCoursework, toolCreateTopic, toolUpdateTopic, toolDeleteTopic,
		toolCreateAnnouncement, toolUpdateAnnouncement, toolDeleteAnnouncement, toolCreateMaterial, toolUpdateMaterial, toolDeleteMaterial,
		toolCreateRubric, toolUpdateRubric, toolDeleteRubric, toolGradeSubmission, toolReturnSubmission}

	for _, name := range reads {
		if tools[name] == nil || !tools[name].Annotations.ReadOnlyHint {
			t.Errorf("want the read-only tool %s", name)
		}
	}

	for _, name := range writes {
		if tools[name] == nil || tools[name].Annotations.ReadOnlyHint {
			t.Errorf("want the write tool %s", name)
		}
	}

	if len(tools) != len(reads)+len(writes) {
		t.Errorf("got %d tools, want %d", len(tools), len(reads)+len(writes))
	}
}

func TestDeletedCoursework(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)
	fake.Coursework["1001"] = append(fake.Coursework["1001"], classroom.Coursework{ID: "w-deleted", Title: "Quiz", State: classroom.WorkDeleted, MaxPoints: 10})
	fake.ClientMade["1001/w-deleted"] = true

	tk := demoToolkit(fake)
	ctx := context.Background()
	title := "Quiz 2"
	points := 5.0
	criteria := []RubricCriterionArg{{Title: "Method", Levels: []RubricLevelArg{{Title: "Clear", Points: &points}}}}

	tests := []struct {
		name string
		call func() (*mcp.CallToolResult, any, error)
	}{
		{"list submissions", func() (*mcp.CallToolResult, any, error) {
			return tk.listSubmissions(ctx, nil, ListSubmissionsArgs{Class: "1001", CourseworkID: "w-deleted"})
		}},
		{"grade", func() (*mcp.CallToolResult, any, error) {
			return tk.gradeSubmission(ctx, nil, GradeSubmissionArgs{Class: "1001", CourseworkID: "w-deleted", Student: "amina", Grade: 5})
		}},
		{"return", func() (*mcp.CallToolResult, any, error) {
			return tk.returnSubmission(ctx, nil, ReturnSubmissionArgs{Class: "1001", CourseworkID: "w-deleted", Student: "amina"})
		}},
		{"get rubric", func() (*mcp.CallToolResult, any, error) {
			return tk.getRubric(ctx, nil, GetRubricArgs{Class: "1001", CourseworkID: "w-deleted"})
		}},
		{"create rubric", func() (*mcp.CallToolResult, any, error) {
			return tk.createRubric(ctx, nil, CreateRubricArgs{Class: "1001", CourseworkID: "w-deleted", Criteria: criteria})
		}},
		{"update", func() (*mcp.CallToolResult, any, error) {
			return tk.updateCoursework(ctx, nil, UpdateCourseworkArgs{Class: "1001", CourseworkID: "w-deleted", Title: &title})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, _, err := tt.call()
			got := resultText(t, res, err)

			if !res.IsError {
				t.Error("want an error result")
			}

			checkText(t, got, []string{"Quiz (id w-deleted)", "is deleted"}, []string{"Try again later"})
		})
	}
}
