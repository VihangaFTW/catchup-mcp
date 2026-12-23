package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/VihangaFTW/catchup-mcp/internal/dates"
	"github.com/VihangaFTW/catchup-mcp/internal/google"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolCreateCoursework   = "create_course_work"
	toolUpdateCoursework   = "update_course_work"
	toolCreateTopic        = "create_topic"
	toolCreateAnnouncement = "create_announcement"
	toolCreateRubric       = "create_course_work_rubric"
)

const (
	maxTitleRunes     = 3000
	maxTextRunes      = 30000
	maxMaterials      = 20
	dueDateTimeLayout = "2006-01-02 15:04"
)

const clientMadeNote = "Google lets Catchup change only coursework that Catchup created with the same sign-in app. Coursework made in Classroom itself must be changed in Classroom."

const draftNote = "It is a draft, so students do not see it yet. To publish it, use update_course_work with publish, or publish it in Classroom."

const licenseNote = "Rubrics need a Google Workspace for Education Plus license for the teacher and the class owner."

const (
	reasonProjectPermissionDenied = "ProjectPermissionDenied"
	reasonIneligibleForRubrics    = "UserIneligibleToModifyRubrics"
)

type CreateCourseworkArgs struct {
	Class        string   `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Title        string   `json:"title" jsonschema:"the title students see"`
	Description  string   `json:"description,omitempty" jsonschema:"the instructions for students"`
	WorkType     string   `json:"work_type,omitempty" jsonschema:"assignment, short_answer_question or multiple_choice_question. The default is assignment"`
	Choices      []string `json:"choices,omitempty" jsonschema:"the options of a multiple_choice_question, at least two"`
	MaxPoints    float64  `json:"max_points,omitempty" jsonschema:"the points the work is out of. Leave it out for ungraded work"`
	Due          string   `json:"due,omitempty" jsonschema:"the due date as YYYY-MM-DD or YYYY-MM-DD HH:MM in the user's timezone, or today. Without a time, work is due at 23:59. Leave it out for no due date"`
	Topic        string   `json:"topic,omitempty" jsonschema:"the topic id or name. It must exist already; use create_topic first for a new topic"`
	Links        []string `json:"links,omitempty" jsonschema:"web links to attach, each starting with http:// or https://"`
	DriveFileIDs []string `json:"drive_file_ids,omitempty" jsonschema:"Google Drive file ids to attach. Students can view them"`
	Publish      bool     `json:"publish,omitempty" jsonschema:"set to true only when the teacher asks to post the work to students now. Leave it out to create a draft"`
}

func (tk *Toolkit) createCoursework(ctx context.Context, req *mcp.CallToolRequest, args CreateCourseworkArgs) (*mcp.CallToolResult, any, error) {
	const action = "create the coursework"

	workType, ok := parseWorkType(args.WorkType)

	if !ok {
		return errorResult(fmt.Sprintf("The work type %q is not one Catchup knows. Use assignment, short_answer_question or multiple_choice_question.", args.WorkType)), nil, nil
	}

	if msg := checkTitle("coursework", args.Title); msg != "" {
		return errorResult(msg), nil, nil
	}

	if msg := checkDescription(args.Description); msg != "" {
		return errorResult(msg), nil, nil
	}

	choices := trimAll(args.Choices)

	switch {
	case workType == classroom.WorkMultipleChoice && len(choices) < 2:
		return errorResult("A multiple_choice_question needs at least two choices."), nil, nil
	case workType != classroom.WorkMultipleChoice && len(choices) > 0:
		return errorResult("Only a multiple_choice_question takes choices. Remove the choices or change the work type."), nil, nil
	}

	if args.MaxPoints < 0 {
		return errorResult("The points cannot be negative."), nil, nil
	}

	links, driveIDs, msg := checkAttachments(args.Links, args.DriveFileIDs)

	if msg != "" {
		return errorResult(msg), nil, nil
	}

	var due time.Time

	if strings.TrimSpace(args.Due) != "" {
		d, ok := tk.parseDue(args.Due)

		if !ok {
			return badDueResult(args.Due), nil, nil
		}

		due = d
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

	created, err := tk.Classroom.CreateCoursework(ctx, classroom.NewCoursework{
		CourseID:     course.ID,
		Title:        strings.TrimSpace(args.Title),
		Description:  args.Description,
		WorkType:     workType,
		Choices:      choices,
		MaxPoints:    args.MaxPoints,
		Due:          due,
		TopicID:      topic.ID,
		Links:        links,
		DriveFileIDs: driveIDs,
		Publish:      args.Publish,
	})

	if err != nil {
		return writeFailure(ctx, action, err, "")
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if created.State == classroom.WorkPublished {
		fmt.Fprintf(&b, "Posted %s to students in %s.\n", created.Label(), course.Label())
	} else {
		fmt.Fprintf(&b, "Created a draft %s in %s.\n", created.Label(), course.Label())
	}

	tk.writeCoursework(&b, created, topic.Name)

	if created.State != classroom.WorkPublished {
		b.WriteString("\n" + draftNote + "\n")
	}

	slog.InfoContext(ctx, "created coursework through a tool", "course", course.ID, "coursework", created.ID, "published", created.State == classroom.WorkPublished)

	return toTextResult(b.String()), nil, nil
}

type UpdateCourseworkArgs struct {
	Class        string   `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string   `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can change only coursework that it created"`
	Title        *string  `json:"title,omitempty" jsonschema:"a new title"`
	Description  *string  `json:"description,omitempty" jsonschema:"new instructions for students"`
	MaxPoints    *float64 `json:"max_points,omitempty" jsonschema:"new points. 0 makes the work ungraded"`
	Due          string   `json:"due,omitempty" jsonschema:"a new due date as YYYY-MM-DD or YYYY-MM-DD HH:MM in the user's timezone, or today"`
	Topic        string   `json:"topic,omitempty" jsonschema:"a new topic id or name, or none to remove the topic"`
	Publish      bool     `json:"publish,omitempty" jsonschema:"set to true only when the teacher asks to post the draft to students now"`
}

