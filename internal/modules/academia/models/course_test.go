package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validCourse() *Course {
	return &Course{Name: "Algorithms", Code: "CS 301", Term: "Fall 2026", Status: CourseActive}
}

func TestCourse_Validate_Happy(t *testing.T) {
	c := validCourse()
	c.Schedule = []Meeting{{Kind: MeetingLecture, Day: "monday", Start: "10:00", End: "11:20", Location: "Room 101"}}
	c.Components = []GradeComponent{{Name: "Participation", Weight: 10}}
	if err := c.Validate(); err != nil {
		t.Fatalf("valid course rejected: %v", err)
	}
}

func TestCourse_Validate_Rejections(t *testing.T) {
	score := 85.0
	cases := map[string]func(*Course){
		"empty name": func(c *Course) { c.Name = "" },
		"empty code": func(c *Course) { c.Code = "" },
		"bad status": func(c *Course) { c.Status = "enrolled" },
		"bad meeting kind": func(c *Course) {
			c.Schedule = []Meeting{{Kind: "midterm", Day: "monday", Start: "10:00", End: "11:00"}}
		},
		"bad day": func(c *Course) {
			c.Schedule = []Meeting{{Kind: MeetingLecture, Day: "funday", Start: "10:00", End: "11:00"}}
		},
		"bad start": func(c *Course) {
			c.Schedule = []Meeting{{Kind: MeetingLecture, Day: "monday", Start: "25:00", End: "26:00"}}
		},
		"end before start": func(c *Course) {
			c.Schedule = []Meeting{{Kind: MeetingLecture, Day: "monday", Start: "11:00", End: "10:00"}}
		},
		"zero weight": func(c *Course) { c.Components = []GradeComponent{{Name: "Q", Weight: 0}} },
		"neg score":   func(c *Course) { s := -1.0; c.Components = []GradeComponent{{Name: "Q", Weight: 5, Score: &s}} },
	}
	_ = score
	for name, mut := range cases {
		c := validCourse()
		mut(c)
		if err := c.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}
