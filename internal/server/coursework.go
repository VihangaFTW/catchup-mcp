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
	toolListCoursework = "list_course_work"
	toolGetCoursework  = "get_course_work"
)

type ListCourseworkArgs struct {
	Class  string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor from the end of the previous result, to see the next part"`
}

func (tk *Toolkit) listCoursework(ctx context.Context, req *mcp.CallToolRequest, args ListCourseworkArgs) (*mcp.CallToolResult, any, error) {
	const action = "list the coursework"

	key := args
	key.Cursor = ""

	offset, err := pageOffset(toolListCoursework, key, args.Cursor)

	if err != nil {
		return badCursorResult(toolListCoursework)
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	work, err := tk.Classroom.ListCoursework(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	topics, err := tk.topicNames(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	slices.SortStableFunc(work, func(a, b classroom.Coursework) int { return b.Posted().Compare(a.Posted()) })

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if len(work) == 0 {
		fmt.Fprintf(&b, "%s has no published coursework.\n", course.Label())
		return toTextResult(b.String()), nil, nil
	}

	fmt.Fprintf(&b, "Published coursework in %s: %d, newest first. Use %s with an id for the description, the points and the attachments.\n", course.Label(), len(work), toolGetCoursework)

	entries := make([]entry, 0, len(work))

	for _, w := range work {
		entries = append(entries, entry{text: fmt.Sprintf("- %s: %s, %s, posted %s, %s\n",
			w.Label(), w.WorkType.Label(), topicPhrase(w.TopicID, topics), tk.date(w.Posted()), tk.duePhrase(w.Due))})
	}

	writePage(&b, toolListCoursework, key, offset, entries)

	slog.DebugContext(ctx, "listed coursework", "course", course.ID, "coursework", len(work), "offset", offset)

	return toTextResult(b.String()), nil, nil
}

type GetCourseworkArgs struct {
	Class        string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string `json:"coursework_id" jsonschema:"the id of the coursework, from list_course_work"`
}

func (tk *Toolkit) getCoursework(ctx context.Context, req *mcp.CallToolRequest, args GetCourseworkArgs) (*mcp.CallToolResult, any, error) {
	const action = "get the coursework"

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	w, err := tk.Classroom.GetCoursework(ctx, course.ID, strings.TrimSpace(args.CourseworkID))

	if errors.Is(err, classroom.ErrNotFound) {
		slog.InfoContext(ctx, "coursework not found", "course", course.ID, "coursework", args.CourseworkID)
		return errorResult(fmt.Sprintf("%s has no coursework with id %q. Use %s to find the id.", course.Label(), args.CourseworkID, toolListCoursework)), nil, nil
	}

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	topics, err := tk.topicNames(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "%s\n", w.Label())
	fmt.Fprintf(&b, "Class: %s\n", course.Label())
	fmt.Fprintf(&b, "Type: %s\n", w.WorkType.Label())
	fmt.Fprintf(&b, "State: %s\n", strings.ToLower(string(w.State)))

	if name, ok := topics[w.TopicID]; ok {
		fmt.Fprintf(&b, "Topic: %s (id %s)\n", name, w.TopicID)
	} else {
		b.WriteString("Topic: none\n")
	}

	fmt.Fprintf(&b, "Posted: %s\n", tk.dateTime(w.Posted()))

	if w.Due.IsZero() {
		b.WriteString("Due: no due date\n")
	} else {
		fmt.Fprintf(&b, "Due: %s\n", tk.dateTime(w.Due))
	}

	if w.MaxPoints == 0 {
		b.WriteString("Points: ungraded\n")
	} else {
		fmt.Fprintf(&b, "Points: %s\n", strconv.FormatFloat(w.MaxPoints, 'f', -1, 64))
	}

	if w.Assignees == classroom.AssignIndividualStudents {
		b.WriteString("Assigned to: some students\n")
	} else {
		b.WriteString("Assigned to: all students\n")
	}

	if w.Link != "" {
		fmt.Fprintf(&b, "Link: %s\n", w.Link)
	}

	if w.Description != "" {
		fmt.Fprintf(&b, "\nDescription:\n%s\n", w.Description)
	}

	if len(w.Choices) > 0 {
		b.WriteString("\nChoices:\n")
		for _, c := range w.Choices {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}

	if len(w.Resources) == 0 {
		b.WriteString("\nAttachments: none\n")
	} else {
		fmt.Fprintf(&b, "\nAttachments: %d\n", len(w.Resources))
		for _, r := range w.Resources {
			fmt.Fprintf(&b, "- %s\n", r.Label())
		}
	}

	if w.Post().HasDriveFile() {
		b.WriteString("\n" + driveNote)
	}

	slog.DebugContext(ctx, "got coursework", "course", course.ID, "coursework", w.ID)

	return toTextResult(b.String()), nil, nil
}
