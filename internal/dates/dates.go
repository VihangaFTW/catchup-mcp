package dates

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const Forms = "YYYY-MM-DD, today, yesterday, this week, last week, next week, this month, last month, last N days or last N weeks"

const maxDays = 3660

var lastN = regexp.MustCompile(`^last (\d+) (day|days|week|weeks)$`)

type Range struct {
	From time.Time
	To   time.Time
}

func (r Range) Contains(t time.Time) bool {
	d := Day(t, r.From.Location())
	return !d.Before(r.From) && !d.After(r.To)
}

func (r Range) String() string {
	from := r.From.Format(time.DateOnly)

	if r.From.Equal(r.To) {
		return from
	}

	return from + " to " + r.To.Format(time.DateOnly)
}

func Day(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func Parse(s string, now time.Time, loc *time.Location, weekStart time.Weekday) (Range, error) {
	s = strings.Join(strings.Fields(strings.ToLower(s)), " ")

	if first, last, ok := strings.Cut(s, " to "); ok {
		from, err := parseOne(first, now, loc, weekStart)

		if err != nil {
			return Range{}, err
		}

		to, err := parseOne(last, now, loc, weekStart)

		if err != nil {
			return Range{}, err
		}

		if to.To.Before(from.From) {
			return Range{}, fmt.Errorf("the date range %q ends before it starts", s)
		}

		return Range{From: from.From, To: to.To}, nil
	}

	return parseOne(s, now, loc, weekStart)
}

func parseOne(s string, now time.Time, loc *time.Location, weekStart time.Weekday) (Range, error) {
	today := Day(now, loc)

	day := func(d time.Time) Range { return Range{From: d, To: d} }

	weekOf := func(d time.Time) Range {
		offset := (int(d.Weekday()) - int(weekStart) + 7) % 7
		start := d.AddDate(0, 0, -offset)
		return Range{From: start, To: start.AddDate(0, 0, 6)}
	}

	monthOf := func(d time.Time) Range {
		start := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, loc)
		return Range{From: start, To: start.AddDate(0, 1, -1)}
	}

	switch s {
	case "":
		return Range{}, errors.New("the date is empty, use " + Forms)
	case "today":
		return day(today), nil
	case "yesterday":
		return day(today.AddDate(0, 0, -1)), nil
	case "this week":
		return weekOf(today), nil
	case "last week":
		return weekOf(today.AddDate(0, 0, -7)), nil
	case "next week":
		return weekOf(today.AddDate(0, 0, 7)), nil
	case "this month":
		return monthOf(today), nil
	case "last month":
		return monthOf(time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 0, -1)), nil
	}

	if m := lastN.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])

		if err != nil || n < 1 {
			return Range{}, fmt.Errorf("the number in %q must be 1 or more", s)
		}

		if strings.HasPrefix(m[2], "week") {
			n *= 7
		}

		if n > maxDays {
			return Range{}, fmt.Errorf("the date range %q is longer than %d days", s, maxDays)
		}

		return Range{From: today.AddDate(0, 0, -(n - 1)), To: today}, nil
	}

	d, err := time.ParseInLocation(time.DateOnly, s, loc)

	if err != nil {
		return Range{}, fmt.Errorf("unknown date %q, use %s", s, Forms)
	}

	return day(d), nil
}

func ParseWeekday(s string) (time.Weekday, error) {
	s = strings.ToLower(strings.TrimSpace(s))

	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.ToLower(d.String()) == s {
			return d, nil
		}
	}

	return time.Sunday, fmt.Errorf("unknown weekday %q", s)
}
