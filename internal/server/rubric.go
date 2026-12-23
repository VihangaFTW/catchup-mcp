package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolGetRubric    = "get_course_work_rubric"
	toolUpdateRubric = "update_course_work_rubric"
	toolDeleteRubric = "delete_course_work_rubric"
)

const gradingStartedNote = "After grading starts, Google allows only changes to the titles, the descriptions and the order of the levels, and it does not delete the rubric."

type GetRubricArgs struct {
	Class        string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string `json:"coursework_id" jsonschema:"the id of the coursework, from list_course_work"`
}

func (tk *Toolkit) getRubric(ctx context.Context, req *mcp.CallToolRequest, args GetRubricArgs) (*mcp.CallToolResult, any, error) {
	const action = "get the rubric"

	course, work, rubric, res, err := tk.resolveRubric(ctx, args.Class, args.CourseworkID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	slog.DebugContext(ctx, "got rubric", "course", course.ID, "coursework", work.ID, "rubric", rubric.ID)

	return toTextResult(tk.rubricResult(fmt.Sprintf("Rubric (id %s) of %s in %s", rubric.ID, work.Label(), course.Label()), rubric)), nil, nil
}

type UpdateRubricArgs struct {
	Class        string               `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string               `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can change only the rubric of coursework that it created"`
	Criteria     []RubricCriterionArg `json:"criteria" jsonschema:"every criterion of the new rubric. This list replaces the whole rubric, so a criterion or level that is left out is deleted"`
}

func (tk *Toolkit) updateRubric(ctx context.Context, req *mcp.CallToolRequest, args UpdateRubricArgs) (*mcp.CallToolResult, any, error) {
	const action = "update the rubric"

	criteria, msg := checkCriteria(args.Criteria)

	if msg != "" {
		return errorResult(msg), nil, nil
	}

	course, work, rubric, res, err := tk.resolveRubric(ctx, args.Class, args.CourseworkID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	updated, err := tk.Classroom.UpdateRubric(ctx, course.ID, work.ID, rubric.ID, criteria)

	if err != nil {
		return rubricWriteFailure(ctx, action, err)
	}

	slog.InfoContext(ctx, "updated rubric through a tool", "course", course.ID, "coursework", work.ID, "rubric", rubric.ID)

	return toTextResult(tk.rubricResult(fmt.Sprintf("Updated the rubric (id %s) of %s in %s", updated.ID, work.Label(), course.Label()), updated)), nil, nil
}

type DeleteRubricArgs struct {
	Class        string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can delete only a rubric that it created"`
}

func (tk *Toolkit) deleteRubric(ctx context.Context, req *mcp.CallToolRequest, args DeleteRubricArgs) (*mcp.CallToolResult, any, error) {
	const action = "delete the rubric"

	course, work, rubric, res, err := tk.resolveRubric(ctx, args.Class, args.CourseworkID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	if err := tk.Classroom.DeleteRubric(ctx, course.ID, work.ID, rubric.ID); err != nil {
		return rubricWriteFailure(ctx, action, err)
	}

	slog.InfoContext(ctx, "deleted rubric through a tool", "course", course.ID, "coursework", work.ID, "rubric", rubric.ID)

	return toTextResult(deletedResult(tk, "the rubric of "+work.Label(), course) + "The coursework stays in the class.\n"), nil, nil
}

func (tk *Toolkit) resolveRubric(ctx context.Context, class, courseworkID string) (classroom.Course, classroom.Coursework, classroom.Rubric, *mcp.CallToolResult, error) {
	course, work, res, err := tk.resolveCoursework(ctx, class, courseworkID)

	if err != nil || res != nil {
		return course, work, classroom.Rubric{}, res, err
	}

	rubrics, err := tk.Classroom.ListRubrics(ctx, course.ID, work.ID)

	if err != nil {
		return course, work, classroom.Rubric{}, nil, err
	}

	if len(rubrics) == 0 {
		return course, work, classroom.Rubric{}, errorResult(fmt.Sprintf("%s in %s has no rubric. Use %s to add one.", work.Label(), course.Label(), toolCreateRubric)), nil
	}

	return course, work, rubrics[0], nil, nil
}

func (tk *Toolkit) rubricResult(heading string, rubric classroom.Rubric) string {
	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "%s\nCriteria: %d\n", heading, len(rubric.Criteria))

	writeCriteria(&b, rubric.Criteria)

	return b.String()
}

func writeCriteria(b *strings.Builder, criteria []classroom.Criterion) {
	for _, c := range criteria {
		fmt.Fprintf(b, "- %s%s", c.Title, idSuffix(c.ID))

		if c.Description != "" {
			fmt.Fprintf(b, ": %s", c.Description)
		}

		b.WriteString("\n")

		for _, l := range c.Levels {
			fmt.Fprintf(b, "  - %s%s\n", levelLabel(l), idSuffix(l.ID))
		}
	}
}

func idSuffix(id string) string {
	if id == "" {
		return ""
	}
	return " (id " + id + ")"
}

func rubricWriteFailure(ctx context.Context, action string, err error) (*mcp.CallToolResult, any, error) {
	if errors.Is(err, classroom.ErrInternal) {
		return errorResult(fmt.Sprintf("Could not %s, because of an error at Google. Google also gives this error when grading has started. %s%s", action, gradingStartedNote, googleSaid(err))), nil, nil
	}

	if errors.Is(err, classroom.ErrNotFound) {
		return errorResult("The rubric is not there any more. Use " + toolGetRubric + " to check the coursework."), nil, nil
	}

	return writeFailure(ctx, action, err, strings.Join([]string{clientMadeNote, licenseNote, gradingStartedNote}, " "))
}
