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
	toolDeleteCoursework   = "delete_course_work"
	toolDeleteAnnouncement = "delete_announcement"
	toolDeleteTopic        = "delete_topic"
)

const deletedNote = "Google cannot restore it."

type DeleteCourseworkArgs struct {
	Class        string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can delete only coursework that it created"`
}

func (tk *Toolkit) deleteCoursework(ctx context.Context, req *mcp.CallToolRequest, args DeleteCourseworkArgs) (*mcp.CallToolResult, any, error) {
	const action = "delete the coursework"

	id := strings.TrimSpace(args.CourseworkID)

	if id == "" {
		return errorResult("Give the id of the coursework to delete."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	label := "coursework id " + id

	if w, err := tk.Classroom.GetCoursework(ctx, course.ID, id); err == nil {
		label = w.Label()
	}

	err = tk.Classroom.DeleteCoursework(ctx, course.ID, id)

	if errors.Is(err, classroom.ErrFailedPrecondition) {
		return errorResult("The coursework is already deleted."), nil, nil
	}

	if errors.Is(err, classroom.ErrNotFound) {
		return errorResult(fmt.Sprintf("%s has no coursework with id %q. Use %s to find the id.", course.Label(), id, toolListCoursework)), nil, nil
	}

	if err != nil {
		return writeFailure(ctx, action, err, clientMadeNote)
	}

	slog.InfoContext(ctx, "deleted coursework through a tool", "course", course.ID, "coursework", id)

	return toTextResult(deletedResult(tk, label, course)), nil, nil
}

type DeleteAnnouncementArgs struct {
	Class          string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	AnnouncementID string `json:"announcement_id" jsonschema:"the id of the announcement. Catchup can delete only announcements that it created"`
}

func (tk *Toolkit) deleteAnnouncement(ctx context.Context, req *mcp.CallToolRequest, args DeleteAnnouncementArgs) (*mcp.CallToolResult, any, error) {
	const action = "delete the announcement"

	id := strings.TrimSpace(args.AnnouncementID)

	if id == "" {
		return errorResult("Give the id of the announcement to delete."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	err = tk.Classroom.DeleteAnnouncement(ctx, course.ID, id)

	if errors.Is(err, classroom.ErrFailedPrecondition) {
		return errorResult("The announcement is already deleted."), nil, nil
	}

	if errors.Is(err, classroom.ErrNotFound) {
		return errorResult(fmt.Sprintf("%s has no announcement with id %q.", course.Label(), id)), nil, nil
	}

	if err != nil {
		return writeFailure(ctx, action, err, "Google lets Catchup delete only announcements that Catchup created with the same sign-in app. Delete other announcements in Classroom.")
	}

	slog.InfoContext(ctx, "deleted announcement through a tool", "course", course.ID, "announcement", id)

	return toTextResult(deletedResult(tk, "the announcement (id "+id+")", course)), nil, nil
}

type DeleteTopicArgs struct {
	Class string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Topic string `json:"topic" jsonschema:"the topic id or name"`
}

func (tk *Toolkit) deleteTopic(ctx context.Context, req *mcp.CallToolRequest, args DeleteTopicArgs) (*mcp.CallToolResult, any, error) {
	const action = "delete the topic"

	if strings.TrimSpace(args.Topic) == "" {
		return errorResult("Give the topic to delete."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	topic, res, err := tk.resolveTopic(ctx, course, args.Topic)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	err = tk.Classroom.DeleteTopic(ctx, course.ID, topic.ID)

	if errors.Is(err, classroom.ErrFailedPrecondition) {
		return errorResult("The topic is already deleted."), nil, nil
	}

	if errors.Is(err, classroom.ErrNotFound) {
		return errorResult(fmt.Sprintf("%s has no topic %s any more.", course.Label(), topic.Label())), nil, nil
	}

	if err != nil {
		return writeFailure(ctx, action, err, "")
	}

	slog.InfoContext(ctx, "deleted topic through a tool", "course", course.ID, "topic", topic.ID)

	return toTextResult(deletedResult(tk, "the topic "+topic.Label(), course) + "The posts in the topic stay in the class without a topic.\n"), nil, nil
}

func deletedResult(tk *Toolkit, label string, course classroom.Course) string {
	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "Deleted %s from %s. %s\n", label, course.Label(), deletedNote)

	return b.String()
}
