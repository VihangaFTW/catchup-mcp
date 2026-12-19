package server

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
	"github.com/VihangaFTW/catchup-mcp/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var demoNow = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func demoToolkit(cls classroom.Classroom) *Toolkit {
	return &Toolkit{
		Classroom: cls,
		Config:    config.Config{Role: classroom.RoleTeacher, Location: time.UTC, WeekStart: time.Monday},
		Now:       func() time.Time { return demoNow },
	}
}

func resultText(t *testing.T, res *mcp.CallToolResult, err error) string {
	t.Helper()

	if err != nil {
		t.Fatalf("the tool failed: %v", err)
	}

	if res == nil || len(res.Content) != 1 {
		t.Fatalf("got result %+v, want one text block", res)
	}

	text, ok := res.Content[0].(*mcp.TextContent)

	if !ok {
		t.Fatalf("got %T, want *mcp.TextContent", res.Content[0])
	}

	return text.Text
}

func checkText(t *testing.T, got string, want, notWant []string) {
	t.Helper()

	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("want the result to contain %q, got:\n%s", w, got)
		}
	}

	for _, nw := range notWant {
		if strings.Contains(got, nw) {
			t.Errorf("want the result not to contain %q, got:\n%s", nw, got)
		}
	}
}

func TestListTopicsOrder(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))

	res, _, err := tk.listTopics(context.Background(), nil, ListTopicsArgs{Course: "physics a2"})
	got := resultText(t, res, err)

	order := regexp.MustCompile(`(?s)Week 1.*Week 2.*Week 3.*Revision`)

	if !order.MatchString(got) {
		t.Errorf("want the topics in course order, got:\n%s", got)
	}

	checkText(t, got, []string{"Week 1 – Mechanics (id 5001): 3 posts"}, nil)
}

func TestListCoursework(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))

	res, _, err := tk.listCoursework(context.Background(), nil, ListCourseworkArgs{Class: "physics a2"})
	got := resultText(t, res, err)

	checkText(t, got,
		[]string{"Published coursework in Physics, Batch A2 (id 1001): 5", "Circuit lab report (id 7003): assignment, topic Week 3 – Electricity"},
		[]string{"Draft: magnetism quiz", "more results"})
}

func TestGetCoursework(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.getCoursework(ctx, nil, GetCourseworkArgs{Class: "1001", CourseworkID: "7001"})
	got := resultText(t, res, err)

	checkText(t, got, []string{"Points: 20", "Drive file id demo-drive-7001", driveNote}, nil)

	res, _, err = tk.getCoursework(ctx, nil, GetCourseworkArgs{Class: "1001", CourseworkID: "nope"})
	got = resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for an unknown id")
	}

	checkText(t, got, []string{`no coursework with id "nope"`}, nil)
}

func TestSearchResources(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.searchResources(ctx, nil, SearchResourcesArgs{Query: "moments cheatsheets"})
	got := resultText(t, res, err)

	checkText(t, got, []string{"Moments cheatsheet (scanned).pdf", "Drive file id demo-drive-8001", driveNote}, []string{"Moments problem sheet"})

	res, _, err = tk.searchResources(ctx, nil, SearchResourcesArgs{Query: "moment"})
	got = resultText(t, res, err)

	first := strings.Index(got, "Moments cheatsheet")
	second := strings.Index(got, "Moments problem sheet")

	if first < 0 || second < 0 || first > second {
		t.Errorf("want the newer title match first, got:\n%s", got)
	}

	checkText(t, got, []string{`coursework "Moments problem sheet" (id 7102) with no attachments`}, nil)

	res, _, err = tk.searchResources(ctx, nil, SearchResourcesArgs{Query: "past paper", Class: "physics a2"})
	got = resultText(t, res, err)

	checkText(t, got, []string{"Resources that match \"past paper\": 2 in 1 posts", "Kinematics past papers.pdf", "Waves past papers.pdf"}, nil)

	res, _, err = tk.searchResources(ctx, nil, SearchResourcesArgs{Query: "kinematics", Class: "physics as1"})
	got = resultText(t, res, err)

	checkText(t, got, []string{"Distance-time graphs explained"}, []string{driveNote})

	res, _, err = tk.searchResources(ctx, nil, SearchResourcesArgs{Query: " - "})
	resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a query with no words")
	}
}

