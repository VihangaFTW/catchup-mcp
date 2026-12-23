package google

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

const classroomBaseURL = "https://classroom.googleapis.com"

const requestTimeout = 30 * time.Second

const (
	reasonScopeInsufficient = "ACCESS_TOKEN_SCOPE_INSUFFICIENT"
	reasonServiceDisabled   = "SERVICE_DISABLED"
)

const (
	pathCourses = "/v1/courses/"
)

type Classroom struct {
	baseURL string
	// client returns the HTTP client used to send requests to the Classroom API.
	// It returns an error when a client cannot be built.
	client func(context.Context) (*http.Client, error)
	// reauthorize throws away the saved sign-in and starts a new one.
	reauthorize func() error
}

var _ classroom.Classroom = (*Classroom)(nil)

func NewClassroom(client func(context.Context) (*http.Client, error), reauthorize func() error) *Classroom {
	return &Classroom{
		baseURL:     classroomBaseURL,
		client:      client,
		reauthorize: reauthorize,
	}
}

// errorBody holds the parts of a Google API error response.
// It is decoded from the JSON body of a failed request.
type errorBody struct {
	Error struct {
		Message string `json:"message"`
		Status  string `json:"status"`
		// details holds entries of several kinds. Only the ErrorInfo entry has a reason.
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

// reason returns the most exact cause that Google gave.
func (eb errorBody) reason() string {
	for _, d := range eb.Error.Details {
		if r := d.Reason; r != "" {
			return r
		}
	}

	return eb.Error.Status
}

// APIError is a failed Classroom REST API response, reduced to the three values
// that the rest of the program uses.
type APIError struct {
	// status is the HTTP status code.
	status int
	// reason is the exact cause from Google's ErrorInfo entry. It is empty
	// when the body has none.
	reason string
	// message is Google's own description. It is empty when the body has none.
	message string
	code    string
}

var _ error = (*APIError)(nil)

// NewAPIError reads Google's error body from resp. A body that is missing or
// is not JSON gives an apiError that holds only the HTTP status.
func NewAPIError(resp *http.Response) *APIError {
	apiErr := &APIError{
		status: resp.StatusCode,
	}

	var body errorBody

	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		if !errors.Is(err, io.EOF) {
			slog.WarnContext(resp.Request.Context(), "cannot read the error body of a failed response", "status", apiErr.status, "err", err)
		}
		return apiErr
	}

	apiErr.reason = body.reason()
	apiErr.message = body.Error.Message
	apiErr.code = body.Error.Status

	return apiErr
}

func (e *APIError) Error() string {
	s := fmt.Sprintf("google classroom api: http %d %s", e.status, http.StatusText(e.status))

	if e.message != "" {
		s += ": " + e.message
	}

	return s
}

func (e *APIError) Is(target error) bool {
	switch target {
	case classroom.ErrNotFound:
		return e.status == http.StatusNotFound
	case classroom.ErrAlreadyExists:
		return e.status == http.StatusConflict
	case classroom.ErrInvalidArgument:
		return e.status == http.StatusBadRequest && e.code != codeFailedPrecondition
	case classroom.ErrFailedPrecondition:
		return e.code == codeFailedPrecondition
	case classroom.ErrInternal:
		return e.status == http.StatusInternalServerError
	case classroom.ErrPermissionDenied:
		return e.status == http.StatusForbidden && !e.rejectsSignIn() && e.reason != reasonServiceDisabled
	}
	return false
}

const codeFailedPrecondition = "FAILED_PRECONDITION"

func (e *APIError) Message() string {
	return e.message
}

func (e *APIError) rejectsSignIn() bool {
	return e.status == http.StatusUnauthorized || e.reason == reasonScopeInsufficient
}

// Advice tells the user what to do about the error. It ends with Google's own
// message when the response had one.
func (e *APIError) Advice() string {
	var adv string

	switch {
	case e.rejectsSignIn():
		adv = "Google rejected the saved sign-in. Ask again to sign in once more."
	case e.reason == reasonServiceDisabled:
		adv = "The Classroom API is not enabled for the Google Cloud project of the OAuth client. " +
			"Enable it in the Google Cloud Console, wait a few minutes, then ask again."
	case e.status == http.StatusForbidden:
		adv = "Google denied access."

	case e.status == http.StatusTooManyRequests:
		adv = "Google is limiting requests. Wait a minute and ask again."

	default:
		adv = fmt.Sprintf("Google returned http %d. Try again later.", e.status)
	}

	if e.message != "" {
		adv += " Google said: " + e.message
	}

	return adv
}

func (gc *Classroom) ListCourses(ctx context.Context, role classroom.CourseRole, states []classroom.CourseState) ([]classroom.Course, error) {
	queries := url.Values{}

	switch role {
	case classroom.RoleTeacher:
		queries.Set("teacherId", "me")
	case classroom.RoleStudent:
		queries.Set("studentId", "me")
	}

	for _, s := range states {
		queries.Add("courseStates", string(s))
	}

	// max entries
	queries.Set("pageSize", "100")

	var courses []classroom.Course

	// for debug logs
	pages := 0

	for {
		var page struct {
			Courses []struct {
				ID                 string `json:"id"`
				Name               string `json:"name"`
				Section            string `json:"section"`
				DescriptionHeading string `json:"descriptionHeading"`
				Description        string `json:"description"`
				Levels             string `json:"levels"`
				Subject            string `json:"subject"`
				Room               string `json:"room"`
				CourseState        string `json:"courseState"`
			} `json:"courses"`
			NextPageToken string `json:"nextPageToken"`
		}

		if err := gc.get(ctx, pathCourses, queries, &page); err != nil {
			return nil, err
		}

		pages++

		for _, c := range page.Courses {
			courses = append(courses, classroom.Course{
				ID:                 c.ID,
				Name:               c.Name,
				Section:            c.Section,
				DescriptionHeading: c.DescriptionHeading,
				Description:        c.Description,
				Level:              c.Levels,
				Subject:            c.Subject,
				Room:               c.Room,
				State:              classroom.CourseState(c.CourseState),
			})
		}

		if page.NextPageToken == "" {
			slog.DebugContext(ctx, "listed courses", "role", role, "states", states, "courses", len(courses), "pages", pages)
			return courses, nil
		}
		queries.Set("pageToken", page.NextPageToken)

	}

}

func (gc *Classroom) ListTopics(ctx context.Context, courseID string) ([]classroom.Topic, error) {

	queries := url.Values{}
	queries.Set("pageSize", "100")

	path := pathCourses + url.PathEscape(courseID) + "/topics"

	var topics []classroom.Topic

	// for debug logs
	pages := 0

	for {
		var page struct {
			Topic []struct {
				TopicId string `json:"topicId"`
				Name    string `json:"name"`
			} `json:"topic"`
			NextPageToken string `json:"nextPageToken"`
		}

		if err := gc.get(ctx, path, queries, &page); err != nil {
			return nil, err
		}

		pages++

		for _, t := range page.Topic {
			topics = append(topics, classroom.Topic{ID: t.TopicId, Name: t.Name})
		}

		if page.NextPageToken == "" {
			slog.DebugContext(ctx, "listed topics", "course", courseID, "topics", len(topics), "pages", pages)
			return topics, nil
		}

		queries.Set("pageToken", page.NextPageToken)
	}
}

func (gc *Classroom) ListCoursework(ctx context.Context, courseID string) ([]classroom.Coursework, error) {
	path := pathCourses + url.PathEscape(courseID) + "/courseWork"

	items, pages, err := listAll[courseworkJSON](ctx, gc, path, "courseWork", url.Values{})

	if err != nil {
		return nil, err
	}

	work := make([]classroom.Coursework, 0, len(items))

	for _, cj := range items {
		work = append(work, cj.coursework())
	}

	slog.DebugContext(ctx, "listed coursework", "course", courseID, "coursework", len(work), "pages", pages)

	return work, nil
}

func (gc *Classroom) GetCoursework(ctx context.Context, courseID, id string) (classroom.Coursework, error) {
	path := pathCourses + url.PathEscape(courseID) + "/courseWork/" + url.PathEscape(id)

	var cj courseworkJSON

	if err := gc.get(ctx, path, url.Values{}, &cj); err != nil {
		return classroom.Coursework{}, err
	}

	return cj.coursework(), nil
}

func (gc *Classroom) ListMaterials(ctx context.Context, courseID string) ([]classroom.Post, error) {
	path := pathCourses + url.PathEscape(courseID) + "/courseWorkMaterials"

	items, pages, err := listAll[courseworkMaterialJSON](ctx, gc, path, "courseWorkMaterial", url.Values{})

	if err != nil {
		return nil, err
	}

	posts := make([]classroom.Post, 0, len(items))

	for _, mj := range items {
		posts = append(posts, mj.post())
	}

	slog.DebugContext(ctx, "listed materials", "course", courseID, "materials", len(posts), "pages", pages)

	return posts, nil
}

func (gc *Classroom) ListAnnouncements(ctx context.Context, courseID string) ([]classroom.Post, error) {
	path := pathCourses + url.PathEscape(courseID) + "/announcements"

	items, pages, err := listAll[announcementJSON](ctx, gc, path, "announcements", url.Values{})

	if err != nil {
		return nil, err
	}

	posts := make([]classroom.Post, 0, len(items))

	for _, aj := range items {
		posts = append(posts, aj.post())
	}

	slog.DebugContext(ctx, "listed announcements", "course", courseID, "announcements", len(posts), "pages", pages)

	return posts, nil
}

func (gc *Classroom) ListSubmissions(ctx context.Context, courseID, courseworkID string) ([]classroom.Submission, error) {
	path := pathCourses + url.PathEscape(courseID) + "/courseWork/" + url.PathEscape(courseworkID) + "/studentSubmissions"

	items, pages, err := listAll[submissionJSON](ctx, gc, path, "studentSubmissions", url.Values{})

	if err != nil {
		return nil, err
	}

	subs := make([]classroom.Submission, 0, len(items))

	for _, sj := range items {
		subs = append(subs, sj.submission())
	}

	slog.DebugContext(ctx, "listed submissions", "course", courseID, "coursework", courseworkID, "submissions", len(subs), "pages", pages)

	return subs, nil
}

func (gc *Classroom) ListStudents(ctx context.Context, courseID string) ([]classroom.Student, error) {
	path := pathCourses + url.PathEscape(courseID) + "/students"

	items, pages, err := listAll[studentJSON](ctx, gc, path, "students", url.Values{})

	if err != nil {
		return nil, err
	}

	students := make([]classroom.Student, 0, len(items))

	for _, sj := range items {
		students = append(students, sj.student())
	}

	slog.DebugContext(ctx, "listed students", "course", courseID, "students", len(students), "pages", pages)

	return students, nil
}

func listAll[T any](ctx context.Context, gc *Classroom, path, key string, queries url.Values) ([]T, int, error) {
	queries.Set("pageSize", "100")

	var items []T

	pages := 0

	for {
		var page map[string]json.RawMessage

		if err := gc.get(ctx, path, queries, &page); err != nil {
			return nil, pages, err
		}

		pages++

		if raw, ok := page[key]; ok {
			var batch []T

			if err := json.Unmarshal(raw, &batch); err != nil {
				return nil, pages, fmt.Errorf("cannot decode %s in the response of %s: %w", key, path, err)
			}

			items = append(items, batch...)
		}

		var next string

		if raw, ok := page["nextPageToken"]; ok {
			if err := json.Unmarshal(raw, &next); err != nil {
				return nil, pages, fmt.Errorf("cannot decode nextPageToken in the response of %s: %w", path, err)
			}
		}

		if next == "" {
			return items, pages, nil
		}

		queries.Set("pageToken", next)
	}
}

// get unmarshals the JSON response into v from a GET request to Classroom API
// with the given path and query parameters. API errors are wrapped in APIError
// while client side errors are returned directly.
//
// A successful call returns nil.
func (gc *Classroom) get(ctx context.Context, path string, q url.Values, v any) error {
	return gc.do(ctx, http.MethodGet, path, q, nil, v)
}

func (gc *Classroom) do(ctx context.Context, method, path string, q url.Values, body, v any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	client, err := gc.client(ctx)

	if err != nil {
		return err
	}

	var reqBody io.Reader

	if body != nil {
		b, err := json.Marshal(body)

		if err != nil {
			return fmt.Errorf("cannot encode the request body of %s: %w", path, err)
		}

		reqBody = bytes.NewReader(b)
	}

	target := gc.baseURL + path

	if len(q) > 0 {
		target += "?" + q.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, target, reqBody)

	if err != nil {
		return err
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()

	// Do is blocking until response arrives.
	// Internally, it waits on a channel that returns the response.
	resp, err := client.Do(req)

	if err != nil {
		return err
	}

	// release connection once Do() returns
	defer resp.Body.Close()

	// wrap error response in apiError struct
	if resp.StatusCode != http.StatusOK {
		apiErr := NewAPIError(resp)

		slog.WarnContext(ctx, "classroom api request failed", "method", method, "path", path, "duration", time.Since(start), "err", apiErr)

		// check if re authorization is possible
		if gc.reauthorize != nil && apiErr.rejectsSignIn() {
			slog.InfoContext(ctx, "google rejected the saved sign-in, so a new sign-in starts")
			return gc.reauthorize()
		}

		return apiErr

	}

	slog.DebugContext(ctx, "classroom api request finished", "method", method, "path", path, "status", resp.StatusCode, "duration", time.Since(start))

	if v == nil {
		return nil
	}

	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("cannot decode the response of %s: %w", path, err)
	}

	return nil
}
