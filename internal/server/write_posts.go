package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolUpdateAnnouncement = "update_announcement"
	toolCreateMaterial     = "create_material"
	toolUpdateMaterial     = "update_material"
	toolDeleteMaterial     = "delete_material"
	toolUpdateTopic        = "update_topic"
)

const (
	announcementDraftNote = "It is a draft, so students do not see it yet. To publish it, use " + toolUpdateAnnouncement + " with publish, or publish it in Classroom."
	materialDraftNote     = "It is a draft, so students do not see it yet. To publish it, use " + toolUpdateMaterial + " with publish, or publish it in Classroom."
)

const (
	announcementMadeNote = "Google lets Catchup change only announcements that Catchup created with the same sign-in app. Change other announcements in Classroom."
	materialMadeNote     = "Google lets Catchup change only material that Catchup created with the same sign-in app. Change other material in Classroom."
	topicMadeNote        = "Google lets Catchup rename only topics that Catchup created with the same sign-in app. Rename other topics in Classroom."
)

type UpdateAnnouncementArgs struct {
	Class          string  `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	AnnouncementID string  `json:"announcement_id" jsonschema:"the id of the announcement. Catchup can change only announcements that it created"`
	Text           *string `json:"text,omitempty" jsonschema:"new text, which replaces the whole announcement text"`
	Publish        bool    `json:"publish,omitempty" jsonschema:"set to true only when the teacher asks to post the draft to students now"`
}

func (tk *Toolkit) updateAnnouncement(ctx context.Context, req *mcp.CallToolRequest, args UpdateAnnouncementArgs) (*mcp.CallToolResult, any, error) {
	const action = "update the announcement"

	id := strings.TrimSpace(args.AnnouncementID)

	if id == "" {
		return errorResult("Give the id of the announcement to change."), nil, nil
	}

	change := classroom.AnnouncementChange{Publish: args.Publish}

	if args.Text != nil {
		text := strings.TrimSpace(*args.Text)

		if msg := checkAnnouncementText(text); msg != "" {
			return errorResult(msg), nil, nil
		}

		change.Text = &text
	}

	if change.Empty() {
		return errorResult("Nothing to change. Give text or publish."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	post, err := tk.Classroom.UpdateAnnouncement(ctx, course.ID, id, change)

	if err != nil {
		return postWriteFailure(ctx, action, err, course, classroom.PostAnnouncement, id, announcementMadeNote)
	}

	slog.InfoContext(ctx, "updated announcement through a tool", "course", course.ID, "announcement", post.ID, "published", args.Publish)

	return toTextResult(tk.postResult("Updated", post, course, "", announcementDraftNote)), nil, nil
}

type CreateMaterialArgs struct {
	Class        string   `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Title        string   `json:"title" jsonschema:"the title students see"`
	Description  string   `json:"description,omitempty" jsonschema:"text that tells students what the material is for"`
	Topic        string   `json:"topic,omitempty" jsonschema:"the topic id or name. It must exist already; use create_topic first for a new topic"`
	Links        []string `json:"links,omitempty" jsonschema:"web links to attach, each starting with http:// or https://"`
	DriveFileIDs []string `json:"drive_file_ids,omitempty" jsonschema:"Google Drive file ids to attach. Students can view them"`
	Publish      bool     `json:"publish,omitempty" jsonschema:"set to true only when the teacher asks to post the material to students now. Leave it out to create a draft"`
}

