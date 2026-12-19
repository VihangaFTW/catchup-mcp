package server

import (
	"context"
	"regexp"
	"testing"

	"github.com/VihangaFTW/catchup-mcp/internal/classroom"
)

func TestDeleteCoursework(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createCoursework(ctx, nil, CreateCourseworkArgs{Class: "1001", Title: "Old worksheet", Publish: true})
	id := regexp.MustCompile(`\(id (w\d+)\)`).FindStringSubmatch(resultText(t, res, err))[1]

	res, _, err = tk.deleteCoursework(ctx, nil, DeleteCourseworkArgs{Class: "1001", CourseworkID: id})
	checkText(t, resultText(t, res, err), []string{"Deleted Old worksheet (id " + id + ")", deletedNote}, nil)

	res, _, err = tk.listCoursework(ctx, nil, ListCourseworkArgs{Class: "1001"})
	checkText(t, resultText(t, res, err), nil, []string{"Old worksheet"})

	res, _, err = tk.deleteCoursework(ctx, nil, DeleteCourseworkArgs{Class: "1001", CourseworkID: id})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a second delete")
	}

	checkText(t, got, []string{"has no coursework with id"}, nil)
}

func TestDeleteCourseworkRefusesOtherCoursework(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))

	res, _, err := tk.deleteCoursework(context.Background(), nil, DeleteCourseworkArgs{Class: "1001", CourseworkID: "7001"})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result")
	}

	checkText(t, got, []string{"only coursework that Catchup created"}, nil)
}

func TestDeleteAnnouncement(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.createAnnouncement(ctx, nil, CreateAnnouncementArgs{Class: "1001", Text: "Draft note"})
	id := regexp.MustCompile(`\(id (p\d+)\)`).FindStringSubmatch(resultText(t, res, err))[1]

	res, _, err = tk.deleteAnnouncement(ctx, nil, DeleteAnnouncementArgs{Class: "1001", AnnouncementID: id})
	checkText(t, resultText(t, res, err), []string{"Deleted the announcement (id " + id + ")"}, nil)

	res, _, err = tk.deleteAnnouncement(ctx, nil, DeleteAnnouncementArgs{Class: "1001", AnnouncementID: id})
	resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a second delete")
	}
}

func TestDeleteTopic(t *testing.T) {
	tk := demoToolkit(classroom.DemoCenter(demoNow))
	ctx := context.Background()

	res, _, err := tk.deleteTopic(ctx, nil, DeleteTopicArgs{Class: "physics as1", Topic: "forces"})
	checkText(t, resultText(t, res, err), []string{"Deleted the topic Forces (id 5005)", "stay in the class without a topic"}, nil)

	res, _, err = tk.listTopics(ctx, nil, ListTopicsArgs{Course: "physics as1"})
	checkText(t, resultText(t, res, err), nil, []string{"Forces"})

	res, _, err = tk.deleteTopic(ctx, nil, DeleteTopicArgs{Class: "physics as1", Topic: "forces"})
	got := resultText(t, res, err)

	if !res.IsError {
		t.Error("want an error result for a topic that is gone")
	}

	checkText(t, got, []string{`No topic in Physics, Batch AS1 (id 1002) matches "forces"`}, nil)
}
