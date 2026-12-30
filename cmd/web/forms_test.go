package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/julienschmidt/httprouter"
	"github.com/rockstaedt/swimmate/internal/models"
	"github.com/rockstaedt/swimmate/internal/testutils"
	"github.com/stretchr/testify/assert"
)

func TestParseSwimForm(t *testing.T) {
	tests := []struct {
		name       string
		values     url.Values
		wantErrors []string
	}{
		{
			name:   "valid form",
			values: url.Values{"date": {"2024-01-15"}, "distance_m": {"1500"}, "assessment": {"2"}},
		},
		{
			name:       "empty form",
			values:     url.Values{},
			wantErrors: []string{"date", "distance_m", "assessment"},
		},
		{
			name:       "invalid date",
			values:     url.Values{"date": {"15.01.2024"}, "distance_m": {"1500"}, "assessment": {"2"}},
			wantErrors: []string{"date"},
		},
		{
			name:       "zero distance",
			values:     url.Values{"date": {"2024-01-15"}, "distance_m": {"0"}, "assessment": {"2"}},
			wantErrors: []string{"distance_m"},
		},
		{
			name:       "assessment out of range",
			values:     url.Values{"date": {"2024-01-15"}, "distance_m": {"1500"}, "assessment": {"3"}},
			wantErrors: []string{"assessment"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form, input := parseSwimForm(tt.values)

			assert.Len(t, form.FieldErrors, len(tt.wantErrors))
			for _, field := range tt.wantErrors {
				assert.Contains(t, form.FieldErrors, field)
			}
			assert.Equal(t, len(tt.wantErrors) == 0, form.Valid())

			if form.Valid() {
				assert.Equal(t, time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), input.Date)
				assert.Equal(t, 1500, input.DistanceM)
				assert.Equal(t, 2, input.Assessment)
			}
		})
	}
}

func TestParseSwimFormKeepsRawValues(t *testing.T) {
	form, _ := parseSwimForm(url.Values{"date": {"2024-01-15"}, "distance_m": {"abc"}, "assessment": {"1"}})

	assert.Equal(t, "2024-01-15", form.Date)
	assert.Equal(t, "abc", form.DistanceM)
	assert.Equal(t, "1", form.Assessment)
}

func TestInvalidSwimFormRendersErrors(t *testing.T) {
	cache, err := newTemplateCache()
	assert.NoError(t, err)

	app := newTestApplication()
	app.templateCache = cache

	rr := httptestPostForm(t, app, url.Values{"date": {"2024-01-15"}, "distance_m": {"0"}, "assessment": {"1"}})

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)
	body := rr.Body.String()
	assert.Contains(t, body, "Please enter a distance of at least 1 m.")
	assert.Contains(t, body, `value="2024-01-15"`)
}

func httptestPostForm(t *testing.T, app *application, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/swim", strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	ctx, _ := app.sessionManager.Load(r.Context(), "")
	app.sessionManager.Put(ctx, "authenticatedUserID", 1)
	app.storeSwim(rr, r.WithContext(ctx))
	return rr
}

func TestSwimFormPagesRenderWithRealTemplates(t *testing.T) {
	cache, err := newTemplateCache()
	assert.NoError(t, err)

	app := newTestApplication()
	app.templateCache = cache
	app.swims = &testutils.MockSwimModel{
		GetByIDFunc: func(userId int, swimId int) (*models.Swim, error) {
			return &models.Swim{Id: 7, Date: time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC), DistanceM: 1800, Assessment: 0}, nil
		},
	}

	rr := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/swims/edit/7", nil)
	ctx, _ := app.sessionManager.Load(r.Context(), "")
	app.sessionManager.Put(ctx, "authenticatedUserID", 1)
	ctx = context.WithValue(ctx, httprouter.ParamsKey, httprouter.Params{{Key: "id", Value: "7"}})
	app.editSwim(rr, r.WithContext(ctx))

	assert.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()
	assert.Contains(t, body, `action="/swims/edit/7?`)
	assert.Contains(t, body, `value="2024-03-02"`)
	assert.Contains(t, body, `value="1800"`)
	assert.Contains(t, body, `<option value="0" selected>Bad</option>`)

	rr = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodGet, "/swim", nil)
	ctx, _ = app.sessionManager.Load(r.Context(), "")
	app.createSwim(rr, r.WithContext(ctx))

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), `value="`+time.Now().Format(dateLayout)+`"`)
	assert.Contains(t, rr.Body.String(), `<option value="1" selected>Neutral</option>`)
}
