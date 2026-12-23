package classroom

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type PostKind string

const (
	PostAnnouncement PostKind = "announcement"
	PostMaterial     PostKind = "material"
	PostCoursework   PostKind = "coursework"
)

const announcementLabelRunes = 60

type Post struct {
	Kind        PostKind
	ID          string
	CourseID    string
	TopicID     string
	Title       string
	Description string
	State       CourseworkState
	Created     time.Time
	Scheduled   time.Time
	Due         time.Time
	Link        string
	Resources   []Resource
}

func (p Post) Posted() time.Time {
	if !p.Scheduled.IsZero() {
		return p.Scheduled
	}
	return p.Created
}

func (p Post) Label() string {
	title := p.Title

	if title == "" {
		title = firstLine(p.Description, announcementLabelRunes)
	}

	return fmt.Sprintf("%s %q (id %s)", p.Kind, title, p.ID)
}

func (p Post) Clone() Post {
	p.Resources = slices.Clone(p.Resources)
	return p
}

func (p Post) HasDriveFile() bool {
	return slices.ContainsFunc(p.Resources, func(r Resource) bool { return r.DriveFileID != "" })
}

func (cw Coursework) Post() Post {
	return Post{
		Kind:        PostCoursework,
		ID:          cw.ID,
		CourseID:    cw.CourseID,
		TopicID:     cw.TopicID,
		Title:       cw.Title,
		Description: cw.Description,
		State:       cw.State,
		Created:     cw.Created,
		Scheduled:   cw.Scheduled,
		Due:         cw.Due,
		Link:        cw.Link,
		Resources:   slices.Clone(cw.Resources),
	}
}

func firstLine(s string, max int) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")

	runes := []rune(strings.TrimSpace(line))

	if len(runes) <= max {
		return string(runes)
	}

	return strings.TrimSpace(string(runes[:max])) + "..."
}