func TestMissingSubmissions(t *testing.T) {
	tests := []struct {
		name    string
		args    MissingSubmissionsArgs
		want    []string
		notWant []string
		isError bool
	}{
		{
			name: "default range",
			args: MissingSubmissionsArgs{},
			want: []string{
				"Checked 4 coursework items in 3 classes, due 2026-11-18 to 2026-12-01.",
				"Students with outstanding work: 2",
				"- Tahmid Hasan: 3 outstanding",
				"- Rafi Chowdhury: 1 outstanding",
				"Integration practice set (id 7101) in Mathematics, Batch A2 (id 1003), due 2026-11-30 17:00, past due",
			},
			notWant: []string{"Amina Rahman", "Nusrat Jahan", "Mechanics paper exam", "Circuit lab report"},
		},
		{
			name: "one coursework by title",
			args: MissingSubmissionsArgs{Class: "physics a2", Coursework: "circuit lab"},
			want: []string{
				"that match \"circuit lab\".",
				"- Nusrat Jahan: 1 outstanding",
				"Circuit lab report (id 7003) in Physics, Batch A2 (id 1001), due 2026-12-04 17:00, not yet due",
			},
			notWant: []string{"Amina Rahman"},
		},
		{
			name: "returned paper exam counts as done",
			args: MissingSubmissionsArgs{Coursework: "7004"},
			want: []string{"Checked 1 coursework items", "Every student has turned in this work"},
		},
		{
			name: "this week",
			args: MissingSubmissionsArgs{Due: "this week"},
			want: []string{"due 2026-11-30 to 2026-12-06", "- Tahmid Hasan: 2 outstanding"},
		},
		{
			name:    "unknown due date",
			args:    MissingSubmissionsArgs{Due: "week 3"},
			want:    []string{`The due date "week 3" is not one Catchup knows`},
			isError: true,
		},
		{
			name: "nothing matches",
			args: MissingSubmissionsArgs{Coursework: "essay"},
			want: []string{"No coursework matches"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tk := demoToolkit(classroom.DemoCenter(demoNow))

			res, _, err := tk.missingSubmissions(context.Background(), nil, tt.args)
			got := resultText(t, res, err)

			if res.IsError != tt.isError {
				t.Errorf("IsError = %v, want %v", res.IsError, tt.isError)
			}

			checkText(t, got, tt.want, tt.notWant)
		})
	}
}

func TestPagination(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)

	var work []classroom.Coursework

	for i := range 400 {
		work = append(work, classroom.Coursework{
			ID: fmt.Sprintf("w%03d", i), CourseID: "1002", State: classroom.WorkPublished, WorkType: classroom.WorkAssignment,
			Title:   fmt.Sprintf("Long practice item %03d %s", i, strings.Repeat("x", 40)),
			Created: demoNow.Add(-time.Duration(i) * time.Hour),
		})
	}

	fake.Coursework["1002"] = work

	tk := demoToolkit(fake)
	ctx := context.Background()
	cursorRe := regexp.MustCompile(`cursor "([^"]+)"`)

	seen := map[string]bool{}
	cursor := ""
	pages := 0

	for {
		res, _, err := tk.listCoursework(ctx, nil, ListCourseworkArgs{Class: "1002", Cursor: cursor})
		got := resultText(t, res, err)

		if len(got) > maxResultChars {
			t.Fatalf("page %d has %d characters, want at most %d", pages, len(got), maxResultChars)
		}

		for _, m := range regexp.MustCompile(`\(id (w\d+)\)`).FindAllStringSubmatch(got, -1) {
			if seen[m[1]] {
				t.Fatalf("item %s appears on two pages", m[1])
			}
			seen[m[1]] = true
		}

		pages++

		m := cursorRe.FindStringSubmatch(got)

		if m == nil {
			break
		}

		cursor = m[1]

		if pages > 50 {
			t.Fatal("the pages never end")
		}
	}

	if len(seen) != 400 || pages < 2 {
		t.Errorf("saw %d items on %d pages, want 400 items on several pages", len(seen), pages)
	}

	first, _, err := tk.listCoursework(ctx, nil, ListCourseworkArgs{Class: "1002"})
	m := cursorRe.FindStringSubmatch(resultText(t, first, err))

	if m == nil {
		t.Fatal("want a cursor on the first page")
	}

	res, _, err := tk.listCoursework(ctx, nil, ListCourseworkArgs{Class: "1001", Cursor: m[1]})
	resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a cursor from other arguments")
	}

	res, _, err = tk.missingSubmissions(ctx, nil, MissingSubmissionsArgs{Cursor: m[1]})
	resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a cursor from another tool")
	}
}

func TestMissingSubmissionsWithoutSubmissions(t *testing.T) {
	fake := classroom.DemoCenter(demoNow)
	fake.Coursework["1002"] = []classroom.Coursework{{
		ID: "7201", CourseID: "1002", Title: "Forces worksheet", State: classroom.WorkPublished,
		WorkType: classroom.WorkAssignment, Due: demoNow.Add(-24 * time.Hour), Created: demoNow.Add(-72 * time.Hour),
	}}

	tk := demoToolkit(fake)

	res, _, err := tk.missingSubmissions(context.Background(), nil, MissingSubmissionsArgs{Class: "physics as1"})
	got := resultText(t, res, err)

	checkText(t, got, []string{"Checked 1 coursework items", "has no student submissions"}, []string{"Every student has turned in"})
}
