package server

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/VihangaFTW/catchup-mcp/internal/dates"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const toolMissingSubmissions = "missing_submissions"

const defaultMissingRange = "last 14 days"

type MissingSubmissionsArgs struct {
	Class      string `json:"class,omitempty" jsonschema:"the class id, or words from the class name and section. Leave it out to check every active class"`
	Coursework string `json:"coursework,omitempty" jsonschema:"the coursework id, or words from its title. Leave it out to check the coursework due in the last 14 days"`
	Due        string `json:"due,omitempty" jsonschema:"when the coursework is due: YYYY-MM-DD, today, yesterday, this week, last week, next week, this month, last month, last N days, last N weeks, or two of these joined by ' to '"`
	Cursor     string `json:"cursor,omitempty" jsonschema:"the cursor from the end of the previous result, to see the next part"`
}

type outstandingItem struct {
	course classroom.Course
	work   classroom.Coursework
}

type studentWork struct {
	student classroom.Student
	items   []outstandingItem
}

func (tk *Toolkit) missingSubmissions(ctx context.Context, req *mcp.CallToolRequest, args MissingSubmissionsArgs) (*mcp.CallToolResult, any, error) {
	const action = "find the missing submissions"

	key := args
	key.Cursor = ""

	offset, err := pageOffset(toolMissingSubmissions, key, args.Cursor)

	if err != nil {
		return badCursorResult(toolMissingSubmissions)
	}

	now := tk.Now()

	dueInput := strings.TrimSpace(args.Due)

	if dueInput == "" && strings.TrimSpace(args.Coursework) == "" {
		dueInput = defaultMissingRange
	}

	var due *dates.Range

	if dueInput != "" {
		r, err := dates.Parse(dueInput, now, tk.Config.Location, tk.Config.WeekStart)

		if err != nil {
			return errorResult(fmt.Sprintf("The due date %q is not one Catchup knows. Use %s.", args.Due, dates.Forms)), nil, nil
		}

		due = &r
	}

	courses, res, err := tk.classesInScope(ctx, args.Class)

	if err != nil {
		return failureToResponse(ctx, action, err)
	}

	if res != nil {
		return res, nil, nil
	}

	byStudent := map[string]*studentWork{}
	checked := 0
	submissions := 0

	for _, course := range courses {
		work, err := tk.Classroom.ListCoursework(ctx, course.ID)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		if args.Coursework != "" {
			work = classroom.MatchCoursework(work, args.Coursework)
		}

		if due != nil {
			work = slices.DeleteFunc(work, func(w classroom.Coursework) bool { return w.Due.IsZero() || !due.Contains(w.Due) })
		}

		if len(work) == 0 {
			continue
		}

		roster, err := tk.Classroom.ListStudents(ctx, course.ID)

		if err != nil {
			return failureToResponse(ctx, action, err)
		}

		names := make(map[string]classroom.Student, len(roster))

		for _, s := range roster {
			names[s.UserID] = s
		}

		for _, w := range work {
			subs, err := tk.Classroom.ListSubmissions(ctx, course.ID, w.ID)

			if err != nil {
				return failureToResponse(ctx, action, err)
			}

			checked++
			submissions += len(subs)

			for _, s := range subs {
				if !s.Outstanding() {
					continue
				}

				sw, ok := byStudent[s.UserID]

				if !ok {
					student, known := names[s.UserID]

					if !known {
						student = classroom.Student{UserID: s.UserID}
					}

					sw = &studentWork{student: student}
					byStudent[s.UserID] = sw
				}

				sw.items = append(sw.items, outstandingItem{course: course, work: w})
			}
		}
	}

	students := make([]*studentWork, 0, len(byStudent))

	for _, sw := range byStudent {
		students = append(students, sw)
	}

	slices.SortFunc(students, func(a, b *studentWork) int {
		if c := cmp.Compare(len(b.items), len(a.items)); c != 0 {
			return c
		}
		return cmp.Compare(a.student.Label(), b.student.Label())
	})

	var b strings.Builder

	b.WriteString(today(tk.Now(), tk.Config.Location))
	b.WriteString("\n\n")

	scope := fmt.Sprintf("Checked %d coursework items in %d classes", checked, len(courses))

	if args.Coursework != "" {
		scope += fmt.Sprintf(" that match %q", args.Coursework)
	}

	if due != nil {
		scope += ", due " + due.String()
	}

	b.WriteString(scope + ".\n")

	switch {
	case checked == 0:
		b.WriteString("No coursework matches, so there is nothing to check. Try a wider due range or other words.\n")
	case submissions == 0:
		b.WriteString("This coursework has no student submissions, so there is nothing outstanding. The class may have no students yet, or the work is assigned to nobody.\n")
	case len(students) == 0:
		b.WriteString("Every student has turned in this work or got it back from the teacher.\n")
	default:
		fmt.Fprintf(&b, "Students with outstanding work: %d, most outstanding first\n", len(students))

		entries := make([]entry, 0, len(students))

		for _, sw := range students {
			var e strings.Builder

			fmt.Fprintf(&e, "- %s: %d outstanding\n", sw.student.Label(), len(sw.items))

			for _, it := range sw.items {
				fmt.Fprintf(&e, "  - %s in %s, %s, %s\n", it.work.Label(), it.course.Label(), tk.duePhrase(it.work.Due), dueState(it.work, tk.Now()))
			}

			entries = append(entries, entry{text: e.String()})
		}

		writePage(&b, toolMissingSubmissions, key, offset, entries)
	}

	slog.DebugContext(ctx, "found missing submissions", "classes", len(courses), "coursework", checked, "students", len(students), "offset", offset)

	return toTextResult(b.String()), nil, nil
}

func dueState(w classroom.Coursework, now time.Time) string {
	switch {
	case w.Due.IsZero():
		return "no due date"
	case now.After(w.Due):
		return "past due"
	}
	return "not yet due"
}
