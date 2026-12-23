package server

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const toolListStudents = "list_students"

type ListStudentsArgs struct {
	Class  string `json:"class" jsonschema:"the class id, or words from the class name and section, such as 'physics a2'"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor from the end of the previous result, to see the next part"`
}

func (tk *Toolkit) listStudents(ctx context.Context, req *mcp.CallToolRequest, args ListStudentsArgs) (*mcp.CallToolResult, any, error) {
	const action = "list the students"

	key := args
	key.Cursor = ""

	offset, err := pageOffset(toolListStudents, key, args.Cursor)

	if err != nil {
		return badCursorResult(toolListStudents)
	}

	course, res, err := tk.resolveClass(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	students, err := tk.Classroom.ListStudents(ctx, course.ID)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	slices.SortFunc(students, compareStudents)

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	if len(students) == 0 {
		fmt.Fprintf(&b, "%s has no students. Students who have not accepted their invitation are not in this list.\n", course.Label())
		return toTextResult(b.String()), nil, nil
	}

	fmt.Fprintf(&b, "Students in %s: %d, by name\n", course.Label(), len(students))

	entries := make([]entry, 0, len(students))

	for _, s := range students {
		entries = append(entries, entry{text: fmt.Sprintf("- %s\n", studentLabel(s))})
	}

	writePage(&b, toolListStudents, key, offset, entries)

	slog.DebugContext(ctx, "listed students", "course", course.ID, "students", len(students), "offset", offset)

	return toTextResult(b.String()), nil, nil
}

func compareStudents(a, b classroom.Student) int {
	return cmp.Or(
		cmp.Compare(strings.ToLower(a.Label()), strings.ToLower(b.Label())),
		cmp.Compare(a.UserID, b.UserID),
	)
}

func studentLabel(s classroom.Student) string {
	if s.Name == "" {
		return s.Label()
	}
	return fmt.Sprintf("%s (student id %s)", s.Name, s.UserID)
}
