package classroom

import (
	"slices"
	"testing"
	"time"
)

func TestMatchPost(t *testing.T) {
	post := Post{
		Kind:        PostMaterial,
		Title:       "Moments cheatsheet",
		Description: "Scanned notes from the lesson.",
		Resources:   []Resource{{Kind: ResourceDriveFile, Title: "Torque examples.pdf"}},
	}

	tests := []struct {
		query string
		topic string
		want  Rank
		ok    bool
	}{
		{"moment", "", RankTitle, true},
		{"CHEATSHEETS moments", "", RankTitle, true},
		{"torque example", "", RankTitle, true},
		{"moments kinematics", "Week 3 – Kinematics", RankTopic, true},
		{"scanned", "", RankDescription, true},
		{"moments waves", "", 0, false},
		{"", "", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got, ok := MatchPost(post, tt.topic, QueryTokens(tt.query))
			if ok != tt.ok || got != tt.want {
				t.Errorf("MatchPost(%q) = %v, %v, want %v, %v", tt.query, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestMatchCoursework(t *testing.T) {
	work := []Coursework{
		{ID: "1", Title: "Projectile motion worksheet"},
		{ID: "2", Title: "Circuit lab report"},
		{ID: "3", Title: "Circuit worksheet"},
	}

	ids := func(ws []Coursework) []string {
		var out []string
		for _, w := range ws {
			out = append(out, w.ID)
		}
		return out
	}

	if got := ids(MatchCoursework(work, "2")); !slices.Equal(got, []string{"2"}) {
		t.Errorf("by id: got %v", got)
	}

	if got := ids(MatchCoursework(work, "worksheets")); !slices.Equal(got, []string{"1", "3"}) {
		t.Errorf("by words: got %v", got)
	}

	if got := MatchCoursework(work, "  "); got != nil {
		t.Errorf("blank query: got %v", got)
	}
}

func TestSortTopics(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

	topics := []Topic{
		{ID: "a", Name: "Revision"},
		{ID: "b", Name: "Week 10 – Optics"},
		{ID: "c", Name: "Unplanned"},
		{ID: "d", Name: "2. Forces"},
		{ID: "e", Name: "Week 3 – Kinematics"},
		{ID: "f", Name: "Extra reading"},
	}

	SortTopics(topics, map[string]time.Time{"a": day(20), "f": day(5)})

	var got []string
	for _, tp := range topics {
		got = append(got, tp.ID)
	}

	if want := []string{"d", "e", "b", "f", "a", "c"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSubmissionOutstanding(t *testing.T) {
	for st, want := range map[SubmissionState]bool{
		SubmissionNew:       true,
		SubmissionCreated:   true,
		SubmissionReclaimed: true,
		SubmissionTurnedIn:  false,
		SubmissionReturned:  false,
	} {
		if got := (Submission{State: st}).Outstanding(); got != want {
			t.Errorf("%s: got %v, want %v", st, got, want)
		}
	}
}
