package google

import (
	"cmp"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

type courseworkMaterialJSON struct {
	CourseID      string         `json:"courseId"`
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	TopicID       string         `json:"topicId"`
	State         string         `json:"state"`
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
		State:       classroom.CourseworkState(mj.State),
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
	State         string         `json:"state"`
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
		State:       classroom.CourseworkState(aj.State),
		Created:     aj.CreationTime,
		Scheduled:   aj.ScheduledTime,
		Link:        aj.AlternateLink,
		Resources:   resources(aj.Materials),
	}
}

type submissionJSON struct {
	ID                   string   `json:"id"`
	CourseID             string   `json:"courseId"`
	CourseWorkID         string   `json:"courseWorkId"`
	UserID               string   `json:"userId"`
	State                string   `json:"state"`
	Late                 bool     `json:"late"`
	DraftGrade           *float64 `json:"draftGrade"`
	AssignedGrade        *float64 `json:"assignedGrade"`
	AlternateLink        string   `json:"alternateLink"`
	AssignmentSubmission struct {
		Attachments []attachmentJSON `json:"attachments"`
	} `json:"assignmentSubmission"`
	ShortAnswerSubmission    answerJSON `json:"shortAnswerSubmission"`
	MultipleChoiceSubmission answerJSON `json:"multipleChoiceSubmission"`
}

type answerJSON struct {
	Answer string `json:"answer"`
}

type attachmentJSON struct {
	DriveFile    *driveFileJSON    `json:"driveFile"`
	YouTubeVideo *youtubeVideoJSON `json:"youTubeVideo"`
	Link         *linkJSON         `json:"link"`
	Form         *formJSON         `json:"form"`
}

func (aj attachmentJSON) material() materialJSON {
	mj := materialJSON{YouTubeVideo: aj.YouTubeVideo, Link: aj.Link, Form: aj.Form}

	if aj.DriveFile != nil {
		mj.DriveFile = &sharedDriveFileJSON{DriveFile: *aj.DriveFile}
	}

	return mj
}

func (sj submissionJSON) submission() classroom.Submission {
	materials := make([]materialJSON, 0, len(sj.AssignmentSubmission.Attachments))

	for _, a := range sj.AssignmentSubmission.Attachments {
		materials = append(materials, a.material())
	}

	return classroom.Submission{
		ID:            sj.ID,
		CourseID:      sj.CourseID,
		CourseworkID:  sj.CourseWorkID,
		UserID:        sj.UserID,
		State:         classroom.SubmissionState(sj.State),
		Late:          sj.Late,
		DraftGrade:    sj.DraftGrade,
		AssignedGrade: sj.AssignedGrade,
		Answer:        cmp.Or(sj.ShortAnswerSubmission.Answer, sj.MultipleChoiceSubmission.Answer),
		Link:          sj.AlternateLink,
		Resources:     resources(materials),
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
