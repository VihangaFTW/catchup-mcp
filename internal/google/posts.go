package google

import (
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type courseworkMaterialJSON struct {
	CourseID      string         `json:"courseId"`
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	TopicID       string         `json:"topicId"`
	AlternateLink string         `json:"alternateLink"`
	CreationTime  time.Time      `json:"creationTime"`
	ScheduledTime time.Time      `json:"scheduledTime"`
	Materials     []materialJSON `json:"materials"`
}

func (mj courseworkMaterialJSON) post() classroom.Post {
	return classroom.Post{
		Kind:        classroom.PostMaterial,
		ID:          mj.ID,
		CourseID:    mj.CourseID,
		TopicID:     mj.TopicID,
		Title:       mj.Title,
		Description: mj.Description,
		Created:     mj.CreationTime,
		Scheduled:   mj.ScheduledTime,
		Link:        mj.AlternateLink,
		Resources:   resources(mj.Materials),
	}
}

type announcementJSON struct {
	CourseID      string         `json:"courseId"`
	ID            string         `json:"id"`
	Text          string         `json:"text"`
	AlternateLink string         `json:"alternateLink"`
	CreationTime  time.Time      `json:"creationTime"`
	ScheduledTime time.Time      `json:"scheduledTime"`
	Materials     []materialJSON `json:"materials"`
}

func (aj announcementJSON) post() classroom.Post {
	return classroom.Post{
		Kind:        classroom.PostAnnouncement,
		ID:          aj.ID,
		CourseID:    aj.CourseID,
		Description: aj.Text,
		Created:     aj.CreationTime,
		Scheduled:   aj.ScheduledTime,
		Link:        aj.AlternateLink,
		Resources:   resources(aj.Materials),
	}
}

type submissionJSON struct {
	ID           string `json:"id"`
	CourseID     string `json:"courseId"`
	CourseWorkID string `json:"courseWorkId"`
	UserID       string `json:"userId"`
	State        string `json:"state"`
	Late         bool   `json:"late"`
}

func (sj submissionJSON) submission() classroom.Submission {
	return classroom.Submission{
		ID:           sj.ID,
		CourseID:     sj.CourseID,
		CourseworkID: sj.CourseWorkID,
		UserID:       sj.UserID,
		State:        classroom.SubmissionState(sj.State),
		Late:         sj.Late,
	}
}

type studentJSON struct {
	UserID  string `json:"userId"`
	Profile struct {
		Name struct {
			FullName string `json:"fullName"`
		} `json:"name"`
	} `json:"profile"`
}

func (sj studentJSON) student() classroom.Student {
	return classroom.Student{UserID: sj.UserID, Name: sj.Profile.Name.FullName}
}
