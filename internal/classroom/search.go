package classroom

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Rank int

const (
	RankTitle Rank = iota
	RankTopic
	RankDescription
)

func QueryTokens(query string) []string {
	return words(query)
}

func MatchPost(p Post, topic string, tokens []string) (Rank, bool) {
	if len(tokens) == 0 {
		return 0, false
	}

	titles := []string{p.Title}

	if p.Title == "" {
		titles = append(titles, p.Description)
	}

	for _, r := range p.Resources {
		titles = append(titles, r.Title)
	}

	primary := normalize(strings.Join(titles, " "))
	withTopic := primary + " " + normalize(topic)
	all := withTopic + " " + normalize(p.Description)

	switch {
	case containsAll(primary, tokens):
		return RankTitle, true
	case containsAll(withTopic, tokens):
		return RankTopic, true
	case containsAll(all, tokens):
		return RankDescription, true
	}

	return 0, false
}

func MatchCoursework(work []Coursework, query string) []Coursework {
	query = strings.TrimSpace(query)

	for _, w := range work {
		if w.ID == query {
			return []Coursework{w}
		}
	}

	tokens := QueryTokens(query)

	if len(tokens) == 0 {
		return nil
	}

	var matches []Coursework

	for _, w := range work {
		if containsAll(normalize(w.Title), tokens) {
			matches = append(matches, w)
		}
	}

	return matches
}

func MatchStudents(students []Student, query string) []Student {
	query = strings.TrimSpace(query)

	for _, s := range students {
		if s.UserID == query {
			return []Student{s}
		}
	}

	tokens := QueryTokens(query)

	if len(tokens) == 0 {
		return nil
	}

	var matches []Student

	for _, s := range students {
		if strings.EqualFold(s.Name, query) {
			matches = append(matches, s)
		}
	}

	if len(matches) > 0 {
		return matches
	}

	for _, s := range students {
		if containsAll(normalize(s.Name), tokens) {
			matches = append(matches, s)
		}
	}

	return matches
}

func words(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})

	for i, f := range fields {
		if len(f) > 1 {
			fields[i] = strings.TrimSuffix(f, "s")
		}
	}

	return fields
}

func normalize(s string) string {
	return strings.Join(words(s), " ")
}

var topicNumber = regexp.MustCompile(`^\s*(?:\p{L}+\s+)?(\d+)`)

func topicOrder(name string) (int, bool) {
	m := topicNumber.FindStringSubmatch(name)

	if m == nil {
		return 0, false
	}

	n, err := strconv.Atoi(m[1])

	if err != nil {
		return 0, false
	}

	return n, true
}

func SortTopics(topics []Topic, firstPosted map[string]time.Time) {
	group := func(t Topic) int {
		if _, ok := topicOrder(t.Name); ok {
			return 0
		}

		if _, ok := firstPosted[t.ID]; ok {
			return 1
		}

		return 2
	}

	slices.SortStableFunc(topics, func(a, b Topic) int {
		ga, gb := group(a), group(b)

		if ga != gb {
			return ga - gb
		}

		switch ga {
		case 0:
			na, _ := topicOrder(a.Name)
			nb, _ := topicOrder(b.Name)
			return na - nb
		case 1:
			return firstPosted[a.ID].Compare(firstPosted[b.ID])
		}

		return 0
	})
}

func MatchTopics(topics []Topic, query string) []Topic {
	query = strings.TrimSpace(query)

	for _, t := range topics {
		if t.ID == query || strings.EqualFold(t.Name, query) {
			return []Topic{t}
		}
	}

	tokens := QueryTokens(query)

	if len(tokens) == 0 {
		return nil
	}

	var matches []Topic

	for _, t := range topics {
		if containsAll(normalize(t.Name), tokens) {
			matches = append(matches, t)
		}
	}

	return matches
}