func (tk *Toolkit) updateCoursework(ctx context.Context, req *mcp.CallToolRequest, args UpdateCourseworkArgs) (*mcp.CallToolResult, any, error) {
	const action = "update the coursework"

	var change classroom.CourseworkChange

	if args.Title != nil {
		title := strings.TrimSpace(*args.Title)

		if msg := checkTitle("coursework", title); msg != "" {
			return errorResult(msg), nil, nil
		}

		change.Title = &title
	}

	if args.Description != nil {
		if msg := checkDescription(*args.Description); msg != "" {
			return errorResult(msg), nil, nil
		}

		change.Description = args.Description
	}

	if args.MaxPoints != nil {
		if *args.MaxPoints < 0 {
			return errorResult("The points cannot be negative."), nil, nil
		}

		change.MaxPoints = args.MaxPoints
	}

	if strings.TrimSpace(args.Due) != "" {
		due, ok := tk.parseDue(args.Due)

		if !ok {
			return badDueResult(args.Due), nil, nil
		}

		change.Due = &due
	}

	change.Publish = args.Publish

	topicQuery := strings.TrimSpace(args.Topic)

	if change.Empty() && topicQuery == "" {
		return errorResult("Nothing to change. Give at least one of title, description, max_points, due, topic or publish."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	var topicName string

	switch {
	case strings.EqualFold(topicQuery, "none"):
		empty := ""
		change.TopicID = &empty
	case topicQuery != "":
		topic, res, err := tk.resolveTopic(ctx, course, topicQuery)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		if res != nil {
			return res, nil, nil
		}

		change.TopicID = &topic.ID
		topicName = topic.Name
	}

	id := strings.TrimSpace(args.CourseworkID)

	updated, err := tk.Classroom.UpdateCoursework(ctx, course.ID, id, change)

	if errors.Is(err, classroom.ErrNotFound) {
		return errorResult(fmt.Sprintf("%s has no coursework with id %q. Use %s to find the id.", course.Label(), id, toolListCoursework)), nil, nil
	}

	if res := tk.deletedCoursework(ctx, course, id, err); res != nil {
		return res, nil, nil
	}

	if err != nil {
		return writeFailure(ctx, action, err, clientMadeNote)
	}

	if topicName == "" && updated.TopicID != "" {
		names, err := tk.topicNames(ctx, course.ID)

		if err == nil {
			topicName = names[updated.TopicID]
		}
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "Updated %s in %s.\n", updated.Label(), course.Label())

	tk.writeCoursework(&b, updated, topicName)

	if updated.State != classroom.WorkPublished {
		b.WriteString("\n" + draftNote + "\n")
	}

	slog.InfoContext(ctx, "updated coursework through a tool", "course", course.ID, "coursework", updated.ID)

	return toTextResult(b.String()), nil, nil
}

type CreateTopicArgs struct {
	Class string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Name  string `json:"name" jsonschema:"the topic name, such as 'Week 4 – Forces'"`
}

func (tk *Toolkit) createTopic(ctx context.Context, req *mcp.CallToolRequest, args CreateTopicArgs) (*mcp.CallToolResult, any, error) {
	const action = "create the topic"

	name := strings.TrimSpace(args.Name)

	if name == "" {
		return errorResult("The topic needs a name."), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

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
		if strings.EqualFold(t.Name, name) {
			return errorResult(fmt.Sprintf("%s already has the topic %s. Use it instead, or pick another name.", course.Label(), t.Label())), nil, nil
		}
	}

	topic, err := tk.Classroom.CreateTopic(ctx, course.ID, name)

	if errors.Is(err, classroom.ErrAlreadyExists) {
		return errorResult(fmt.Sprintf("%s already has a topic named %q. Use it instead, or pick another name.", course.Label(), name)), nil, nil
	}

	if err != nil {
		return writeFailure(ctx, action, err, "")
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "Created the topic %s in %s. Students see it once it has a published post.\n", topic.Label(), course.Label())

	slog.InfoContext(ctx, "created topic through a tool", "course", course.ID, "topic", topic.ID)

	return toTextResult(b.String()), nil, nil
}

type CreateAnnouncementArgs struct {
	Class        string   `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Text         string   `json:"text" jsonschema:"the announcement text"`
	Links        []string `json:"links,omitempty" jsonschema:"web links to attach, each starting with http:// or https://"`
	DriveFileIDs []string `json:"drive_file_ids,omitempty" jsonschema:"Google Drive file ids to attach. Students can view them"`
	Publish      bool     `json:"publish,omitempty" jsonschema:"set to true only when the teacher asks to post the announcement to students now. Leave it out to create a draft"`
}

func (tk *Toolkit) createAnnouncement(ctx context.Context, req *mcp.CallToolRequest, args CreateAnnouncementArgs) (*mcp.CallToolResult, any, error) {
	const action = "create the announcement"

	text := strings.TrimSpace(args.Text)

	if msg := checkAnnouncementText(text); msg != "" {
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

	post, err := tk.Classroom.CreateAnnouncement(ctx, classroom.NewAnnouncement{
		CourseID:     course.ID,
		Text:         text,
		Links:        links,
		DriveFileIDs: driveIDs,
		Publish:      args.Publish,
	})

	if err != nil {
		return writeFailure(ctx, action, err, "")
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if args.Publish {
		fmt.Fprintf(&b, "Posted %s to students in %s.\n", post.Label(), course.Label())
	} else {
		fmt.Fprintf(&b, "Created a draft %s in %s.\n", post.Label(), course.Label())
	}

	writeResources(&b, post.Resources)

	if post.Link != "" {
		fmt.Fprintf(&b, "Link: %s\n", post.Link)
	}

	if !args.Publish {
		b.WriteString("\n" + announcementDraftNote + "\n")
	}

	slog.InfoContext(ctx, "created announcement through a tool", "course", course.ID, "announcement", post.ID, "published", args.Publish)

	return toTextResult(b.String()), nil, nil
}

type RubricLevelArg struct {
	ID          string   `json:"id,omitempty" jsonschema:"only for update_course_work_rubric: the id of an existing level, from get_course_work_rubric. Leave it out for a new level"`
	Title       string   `json:"title,omitempty" jsonschema:"the level name, such as 'Excellent'. Required when the level has no points"`
	Description string   `json:"description,omitempty" jsonschema:"what work at this level looks like"`
	Points      *float64 `json:"points,omitempty" jsonschema:"the points for this level. Give points for every level of the rubric or for none, and use different points within one criterion"`
}

type RubricCriterionArg struct {
	ID          string           `json:"id,omitempty" jsonschema:"only for update_course_work_rubric: the id of an existing criterion, from get_course_work_rubric. Leave it out for a new criterion"`
	Title       string           `json:"title" jsonschema:"what the criterion judges, such as 'Working shown'"`
	Description string           `json:"description,omitempty" jsonschema:"more detail about the criterion"`
	Levels      []RubricLevelArg `json:"levels" jsonschema:"the levels of the criterion, at least one"`
}

type CreateRubricArgs struct {
	Class        string               `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	CourseworkID string               `json:"coursework_id" jsonschema:"the id of the coursework. Catchup can add a rubric only to coursework that it created"`
	Criteria     []RubricCriterionArg `json:"criteria" jsonschema:"the criteria of the rubric, at least one"`
}

func (tk *Toolkit) createRubric(ctx context.Context, req *mcp.CallToolRequest, args CreateRubricArgs) (*mcp.CallToolResult, any, error) {
	const action = "create the rubric"

	criteria, msg := checkCriteria(args.Criteria)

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

	id := strings.TrimSpace(args.CourseworkID)

	rubric, err := tk.Classroom.CreateRubric(ctx, course.ID, id, criteria)

	if errors.Is(err, classroom.ErrNotFound) {
		return errorResult(fmt.Sprintf("%s has no coursework with id %q. Use %s to find the id.", course.Label(), id, toolListCoursework)), nil, nil
	}

	if res := tk.deletedCoursework(ctx, course, id, err); res != nil {
		return res, nil, nil
	}

	if err != nil {
		return writeFailure(ctx, action, err, clientMadeNote+" "+licenseNote)
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "Added a rubric (id %s) with %d criteria to coursework id %s in %s.\n", rubric.ID, len(rubric.Criteria), id, course.Label())

	writeCriteria(&b, rubric.Criteria)

	slog.InfoContext(ctx, "created rubric through a tool", "course", course.ID, "coursework", id, "rubric", rubric.ID)

	return toTextResult(b.String()), nil, nil
}

func (tk *Toolkit) resolveTopic(ctx context.Context, course classroom.Course, query string) (classroom.Topic, *mcp.CallToolResult, error) {
	topics, err := tk.Classroom.ListTopics(ctx, course.ID)

	if err != nil {
		return classroom.Topic{}, nil, err
	}

	matches := classroom.MatchTopics(topics, query)

	if len(matches) == 1 {
		return matches[0], nil, nil
	}

	var b strings.Builder

	if len(matches) > 1 {
		fmt.Fprintf(&b, "Several topics in %s match %q. Ask the user which one they mean.\n", course.Label(), query)
	} else {
		fmt.Fprintf(&b, "No topic in %s matches %q. Use %s to add it, or pick one of these topics.\n", course.Label(), query, toolCreateTopic)
		matches = topics
	}

	for _, t := range matches {
		fmt.Fprintf(&b, "- %s\n", t.Label())
	}

	return classroom.Topic{}, errorResult(b.String()), nil
}

func (tk *Toolkit) parseDue(input string) (time.Time, bool) {
	input = strings.TrimSpace(input)
	loc := tk.Config.Location

	if t, err := time.ParseInLocation(dueDateTimeLayout, input, loc); err == nil {
		return t, true
	}

	r, err := dates.Parse(input, tk.Now(), loc, tk.Config.WeekStart)

	if err != nil || !r.From.Equal(r.To) {
		return time.Time{}, false
	}

	return time.Date(r.From.Year(), r.From.Month(), r.From.Day(), 23, 59, 0, 0, loc), true
}

func badDueResult(input string) *mcp.CallToolResult {
	return errorResult(fmt.Sprintf("The due date %q is not one day that Catchup knows. Use YYYY-MM-DD, YYYY-MM-DD HH:MM or today.", input))
}

func (tk *Toolkit) writeCoursework(b *strings.Builder, w classroom.Coursework, topicName string) {
	fmt.Fprintf(b, "Type: %s\n", w.WorkType.Label())

	if topicName != "" {
		fmt.Fprintf(b, "Topic: %s (id %s)\n", topicName, w.TopicID)
	} else {
		b.WriteString("Topic: none\n")
	}

	if w.Due.IsZero() {
		b.WriteString("Due: no due date\n")
	} else {
		fmt.Fprintf(b, "Due: %s\n", tk.dateTime(w.Due))
	}

	if w.MaxPoints == 0 {
		b.WriteString("Points: ungraded\n")
	} else {
		fmt.Fprintf(b, "Points: %s\n", strconv.FormatFloat(w.MaxPoints, 'f', -1, 64))
	}

	if len(w.Choices) > 0 {
		fmt.Fprintf(b, "Choices: %s\n", strings.Join(w.Choices, "; "))
	}

	writeResources(b, w.Resources)

	if w.Link != "" {
		fmt.Fprintf(b, "Link: %s\n", w.Link)
	}
}

func writeResources(b *strings.Builder, resources []classroom.Resource) {
	if len(resources) == 0 {
		return
	}

	fmt.Fprintf(b, "Attachments: %d\n", len(resources))

	for _, r := range resources {
		fmt.Fprintf(b, "- %s\n", r.Label())
	}
}

func writeFailure(ctx context.Context, action string, err error, permissionHint string) (*mcp.CallToolResult, any, error) {
	said := googleSaid(err)

	if apiErr, ok := errors.AsType[*google.APIError](err); ok {
		switch {
		case strings.Contains(apiErr.Message(), reasonProjectPermissionDenied):
			permissionHint = clientMadeNote
		case strings.Contains(apiErr.Message(), reasonIneligibleForRubrics):
			permissionHint = licenseNote
		}
	}

	switch {
	case errors.Is(err, classroom.ErrPermissionDenied):
		msg := fmt.Sprintf("Could not %s, because Google refused it.", action)

		if permissionHint != "" {
			msg += " " + permissionHint
		}

		return errorResult(msg + said), nil, nil
	case errors.Is(err, classroom.ErrInvalidArgument):
		return errorResult(fmt.Sprintf("Could not %s, because Google rejected a value.%s", action, said)), nil, nil
	}

	return failureToResponse(ctx, action, err)
}

func googleSaid(err error) string {
	if apiErr, ok := errors.AsType[*google.APIError](err); ok && apiErr.Message() != "" {
		return " Google said: " + apiErr.Message()
	}
	return ""
}

func parseWorkType(s string) (classroom.WorkType, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "_", "-", "_").Replace(s)

	switch s {
	case "", "assignment":
		return classroom.WorkAssignment, true
	case "short_answer_question", "short_answer", "question":
		return classroom.WorkShortAnswer, true
	case "multiple_choice_question", "multiple_choice":
		return classroom.WorkMultipleChoice, true
	}

	return "", false
}

func checkTitle(what, title string) string {
	title = strings.TrimSpace(title)

	switch {
	case title == "":
		return fmt.Sprintf("The %s needs a title.", what)
	case utf8.RuneCountInString(title) > maxTitleRunes:
		return fmt.Sprintf("The title is longer than %d characters. Shorten it.", maxTitleRunes)
	}

	return ""
}

func trimAll(items []string) []string {
	var out []string

	for _, s := range items {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}

	return out
}

func checkAttachments(links, driveFileIDs []string) ([]string, []string, string) {
	links = trimAll(links)
	driveFileIDs = trimAll(driveFileIDs)

	if len(links)+len(driveFileIDs) > maxMaterials {
		return nil, nil, fmt.Sprintf("Classroom allows at most %d attachments on one post.", maxMaterials)
	}

	for _, l := range links {
		u, err := url.Parse(l)

		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, nil, fmt.Sprintf("The link %q is not a web address. Each link must start with http:// or https://.", l)
		}
	}

	return links, driveFileIDs, ""
}

