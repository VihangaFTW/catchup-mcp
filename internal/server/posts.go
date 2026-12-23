package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	toolListPosts = "list_posts"
	toolGetPost   = "get_post"
)

type ListPostsArgs struct {
	Class  string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Kind   string `json:"kind,omitempty" jsonschema:"announcement, material or coursework. Leave it out for every kind"`
	Drafts bool   `json:"drafts,omitempty" jsonschema:"set to true to list the drafts and scheduled posts that students do not see yet, instead of the published posts"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor from the end of the previous result, to see the next part"`
}

func (tk *Toolkit) listPosts(ctx context.Context, req *mcp.CallToolRequest, args ListPostsArgs) (*mcp.CallToolResult, any, error) {
	const action = "list the posts"

	key := args
	key.Cursor = ""

	offset, err := pageOffset(toolListPosts, key, args.Cursor)

	if err != nil {
		return badCursorResult(toolListPosts)
	}

	kind, ok := parsePostKind(args.Kind)

	if !ok {
		return badKindResult(args.Kind), nil, nil
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	posts, err := tk.posts(ctx, course.ID, kind, args.Drafts)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	topics, err := tk.topicNames(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	slices.SortStableFunc(posts, func(a, b classroom.Post) int { return b.Posted().Compare(a.Posted()) })

	what := "posts"

	if kind != "" {
		what = "posts of the kind " + string(kind)
	}

	state := "published"

	if args.Drafts {
		state = "draft"
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if len(posts) == 0 {
		fmt.Fprintf(&b, "%s has no %s %s.\n", course.Label(), state, what)
		return toTextResult(b.String()), nil, nil
	}

	fmt.Fprintf(&b, "%s has %d %s %s, newest first. Use %s with a kind and an id for the full text and the attachments.\n", course.Label(), len(posts), state, what, toolGetPost)

	entries := make([]entry, 0, len(posts))

	for _, p := range posts {
		entries = append(entries, entry{text: tk.postLine(p, topics)})
	}

	writePage(&b, toolListPosts, key, offset, entries)

	slog.DebugContext(ctx, "listed posts", "course", course.ID, "kind", kind, "drafts", args.Drafts, "posts", len(posts), "offset", offset)

	return toTextResult(b.String()), nil, nil
}

func (tk *Toolkit) posts(ctx context.Context, courseID string, kind classroom.PostKind, drafts bool) ([]classroom.Post, error) {
	if drafts {
		posts, err := tk.Classroom.ListDrafts(ctx, courseID)

		if err != nil {
			return nil, err
		}

		return slices.DeleteFunc(posts, func(p classroom.Post) bool { return kind != "" && p.Kind != kind }), nil
	}

	var posts []classroom.Post

	if kind == "" || kind == classroom.PostCoursework {
		work, err := tk.Classroom.ListCoursework(ctx, courseID)

		if err != nil {
			return nil, err
		}

		for _, w := range work {
			posts = append(posts, w.Post())
		}
	}

	if kind == "" || kind == classroom.PostMaterial {
		materials, err := tk.Classroom.ListMaterials(ctx, courseID)

		if err != nil {
			return nil, err
		}

		posts = append(posts, materials...)
	}

	if kind == "" || kind == classroom.PostAnnouncement {
		announcements, err := tk.Classroom.ListAnnouncements(ctx, courseID)

		if err != nil {
			return nil, err
		}

		posts = append(posts, announcements...)
	}

	return posts, nil
}

func (tk *Toolkit) postLine(p classroom.Post, topics map[string]string) string {
	parts := []string{tk.postedPhrase(p)}

	if p.Kind != classroom.PostAnnouncement {
		parts = append(parts, topicPhrase(p.TopicID, topics))
	}

	if p.Kind == classroom.PostCoursework {
		parts = append(parts, tk.duePhrase(p.Due))
	}

	if n := len(p.Resources); n > 0 {
		parts = append(parts, fmt.Sprintf("attachments: %d", n))
	}

	return fmt.Sprintf("- %s: %s\n", p.Label(), strings.Join(parts, ", "))
}

func (tk *Toolkit) postedPhrase(p classroom.Post) string {
	switch {
	case p.State != classroom.WorkDraft:
		return "posted " + tk.date(p.Posted())
	case !p.Scheduled.IsZero():
		return "scheduled for " + tk.dateTime(p.Scheduled)
	}
	return "draft created " + tk.date(p.Created)
}

type GetPostArgs struct {
	Class  string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Kind   string `json:"kind" jsonschema:"announcement, material or coursework"`
	PostID string `json:"post_id" jsonschema:"the id of the post, from list_posts"`
}

func (tk *Toolkit) getPost(ctx context.Context, req *mcp.CallToolRequest, args GetPostArgs) (*mcp.CallToolResult, any, error) {
	const action = "get the post"

	kind, ok := parsePostKind(args.Kind)

	if !ok || kind == "" {
		return badKindResult(args.Kind), nil, nil
	}

	id := strings.TrimSpace(args.PostID)

	if id == "" {
		return errorResult("Give the id of the post."), nil, nil
	}

	if kind == classroom.PostCoursework {
		return tk.getCoursework(ctx, req, GetCourseworkArgs{Class: args.Class, CourseworkID: id})
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	get := tk.Classroom.GetAnnouncement

	if kind == classroom.PostMaterial {
		get = tk.Classroom.GetMaterial
	}

	p, err := get(ctx, course.ID, id)

	if errors.Is(err, classroom.ErrNotFound) {
		return noPostResult(course, kind, id), nil, nil
	}

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	topicName, err := tk.postTopicName(ctx, course, p)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "%s\n", p.Label())
	fmt.Fprintf(&b, "Class: %s\n", course.Label())
	fmt.Fprintf(&b, "State: %s\n", strings.ToLower(string(p.State)))

	if p.State == classroom.WorkDraft {
		fmt.Fprintf(&b, "Created: %s\n", tk.dateTime(p.Created))

		if !p.Scheduled.IsZero() {
			fmt.Fprintf(&b, "Scheduled for: %s\n", tk.dateTime(p.Scheduled))
		}
	} else {
		fmt.Fprintf(&b, "Posted: %s\n", tk.dateTime(p.Posted()))
	}

	writePostDetails(&b, p, topicName)

	if p.Description != "" {
		fmt.Fprintf(&b, "\nText:\n%s\n", p.Description)
	}

	if p.HasDriveFile() {
		b.WriteString("\n" + driveNote)
	}

	slog.DebugContext(ctx, "got post", "course", course.ID, "kind", kind, "post", p.ID)

	return toTextResult(b.String()), nil, nil
}

func (tk *Toolkit) postTopicName(ctx context.Context, course classroom.Course, p classroom.Post) (string, error) {
	if p.TopicID == "" {
		return "", nil
	}

	names, err := tk.topicNames(ctx, course.ID)

	if err != nil {
		return "", err
	}

	return names[p.TopicID], nil
}

func writePostDetails(b *strings.Builder, p classroom.Post, topicName string) {
	if p.Kind != classroom.PostAnnouncement {
		if topicName != "" {
			fmt.Fprintf(b, "Topic: %s (id %s)\n", topicName, p.TopicID)
		} else {
			b.WriteString("Topic: none\n")
		}
	}

	writeResources(b, p.Resources)

	if p.Link != "" {
		fmt.Fprintf(b, "Link: %s\n", p.Link)
	}
}

func parsePostKind(s string) (classroom.PostKind, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "all":
		return "", true
	case "announcement", "announcements":
		return classroom.PostAnnouncement, true
	case "material", "materials":
		return classroom.PostMaterial, true
	case "coursework", "course_work", "course work":
		return classroom.PostCoursework, true
	}
	return "", false
}

func badKindResult(input string) *mcp.CallToolResult {
	return errorResult(fmt.Sprintf("The kind %q is not one Catchup knows. Use announcement, material or coursework.", input))
}

func noPostResult(course classroom.Course, kind classroom.PostKind, id string) *mcp.CallToolResult {
	return errorResult(fmt.Sprintf("%s has no %s with id %q. Use %s to find the id. For a draft, call it with drafts.", course.Label(), kind, id, toolListPosts))
}