func (tk *Toolkit) createMaterial(ctx context.Context, req *mcp.CallToolRequest, args CreateMaterialArgs) (*mcp.CallToolResult, any, error) {
	const action = "create the material"

	if msg := checkTitle("material", args.Title); msg != "" {
		return errorResult(msg), nil, nil
	}

	if msg := checkDescription(args.Description); msg != "" {
		return errorResult(msg), nil, nil
	}

	links, driveIDs, msg := checkAttachments(args.Links, args.DriveFileIDs)

	if msg != "" {
		return errorResult(msg), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	var topic classroom.Topic

	if strings.TrimSpace(args.Topic) != "" {
		topic, res, err = tk.resolveTopic(ctx, course, args.Topic)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		if res != nil {
			return res, nil, nil
		}
	}

	post, err := tk.Classroom.CreateMaterial(ctx, classroom.NewMaterial{
		CourseID:     course.ID,
		Title:        strings.TrimSpace(args.Title),
		Description:  args.Description,
		TopicID:      topic.ID,
		Links:        links,
		DriveFileIDs: driveIDs,
		Publish:      args.Publish,
	})

	if err != nil {
		return writeFailure(ctx, action, err, "")
	}

	verb := "Created a draft"

	if post.State == classroom.WorkPublished {
		verb = "Posted to students"
	}

	slog.InfoContext(ctx, "created material through a tool", "course", course.ID, "material", post.ID, "published", post.State == classroom.WorkPublished)

	return toTextResult(tk.postResult(verb, post, course, topic.Name, materialDraftNote)), nil, nil
}

type UpdateMaterialArgs struct {
	Class       string  `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	MaterialID  string  `json:"material_id" jsonschema:"the id of the material. Catchup can change only material that it created"`
	Title       *string `json:"title,omitempty" jsonschema:"a new title"`
	Description *string `json:"description,omitempty" jsonschema:"new text, which replaces the whole description"`
	Topic       string  `json:"topic,omitempty" jsonschema:"a new topic id or name, or none to remove the topic"`
	Publish     bool    `json:"publish,omitempty" jsonschema:"set to true only when the teacher asks to post the draft to students now"`
}

func (tk *Toolkit) updateMaterial(ctx context.Context, req *mcp.CallToolRequest, args UpdateMaterialArgs) (*mcp.CallToolResult, any, error) {
	const action = "update the material"

	id := strings.TrimSpace(args.MaterialID)

	if id == "" {
		return errorResult("Give the id of the material to change."), nil, nil
	}

	change := classroom.MaterialChange{Description: args.Description, Publish: args.Publish}

	if args.Title != nil {
		title := strings.TrimSpace(*args.Title)

		if msg := checkTitle("material", title); msg != "" {
			return errorResult(msg), nil, nil
		}

		change.Title = &title
	}

	if args.Description != nil {
		if msg := checkDescription(*args.Description); msg != "" {
			return errorResult(msg), nil, nil
		}
	}

	topicQuery := strings.TrimSpace(args.Topic)

	if change.Empty() && topicQuery == "" {
		return errorResult("Nothing to change. Give at least one of title, description, topic or publish."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	switch {
	case strings.EqualFold(topicQuery, "none"):
		change.TopicID = new("")
	case topicQuery != "":
		topic, res, err := tk.resolveTopic(ctx, course, topicQuery)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		if res != nil {
			return res, nil, nil
		}

		change.TopicID = &topic.ID
	}

	post, err := tk.Classroom.UpdateMaterial(ctx, course.ID, id, change)

	if err != nil {
		return postWriteFailure(ctx, action, err, course, classroom.PostMaterial, id, materialMadeNote)
	}

	topicName, err := tk.postTopicName(ctx, course, post)

	if err != nil {
		slog.WarnContext(ctx, "cannot name the topic of the updated material", "course", course.ID, "topic", post.TopicID, "err", err)
		topicName = "unknown name"
	}

	slog.InfoContext(ctx, "updated material through a tool", "course", course.ID, "material", post.ID)

	return toTextResult(tk.postResult("Updated", post, course, topicName, materialDraftNote)), nil, nil
}

type DeleteMaterialArgs struct {
	Class      string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	MaterialID string `json:"material_id" jsonschema:"the id of the material. Catchup can delete only material that it created"`
}

func (tk *Toolkit) deleteMaterial(ctx context.Context, req *mcp.CallToolRequest, args DeleteMaterialArgs) (*mcp.CallToolResult, any, error) {
	const action = "delete the material"

	id := strings.TrimSpace(args.MaterialID)

	if id == "" {
		return errorResult("Give the id of the material to delete."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	label := "material id " + id

	if p, err := tk.Classroom.GetMaterial(ctx, course.ID, id); err == nil {
		label = p.Label()
	}

	if err := tk.Classroom.DeleteMaterial(ctx, course.ID, id); err != nil {
		return postWriteFailure(ctx, action, err, course, classroom.PostMaterial, id, materialMadeNote)
	}

	slog.InfoContext(ctx, "deleted material through a tool", "course", course.ID, "material", id)

	return toTextResult(deletedResult(tk, label, course)), nil, nil
}

type UpdateTopicArgs struct {
	Class string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Topic string `json:"topic" jsonschema:"the id or the current name of the topic"`
	Name  string `json:"name" jsonschema:"the new name of the topic"`
}

func (tk *Toolkit) updateTopic(ctx context.Context, req *mcp.CallToolRequest, args UpdateTopicArgs) (*mcp.CallToolResult, any, error) {
	const action = "rename the topic"

	name := strings.TrimSpace(args.Name)

	if strings.TrimSpace(args.Topic) == "" || name == "" {
		return errorResult("Give the topic to rename and its new name."), nil, nil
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

	existing, err := tk.Classroom.ListTopics(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	for _, t := range existing {
		if t.ID != topic.ID && strings.EqualFold(t.Name, name) {
			return errorResult(fmt.Sprintf("%s already has the topic %s. Pick another name.", course.Label(), t.Label())), nil, nil
		}
	}

	updated, err := tk.Classroom.UpdateTopic(ctx, course.ID, topic.ID, name)

	switch {
	case errors.Is(err, classroom.ErrFailedPrecondition), errors.Is(err, classroom.ErrAlreadyExists):
		return errorResult(fmt.Sprintf("%s already has a topic named %q. Pick another name.", course.Label(), name)), nil, nil
	case errors.Is(err, classroom.ErrNotFound):
		return errorResult(fmt.Sprintf("%s has no topic %s any more.", course.Label(), topic.Label())), nil, nil
	case err != nil:
		return writeFailure(ctx, action, err, topicMadeNote)
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "Renamed the topic %q to %s in %s.\n", topic.Name, updated.Label(), course.Label())

	slog.InfoContext(ctx, "renamed topic through a tool", "course", course.ID, "topic", topic.ID)

	return toTextResult(b.String()), nil, nil
}

func (tk *Toolkit) postResult(verb string, p classroom.Post, course classroom.Course, topicName, draftNote string) string {
	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "%s: %s in %s.\n", verb, p.Label(), course.Label())

	writePostDetails(&b, p, topicName)

	if p.State != classroom.WorkPublished {
		b.WriteString("\n" + draftNote + "\n")
	}

	return b.String()
}

func postWriteFailure(ctx context.Context, action string, err error, course classroom.Course, kind classroom.PostKind, id, permissionHint string) (*mcp.CallToolResult, any, error) {
	switch {
	case errors.Is(err, classroom.ErrFailedPrecondition):
		return errorResult(fmt.Sprintf("The %s is already deleted.", kind)), nil, nil
	case errors.Is(err, classroom.ErrNotFound):
		return noPostResult(course, kind, id), nil, nil
	}

	return writeFailure(ctx, action, err, permissionHint)
}

func checkAnnouncementText(text string) string {
	switch {
	case text == "":
		return "The announcement needs text."
	case utf8.RuneCountInString(text) > maxTextRunes:
		return fmt.Sprintf("The text is longer than %d characters. Shorten it.", maxTextRunes)
	}

	return ""
}

func checkDescription(description string) string {
	if utf8.RuneCountInString(description) > maxTextRunes {
		return fmt.Sprintf("The description is longer than %d characters. Shorten it.", maxTextRunes)
	}

	return ""
}
