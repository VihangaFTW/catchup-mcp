package classroom

import (
	"context"
	"slices"
	"time"
)

type Fake struct {
	Courses       map[CourseRole][]Course
	Topics        map[string][]Topic
	Coursework    map[string][]Coursework
	Materials     map[string][]Post
	Announcements map[string][]Post
	Submissions   map[string][]Submission
	Students      map[string][]Student
	Err           error
}

var _ Classroom = (*Fake)(nil)

func (f *Fake) ListCourses(ctx context.Context, role CourseRole, states []CourseState) ([]Course, error) {
	if f.Err != nil {
		return nil, f.Err
	}

	var courses []Course

	for _, c := range f.Courses[role] {
		if slices.Contains(states, c.State) {
			courses = append(courses, c)
		}
	}

	return courses, nil
}

func (f *Fake) ListTopics(ctx context.Context, courseID string) ([]Topic, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return slices.Clone(f.Topics[courseID]), nil
}

func (f *Fake) ListCoursework(ctx context.Context, courseID string) ([]Coursework, error) {
	if f.Err != nil {
		return nil, f.Err
	}

	var work []Coursework

	for _, w := range f.Coursework[courseID] {
		if w.State == WorkPublished {
			work = append(work, w.Clone())
		}
	}

	return work, nil
}

func (f *Fake) GetCoursework(ctx context.Context, courseID, id string) (Coursework, error) {
	if f.Err != nil {
		return Coursework{}, f.Err
	}

	i := slices.IndexFunc(f.Coursework[courseID], func(w Coursework) bool { return w.ID == id })

	if i < 0 {
		return Coursework{}, ErrNotFound
	}

	return f.Coursework[courseID][i].Clone(), nil
}

func (f *Fake) ListMaterials(ctx context.Context, courseID string) ([]Post, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return clonePosts(f.Materials[courseID]), nil
}

func (f *Fake) ListAnnouncements(ctx context.Context, courseID string) ([]Post, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return clonePosts(f.Announcements[courseID]), nil
}

func (f *Fake) ListSubmissions(ctx context.Context, courseID, courseworkID string) ([]Submission, error) {
	if f.Err != nil {
		return nil, f.Err
	}

	var subs []Submission

	for _, s := range f.Submissions[courseID] {
		if s.CourseworkID == courseworkID {
			subs = append(subs, s)
		}
	}

	return subs, nil
}

func (f *Fake) ListStudents(ctx context.Context, courseID string) ([]Student, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return slices.Clone(f.Students[courseID]), nil
}

func clonePosts(posts []Post) []Post {
	if posts == nil {
		return nil
	}

	cloned := make([]Post, len(posts))

	for i, p := range posts {
		cloned[i] = p.Clone()
	}

	return cloned
}

