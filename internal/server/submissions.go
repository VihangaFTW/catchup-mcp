package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolListSubmissions  = "list_submissions"
	toolGradeSubmission  = "grade_submission"
	toolReturnSubmission = "return_submission"
)

const gradeMadeNote = "Google lets Catchup grade and return only the submissions of coursework that Catchup created with the same sign-in app. Grade other coursework in Classroom."

type ListSubmissionsArgs struct {
	Class        string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string `json:"coursework_id" jsonschema:"the id of the coursework, from list_course_work"`
	Cursor       string `json:"cursor,omitempty" jsonschema:"the cursor from the end of the previous result, to see the next part"`
}

func (tk *Toolkit) listSubmissions(ctx context.Context, req *mcp.CallToolRequest, args ListSubmissionsArgs) (*mcp.CallToolResult, any, error) {
	const action = "list the submissions"

	key := args
	key.Cursor = ""

	offset, err := pageOffset(toolListSubmissions, key, args.Cursor)

	if err != nil {
		return badCursorResult(toolListSubmissions)
	}

	course, work, res, err := tk.resolveCoursework(ctx, args.Class, args.CourseworkID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	if work.State == classroom.WorkDraft {
		return draftWorkResult(course, work), nil, nil
	}

	subs, err := tk.Classroom.ListSubmissions(ctx, course.ID, work.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	roster, err := tk.Classroom.ListStudents(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	students := make(map[string]classroom.Student, len(roster))

	for _, s := range roster {
		students[s.UserID] = s
	}

	student := func(s classroom.Submission) classroom.Student {
		if st, ok := students[s.UserID]; ok {
			return st
		}
		return classroom.Student{UserID: s.UserID}
	}

	slices.SortFunc(subs, func(a, b classroom.Submission) int { return compareStudents(student(a), student(b)) })

	turnedIn, returned, outstanding := 0, 0, 0

	entries := make([]entry, 0, len(subs))

	for _, s := range subs {
		switch {
		case s.Outstanding():
			outstanding++
		case s.State == classroom.SubmissionReturned:
			returned++
		default:
			turnedIn++
		}

		entries = append(entries, submissionEntry(student(s), s, work.MaxPoints))
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if len(subs) == 0 {
		fmt.Fprintf(&b, "%s in %s has no student submissions. The class may have no students yet, or the work is assigned to nobody.\n", work.Label(), course.Label())
		return toTextResult(b.String()), nil, nil
	}

	fmt.Fprintf(&b, "Submissions for %s in %s: %d, by student name\n", work.Label(), course.Label(), len(subs))
	fmt.Fprintf(&b, "Turned in and not returned: %d. Returned: %d. Not turned in: %d.\n", turnedIn, returned, outstanding)

	if work.MaxPoints == 0 {
		b.WriteString("Points: ungraded\n")
	} else {
		fmt.Fprintf(&b, "Points: %s\n", formatPoints(work.MaxPoints))
	}

	writePage(&b, toolListSubmissions, key, offset, entries)

	slog.DebugContext(ctx, "listed submissions", "course", course.ID, "coursework", work.ID, "submissions", len(subs), "offset", offset)

	return toTextResult(b.String()), nil, nil
}

func submissionEntry(student classroom.Student, s classroom.Submission, maxPoints float64) entry {
	parts := []string{submissionState(s.State)}

	if s.Late {
		parts = append(parts, "late")
	}

	parts = append(parts, gradePhrase(s, maxPoints))

	var e strings.Builder

	fmt.Fprintf(&e, "- %s: %s\n", studentLabel(student), strings.Join(parts, ", "))

	if s.Answer != "" {
		fmt.Fprintf(&e, "  - answer: %q\n", s.Answer)
	}

	drive := false

	for _, r := range s.Resources {
		fmt.Fprintf(&e, "  - %s\n", r.Label())
		drive = drive || r.DriveFileID != ""
	}

	if s.Link != "" {
		fmt.Fprintf(&e, "  - submission: %s\n", s.Link)
	}

	return entry{text: e.String(), drive: drive}
}

func submissionState(state classroom.SubmissionState) string {
	switch state {
	case classroom.SubmissionTurnedIn:
		return "turned in"
	case classroom.SubmissionReturned:
		return "returned"
	case classroom.SubmissionReclaimed:
		return "taken back by the student"
	}
	return "not turned in"
}

func gradePhrase(s classroom.Submission, maxPoints float64) string {
	draft, pending := s.GradeToRelease()

	switch {
	case pending && s.AssignedGrade != nil:
		return fmt.Sprintf("grade %s, new draft grade %s", formatGrade(*s.AssignedGrade, maxPoints), formatGrade(draft, maxPoints))
	case pending:
		return "draft grade " + formatGrade(draft, maxPoints)
	case s.AssignedGrade != nil:
		return "grade " + formatGrade(*s.AssignedGrade, maxPoints)
	}

	return "no grade"
}

type GradeSubmissionArgs struct {
	Class        string  `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string  `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can grade only coursework that it created"`
	Student      string  `json:"student" jsonschema:"the student id, or words from the student's name"`
	Grade        float64 `json:"grade" jsonschema:"the points the student gets. Google rounds it to two decimal places"`
}

func (tk *Toolkit) gradeSubmission(ctx context.Context, req *mcp.CallToolRequest, args GradeSubmissionArgs) (*mcp.CallToolResult, any, error) {
	const action = "grade the submission"

	if args.Grade < 0 {
		return errorResult("The grade cannot be negative."), nil, nil
	}

	course, work, res, err := tk.resolveCoursework(ctx, args.Class, args.CourseworkID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	if work.MaxPoints == 0 {
		return errorResult(fmt.Sprintf("%s is ungraded. To grade it, first set max_points with %s.", work.Label(), toolUpdateCoursework)), nil, nil
	}

	student, sub, res, err := tk.resolveSubmission(ctx, course, work, args.Student)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	graded, err := tk.Classroom.GradeSubmission(ctx, course.ID, work.ID, sub.ID, classroom.GradeChange{Draft: &args.Grade})

	if err != nil {
		return writeFailure(ctx, action, err, gradeMadeNote)
	}

	saved := args.Grade

	if graded.DraftGrade != nil {
		saved = *graded.DraftGrade
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "Saved the draft grade %s for %s on %s in %s.\n", formatGrade(saved, work.MaxPoints), studentLabel(student), work.Label(), course.Label())

	if saved > work.MaxPoints {
		b.WriteString("The grade is above the maximum points. Check with the teacher that this is right.\n")
	}

	if sub.Outstanding() {
		b.WriteString("The student has not turned in this work.\n")
	}

	if graded.AssignedGrade != nil {
		fmt.Fprintf(&b, "The student still sees the grade %s.\n", formatGrade(*graded.AssignedGrade, work.MaxPoints))
	}

	fmt.Fprintf(&b, "Only teachers see a draft grade. To give it to the student, use %s.\n", toolReturnSubmission)

	slog.InfoContext(ctx, "graded submission through a tool", "course", course.ID, "coursework", work.ID, "submission", sub.ID)

	return toTextResult(b.String()), nil, nil
}

type ReturnSubmissionArgs struct {
	Class        string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can return only the work of coursework that it created"`
	Student      string `json:"student" jsonschema:"the student id, or words from the student's name"`
}

func (tk *Toolkit) returnSubmission(ctx context.Context, req *mcp.CallToolRequest, args ReturnSubmissionArgs) (*mcp.CallToolResult, any, error) {
	const action = "return the submission"

	course, work, res, err := tk.resolveCoursework(ctx, args.Class, args.CourseworkID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	student, sub, res, err := tk.resolveSubmission(ctx, course, work, args.Student)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	grade, release := sub.GradeToRelease()
	alreadyReturned := sub.State == classroom.SubmissionReturned

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	where := fmt.Sprintf("%s on %s in %s", studentLabel(student), work.Label(), course.Label())

	if alreadyReturned && !release {
		fmt.Fprintf(&b, "Nothing changed. The work of %s is already returned, with %s.\n", where, gradePhrase(sub, work.MaxPoints))
		return toTextResult(b.String()), nil, nil
	}

	if !alreadyReturned {
		err := tk.Classroom.ReturnSubmission(ctx, course.ID, work.ID, sub.ID)

		if sub.Outstanding() && (errors.Is(err, classroom.ErrFailedPrecondition) || errors.Is(err, classroom.ErrInvalidArgument)) {
			return errorResult(fmt.Sprintf("Google did not return the work of %s, because the student has not turned it in. Nothing changed. The teacher can return it in Classroom.%s", where, googleSaid(err))), nil, nil
		}

		if err != nil {
			return writeFailure(ctx, action, err, gradeMadeNote)
		}
	}

	if release {
		graded, err := tk.Classroom.GradeSubmission(ctx, course.ID, work.ID, sub.ID, classroom.GradeChange{Assigned: &grade})

		if err != nil {
			slog.ErrorContext(ctx, "cannot give the grade to the student", "course", course.ID, "coursework", work.ID, "submission", sub.ID, "err", err)

			return errorResult(fmt.Sprintf("The work of %s is returned, but the grade %s did not reach the student. Call %s again to give the grade.%s",
				where, formatGrade(grade, work.MaxPoints), toolReturnSubmission, googleSaid(err))), nil, nil
		}

		sub = graded
	}

	switch {
	case alreadyReturned:
		fmt.Fprintf(&b, "Gave the new grade %s to %s. The work was already returned.\n", formatGrade(grade, work.MaxPoints), where)
	case sub.AssignedGrade != nil:
		fmt.Fprintf(&b, "Returned the work of %s, with the grade %s. The student now sees the grade.\n", where, formatGrade(*sub.AssignedGrade, work.MaxPoints))
	default:
		fmt.Fprintf(&b, "Returned the work of %s, without a grade.\n", where)
	}

	slog.InfoContext(ctx, "returned submission through a tool", "course", course.ID, "coursework", work.ID, "submission", sub.ID, "grade_released", release)

	return toTextResult(b.String()), nil, nil
}

func (tk *Toolkit) resolveCoursework(ctx context.Context, class, courseworkID string) (classroom.Course, classroom.Coursework, *mcp.CallToolResult, error) {
	id := strings.TrimSpace(courseworkID)

	if id == "" {
		return classroom.Course{}, classroom.Coursework{}, errorResult(fmt.Sprintf("Give the id of the coursework. Use %s to find it.", toolListCoursework)), nil
	}

	course, res, err := tk.resolveClass(ctx, class)

	if err != nil || res != nil {
		return classroom.Course{}, classroom.Coursework{}, res, err
	}

	work, err := tk.Classroom.GetCoursework(ctx, course.ID, id)

	if errors.Is(err, classroom.ErrNotFound) {
		return course, classroom.Coursework{}, noCourseworkResult(course, id), nil
	}

	if err == nil && work.State == classroom.WorkDeleted {
		return course, work, deletedWorkResult(course, work), nil
	}

	return course, work, nil, err
}

func (tk *Toolkit) deletedCoursework(ctx context.Context, course classroom.Course, id string, err error) *mcp.CallToolResult {
	if !errors.Is(err, classroom.ErrFailedPrecondition) {
		return nil
	}

	work, err := tk.Classroom.GetCoursework(ctx, course.ID, id)

	if err != nil || work.State != classroom.WorkDeleted {
		return nil
	}

	return deletedWorkResult(course, work)
}

func (tk *Toolkit) resolveSubmission(ctx context.Context, course classroom.Course, work classroom.Coursework, query string) (classroom.Student, classroom.Submission, *mcp.CallToolResult, error) {
	query = strings.TrimSpace(query)

	if query == "" {
		return classroom.Student{}, classroom.Submission{}, errorResult("Give the student id or name."), nil
	}

	if work.State == classroom.WorkDraft {
		return classroom.Student{}, classroom.Submission{}, draftWorkResult(course, work), nil
	}

	roster, err := tk.Classroom.ListStudents(ctx, course.ID)

	if err != nil {
		return classroom.Student{}, classroom.Submission{}, nil, err
	}

	subs, err := tk.Classroom.ListSubmissions(ctx, course.ID, work.ID)

	if err != nil {
		return classroom.Student{}, classroom.Submission{}, nil, err
	}

	matches := classroom.MatchStudents(roster, query)

	if len(matches) == 0 && slices.ContainsFunc(subs, func(s classroom.Submission) bool { return s.UserID == query }) {
		matches = []classroom.Student{{UserID: query}}
	}

	if len(matches) != 1 {
		return classroom.Student{}, classroom.Submission{}, studentChoices(course, query, matches, roster), nil
	}

	student := matches[0]
	i := slices.IndexFunc(subs, func(s classroom.Submission) bool { return s.UserID == student.UserID })

	if i < 0 {
		return student, classroom.Submission{}, errorResult(fmt.Sprintf("%s has no submission for %s. The work may not be assigned to this student.", studentLabel(student), work.Label())), nil
	}

	sub, err := tk.Classroom.GetSubmission(ctx, course.ID, work.ID, subs[i].ID)

	return student, sub, nil, err
}

func studentChoices(course classroom.Course, query string, matches, roster []classroom.Student) *mcp.CallToolResult {
	if len(roster) == 0 {
		return errorResult(fmt.Sprintf("%s has no students yet.", course.Label()))
	}

	var b strings.Builder

	if len(matches) > 1 {
		fmt.Fprintf(&b, "Several students in %s match %q. Ask the user which one they mean.\n", course.Label(), query)
	} else {
		fmt.Fprintf(&b, "No student in %s matches %q. These are the students in the class.\n", course.Label(), query)
		matches = roster
	}

	for _, s := range matches {
		fmt.Fprintf(&b, "- %s\n", studentLabel(s))
	}

	return errorResult(b.String())
}

func draftWorkResult(course classroom.Course, work classroom.Coursework) *mcp.CallToolResult {
	return errorResult(fmt.Sprintf("%s in %s is a draft, so it has no student submissions yet. To publish it, use %s with publish.", work.Label(), course.Label(), toolUpdateCoursework))
}

func deletedWorkResult(course classroom.Course, work classroom.Coursework) *mcp.CallToolResult {
	return errorResult(fmt.Sprintf("%s in %s is deleted, and Google cannot restore it. Use %s to find other coursework.", work.Label(), course.Label(), toolListCoursework))
}

func noCourseworkResult(course classroom.Course, id string) *mcp.CallToolResult {
	return errorResult(fmt.Sprintf("%s has no coursework with id %q. Use %s to find the id.", course.Label(), id, toolListCoursework))
}

func formatPoints(points float64) string {
	return strconv.FormatFloat(points, 'f', -1, 64)
}

func formatGrade(grade, maxPoints float64) string {
	if maxPoints == 0 {
		return formatPoints(grade)
	}
	return formatPoints(grade) + "/" + formatPoints(maxPoints)
}
