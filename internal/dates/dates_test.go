package dates

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)

	tests := []struct {
		in        string
		weekStart time.Weekday
		want      string
	}{
		{"today", time.Monday, "2026-12-10"},
		{"yesterday", time.Monday, "2026-12-09"},
		{"this week", time.Monday, "2026-12-07 to 2026-12-13"},
		{"this week", time.Sunday, "2026-12-06 to 2026-12-12"},
		{"last week", time.Sunday, "2026-11-29 to 2026-12-05"},
		{"next week", time.Monday, "2026-12-14 to 2026-12-20"},
		{"this month", time.Monday, "2026-12-01 to 2026-12-31"},
		{"last month", time.Monday, "2026-11-01 to 2026-11-30"},
		{"last 14 days", time.Monday, "2026-11-27 to 2026-12-10"},
		{"last 1 day", time.Monday, "2026-12-10"},
		{"last 2 weeks", time.Monday, "2026-11-27 to 2026-12-10"},
		{"2026-11-03", time.Monday, "2026-11-03"},
		{"  Last   Week ", time.Monday, "2026-11-30 to 2026-12-06"},
		{"2026-11-01 to yesterday", time.Monday, "2026-11-01 to 2026-12-09"},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			r, err := Parse(tt.in, now, loc, tt.weekStart)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tt.in, err)
			}

			if got := r.String(); got != tt.want {
				t.Errorf("Parse(%q) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	for _, in := range []string{"", "week 3", "last 0 days", "2026-13-01", "today to last month", "last 9999 weeks"} {
		if _, err := Parse(in, now, time.UTC, time.Monday); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", in)
		}
	}
}

func TestRangeContains(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		t.Fatal(err)
	}

	r, err := Parse("2026-12-01", time.Now(), loc, time.Monday)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		at   time.Time
		want bool
	}{
		{time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC), true},
		{time.Date(2026, 11, 30, 17, 59, 0, 0, time.UTC), false},
		{time.Date(2026, 12, 1, 17, 59, 0, 0, time.UTC), true},
		{time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC), false},
	}

	for _, tt := range tests {
		if got := r.Contains(tt.at); got != tt.want {
			t.Errorf("Contains(%s) = %v, want %v", tt.at, got, tt.want)
		}
	}
}

func TestParseWeekday(t *testing.T) {
	if d, err := ParseWeekday(" Sunday "); err != nil || d != time.Sunday {
		t.Errorf("ParseWeekday(Sunday) = %v, %v", d, err)
	}

	if _, err := ParseWeekday("sun"); err == nil {
		t.Error("ParseWeekday(sun) succeeded, want an error")
	}
}