func checkCriteria(args []RubricCriterionArg) ([]classroom.Criterion, string) {
	if len(args) == 0 {
		return nil, "The rubric needs at least one criterion."
	}

	withPoints, withoutPoints := 0, 0

	criteria := make([]classroom.Criterion, 0, len(args))

	for i, c := range args {
		title := strings.TrimSpace(c.Title)

		if title == "" {
			return nil, fmt.Sprintf("Criterion %d needs a title.", i+1)
		}

		if len(c.Levels) == 0 {
			return nil, fmt.Sprintf("The criterion %q needs at least one level.", title)
		}

		seen := map[float64]bool{}
		crit := classroom.Criterion{ID: strings.TrimSpace(c.ID), Title: title, Description: strings.TrimSpace(c.Description)}

		for j, l := range c.Levels {
			level := classroom.Level{ID: strings.TrimSpace(l.ID), Title: strings.TrimSpace(l.Title), Description: strings.TrimSpace(l.Description), Points: l.Points}

			if level.Points == nil {
				withoutPoints++

				if level.Title == "" {
					return nil, fmt.Sprintf("Level %d of %q needs a title, because it has no points.", j+1, title)
				}
			} else {
				withPoints++

				if *level.Points < 0 {
					return nil, fmt.Sprintf("Level %d of %q has negative points.", j+1, title)
				}

				if seen[*level.Points] {
					return nil, fmt.Sprintf("Two levels of %q have the same points, %s. Each level of a criterion needs different points.", title, strconv.FormatFloat(*level.Points, 'f', -1, 64))
				}

				seen[*level.Points] = true
			}

			crit.Levels = append(crit.Levels, level)
		}

		criteria = append(criteria, crit)
	}

	if withPoints > 0 && withoutPoints > 0 {
		return nil, "Give points to every level of the rubric, or to none of them."
	}

	return criteria, ""
}

func levelLabel(l classroom.Level) string {
	label := l.Title

	if l.Points != nil {
		points := strconv.FormatFloat(*l.Points, 'f', -1, 64) + " points"

		if label == "" {
			label = points
		} else {
			label += ", " + points
		}
	}

	if l.Description != "" {
		label += ": " + l.Description
	}

	return label
}
