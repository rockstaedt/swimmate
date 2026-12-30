package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

// swimForm holds the raw values of the create and edit swim forms, so
// they can be shown again together with validation errors.
type swimForm struct {
	Date        string
	DistanceM   string
	Assessment  string
	FieldErrors map[string]string
}

// swimInput is a validated swim form.
type swimInput struct {
	Date       time.Time
	DistanceM  int
	Assessment int
}

func (f swimForm) Valid() bool {
	return len(f.FieldErrors) == 0
}

// parseSwimForm reads and validates the swim fields of a submitted form.
// The returned input is only meaningful when form.Valid() is true.
func parseSwimForm(values url.Values) (swimForm, swimInput) {
	form := swimForm{
		Date:        strings.TrimSpace(values.Get("date")),
		DistanceM:   strings.TrimSpace(values.Get("distance_m")),
		Assessment:  strings.TrimSpace(values.Get("assessment")),
		FieldErrors: map[string]string{},
	}
	var input swimInput
	var err error

	input.Date, err = time.Parse(dateLayout, form.Date)
	if err != nil {
		form.FieldErrors["date"] = "Please enter a valid date."
	}

	input.DistanceM, err = strconv.Atoi(form.DistanceM)
	if err != nil || input.DistanceM <= 0 {
		form.FieldErrors["distance_m"] = "Please enter a distance of at least 1 m."
	}

	input.Assessment, err = strconv.Atoi(form.Assessment)
	if err != nil || input.Assessment < 0 || input.Assessment > 2 {
		form.FieldErrors["assessment"] = "Please choose an assessment."
	}

	return form, input
}