func DemoCenter(now time.Time) *Fake {
	day := func(offset, hour int) time.Time {
		d := now.UTC().AddDate(0, 0, offset)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, time.UTC)
	}

	drive := func(id, title string) Resource {
		return Resource{Kind: ResourceDriveFile, Title: title, URL: "https://drive.google.com/file/d/" + id + "/view", DriveFileID: id}
	}

	link := func(path string) string {
		return "https://classroom.google.com/c/" + path + "/details"
	}

	students := []Student{
		{UserID: "s1", Name: "Amina Rahman"},
		{UserID: "s2", Name: "Tahmid Hasan"},
		{UserID: "s3", Name: "Nusrat Jahan"},
		{UserID: "s4", Name: "Rafi Chowdhury"},
	}

	submissions := func(courseID, courseworkID string, states ...SubmissionState) []Submission {
		var subs []Submission

		for i, st := range states {
			if st == "" {
				continue
			}

			subs = append(subs, Submission{
				ID:           courseworkID + "-" + students[i].UserID,
				CourseID:     courseID,
				CourseworkID: courseworkID,
				UserID:       students[i].UserID,
				State:        st,
			})
		}

		return subs
	}

	return &Fake{
		Courses: map[CourseRole][]Course{
			RoleTeacher: {
				{ID: "1001", Name: "Physics", Section: "Batch A2", Subject: "Physics", State: StateActive},
				{ID: "1002", Name: "Physics", Section: "Batch AS1", Subject: "Physics", State: StateActive},
				{ID: "1003", Name: "Mathematics", Section: "Batch A2", Subject: "Mathematics", State: StateActive},
				{ID: "1004", Name: "Chemistry", Section: "2025 intake", State: StateArchived},
			},
			RoleStudent: {
				{ID: "2001", Name: "Further Mathematics", Section: "Evening", State: StateActive},
			},
		},
		Topics: map[string][]Topic{
			"1001": {
				{ID: "5009", Name: "Revision"},
				{ID: "5003", Name: "Week 3 – Electricity"},
				{ID: "5001", Name: "Week 1 – Mechanics"},
				{ID: "5002", Name: "Week 2 – Waves"},
			},
			"1002": {
				{ID: "5004", Name: "Kinematics"},
				{ID: "5005", Name: "Forces"},
			},
			"1004": {
				{ID: "5006", Name: "Organic chemistry"},
			},
		},
		Coursework: map[string][]Coursework{
			"1001": {
				{
					ID: "7001", CourseID: "1001", Title: "Projectile motion worksheet",
					Description: "Answer questions 1 to 8. Show your working.",
					WorkType:    WorkAssignment, State: WorkPublished, TopicID: "5001",
					MaxPoints: 20, Due: day(-10, 17), Created: day(-20, 8),
					Assignees: AssignAllStudents, Link: link("demo1001/a/demo7001"),
					Resources: []Resource{
						drive("demo-drive-7001", "Projectile motion.pdf"),
						{Kind: ResourceLink, Title: "Projectile simulator", URL: "https://phet.colorado.edu/en/simulations/projectile-motion"},
					},
				},
				{
					ID: "7002", CourseID: "1001", Title: "Which wave property changes in refraction?",
					WorkType: WorkMultipleChoice, State: WorkPublished, TopicID: "5002",
					MaxPoints: 1, Created: day(-14, 10),
					Assignees: AssignAllStudents, Link: link("demo1001/mc/demo7002"),
					Choices: []string{"Speed", "Frequency", "Amplitude"},
				},
				{
					ID: "7003", CourseID: "1001", Title: "Circuit lab report",
					Description: "Write up the series and parallel circuit lab.",
					WorkType:    WorkAssignment, State: WorkPublished, TopicID: "5003",
					MaxPoints: 50, Due: day(3, 17), Created: day(-7, 14), Scheduled: day(-6, 3),
					Assignees: AssignAllStudents, Link: link("demo1001/a/demo7003"),
					Resources: []Resource{
						{Kind: ResourceYouTube, Title: "Series and parallel circuits", URL: "https://www.youtube.com/watch?v=demo7003"},
						{Kind: ResourceForm, Title: "Lab safety check", URL: "https://docs.google.com/forms/d/demo-form-7003/viewform"},
					},
				},
				{
					ID: "7004", CourseID: "1001", Title: "Mechanics paper exam",
					Description: "Written in class. Marks are returned on paper.",
					WorkType:    WorkAssignment, State: WorkPublished, TopicID: "5001",
					MaxPoints: 100, Due: day(-5, 9), Created: day(-12, 9),
					Assignees: AssignAllStudents, Link: link("demo1001/a/demo7004"),
				},
				{
					ID: "7005", CourseID: "1001", Title: "Explain why the sky is blue",
					WorkType: WorkShortAnswer, State: WorkPublished,
					Due: day(-2, 17), Created: day(-4, 9),
					Assignees: AssignIndividualStudents, Link: link("demo1001/sa/demo7005"),
				},
				{
					ID: "7006", CourseID: "1001", Title: "Draft: magnetism quiz",
					WorkType: WorkAssignment, State: WorkDraft, TopicID: "5003",
					Created: day(-1, 9), Link: link("demo1001/a/demo7006"),
				},
			},
			"1003": {
				{
					ID: "7101", CourseID: "1003", Title: "Integration practice set",
					WorkType: WorkAssignment, State: WorkPublished,
					MaxPoints: 30, Due: day(-1, 17), Created: day(-9, 8),
					Assignees: AssignAllStudents, Link: link("demo1003/a/demo7101"),
				},
				{
					ID: "7102", CourseID: "1003", Title: "Moments problem sheet",
					WorkType: WorkAssignment, State: WorkPublished,
					MaxPoints: 25, Due: day(-40, 17), Created: day(-50, 8),
					Assignees: AssignAllStudents, Link: link("demo1003/a/demo7102"),
				},
			},
		},
		Materials: map[string][]Post{
			"1001": {
				{
					Kind: PostMaterial, ID: "8001", CourseID: "1001", TopicID: "5001",
					Title: "Moments cheatsheet", Description: "Scanned notes from the moments lesson.",
					Created: day(-18, 7), Link: link("demo1001/m/demo8001"),
					Resources: []Resource{drive("demo-drive-8001", "Moments cheatsheet (scanned).pdf")},
				},
				{
					Kind: PostMaterial, ID: "8002", CourseID: "1001", TopicID: "5009",
					Title: "Past paper bundle", Description: "Kinematics and waves questions from past papers.",
					Created: day(-3, 7), Link: link("demo1001/m/demo8002"),
					Resources: []Resource{
						drive("demo-drive-8002a", "Kinematics past papers.pdf"),
						drive("demo-drive-8002b", "Waves past papers.pdf"),
					},
				},
				{
					Kind: PostMaterial, ID: "8003", CourseID: "1001",
					Title: "Formula sheet", Description: "Every formula for the mechanics and electricity units.",
					Created: day(-8, 7), Link: link("demo1001/m/demo8003"),
					Resources: []Resource{drive("demo-drive-8003", "Formula sheet.pdf")},
				},
			},
			"1002": {
				{
					Kind: PostMaterial, ID: "8101", CourseID: "1002", TopicID: "5004",
					Title: "Kinematics graphs", Created: day(-6, 7), Link: link("demo1002/m/demo8101"),
					Resources: []Resource{{Kind: ResourceYouTube, Title: "Distance-time graphs explained", URL: "https://www.youtube.com/watch?v=demo8101"}},
				},
			},
		},
		Announcements: map[string][]Post{
			"1001": {
				{
					Kind: PostAnnouncement, ID: "9001", CourseID: "1001",
					Description: "No class on Thursday. Finish the circuit lab report at home.",
					Created:     day(-2, 6), Link: link("demo1001/p/demo9001"),
				},
			},
			"1003": {
				{
					Kind: PostAnnouncement, ID: "9101", CourseID: "1003",
					Description: "The integration answers are now posted.",
					Created:     day(-1, 6), Link: link("demo1003/p/demo9101"),
					Resources: []Resource{drive("demo-drive-9101", "Integration answers.pdf")},
				},
			},
		},
		Submissions: map[string][]Submission{
			"1001": slices.Concat(
				submissions("1001", "7001", SubmissionTurnedIn, SubmissionCreated, SubmissionReturned, SubmissionNew),
				submissions("1001", "7002", SubmissionTurnedIn, SubmissionTurnedIn, SubmissionReclaimed, SubmissionTurnedIn),
				submissions("1001", "7003", SubmissionTurnedIn, SubmissionCreated, SubmissionNew, SubmissionNew),
				submissions("1001", "7004", SubmissionReturned, SubmissionReturned, SubmissionReturned, SubmissionReturned),
				submissions("1001", "7005", "", SubmissionCreated, "", SubmissionTurnedIn),
			),
			"1003": slices.Concat(
				submissions("1003", "7101", SubmissionTurnedIn, SubmissionNew, SubmissionTurnedIn),
				submissions("1003", "7102", SubmissionTurnedIn, SubmissionReturned, SubmissionCreated),
			),
		},
		Students: map[string][]Student{
			"1001": students,
			"1002": students[:2],
			"1003": students[:3],
		},
	}
}
