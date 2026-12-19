package server

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const toolSearchResources = "search_resources"

type SearchResourcesArgs struct {
	Query  string `json:"query" jsonschema:"words to find in the post title, the attachment titles, the topic name or the post text, such as 'moments cheatsheet'"`
	Class  string `json:"class,omitempty" jsonschema:"the class id, or words from the class name and section. Leave it out to search every active class"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor from the end of the previous result, to see the next part"`
}

type searchHit struct {
	course classroom.Course
	post   classroom.Post
	topic  string
	rank   classroom.Rank
}

func (tk *Toolkit) searchResources(ctx context.Context, req *mcp.CallToolRequest, args SearchResourcesArgs) (*mcp.CallToolResult, any, error) {
	const action = "search the resources"

	key := args
	key.Cursor = ""

	offset, err := pageOffset(toolSearchResources, key, args.Cursor)

	if err != nil {
		return badCursorResult(toolSearchResources)
	}

	tokens := classroom.QueryTokens(args.Query)

	if len(tokens) == 0 {
		return errorResult("The query has no words to search for. Give words from a title, a topic or a post, such as 'moments cheatsheet'."), nil, nil
	}

	courses, res, err := tk.classesInScope(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	var hits []searchHit

	for _, course := range courses {
		topics, err := tk.topicNames(ctx, course.ID)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		posts, err := tk.classwork(ctx, course.ID)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		announcements, err := tk.Classroom.ListAnnouncements(ctx, course.ID)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		for _, p := range append(posts, announcements...) {
			topic := topics[p.TopicID]

			if rank, ok := classroom.MatchPost(p, topic, tokens); ok {
				hits = append(hits, searchHit{course: course, post: p, topic: topic, rank: rank})
			}
		}
	}

	slices.SortStableFunc(hits, func(a, b searchHit) int {
		if a.rank != b.rank {
			return int(a.rank - b.rank)
		}
		return b.post.Posted().Compare(a.post.Posted())
	})

	var entries []entry

	for _, h := range hits {
		where := fmt.Sprintf("%s, %s, posted %s", h.course.Label(), topicName(h.topic), tk.date(h.post.Posted()))

		if h.post.Link != "" {
			where += ": " + h.post.Link
		}

		if len(h.post.Resources) == 0 {
			entries = append(entries, entry{text: fmt.Sprintf("- %s with no attachments\n  in %s\n", h.post.Label(), where)})
			continue
		}

		place := fmt.Sprintf("  in %s, %s", h.post.Label(), where)

		for _, r := range h.post.Resources {
			entries = append(entries, entry{text: fmt.Sprintf("- %s\n%s\n", r.Label(), place), drive: r.DriveFileID != ""})
		}
	}

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if len(entries) == 0 {
		fmt.Fprintf(&b, "Nothing in %d classes matches %q.\n", len(courses), args.Query)
	} else {
		fmt.Fprintf(&b, "Resources that match %q: %d in %d posts, best match first\n", args.Query, len(entries), len(hits))
		writePage(&b, toolSearchResources, key, offset, entries)
	}

	slog.DebugContext(ctx, "searched resources", "classes", len(courses), "posts", len(hits), "resources", len(entries), "offset", offset)

	return toTextResult(b.String()), nil, nil
}

func topicName(name string) string {
	if name == "" {
		return "no topic"
	}
	return "topic " + name
}
