package main

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/julienschmidt/httprouter"
	"github.com/rockstaedt/swimmate/internal/models"
)

const (
	itemsPerPage  = 20
	maxOffset     = 10000
	swimsTemplate = "swims.tmpl"
)

type swimsPageData struct {
	Swims     []*models.Swim
	Offset    int
	Sort      string
	Direction string
	LoadMore  *loadMoreData
}

type editSwimPageData struct {
	Swim      *models.Swim
	Sort      string
	Direction string
}

type loadMoreData struct {
	NextOffset int
	Sort       string
	Direction  string
}

func (app *application) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		app.notFound(w)
		return
	}

	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")

	summary, err := app.swims.Summarize(userId)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.render(w, r, http.StatusOK, "home.tmpl", app.newTemplateData(r, summary))
}

func (app *application) login(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "login.tmpl", app.newTemplateData(r, nil))
}

func (app *application) authenticate(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}

	id, err := app.users.Authenticate(r.PostForm.Get("username"), r.PostForm.Get("password"))
	if err != nil {
		if errors.Is(err, models.ErrInvalidCredentials) {
			app.sessionManager.Put(r.Context(), "flashText", "Invalid credentials.")
			app.sessionManager.Put(r.Context(), "flashType", "flash-error")
			app.render(w, r, http.StatusOK, "login.tmpl", app.newTemplateData(r, nil))
			return
		}

		app.serverError(w, r, err)
		return
	}

	err = app.sessionManager.RenewToken(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.sessionManager.Put(r.Context(), "authenticatedUserID", id)
	app.sessionManager.Put(r.Context(), "flashText", "Successfully logged in.")

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (app *application) logout(w http.ResponseWriter, r *http.Request) {
	err := app.sessionManager.RenewToken(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.sessionManager.Remove(r.Context(), "authenticatedUserID")
	app.sessionManager.Put(r.Context(), "flashText", "Successfully logged out.")

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (app *application) yearlyFigures(w http.ResponseWriter, r *http.Request) {
	year := parseYear(r.URL.Query().Get("year"), time.Now().Year())

	summary, err := app.swims.Summarize(app.sessionManager.GetInt(r.Context(), "authenticatedUserID"))
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	data := struct {
		Summary *models.SwimSummary
		Year    int
	}{summary, year}

	app.render(w, r, http.StatusOK, "yearly-figures.tmpl", app.newTemplateData(r, data))
}

func (app *application) about(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "about.tmpl", app.newTemplateData(r, nil))
}

func (app *application) createSwim(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "swim-create.tmpl", app.newTemplateData(r, nil))
}

func (app *application) editSwim(w http.ResponseWriter, r *http.Request) {
	params := httprouter.ParamsFromContext(r.Context())
	swimID, err := strconv.Atoi(params.ByName("id"))
	if err != nil || swimID <= 0 {
		app.notFound(w)
		return
	}

	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")
	swim, err := app.swims.GetByID(userId, swimID)
	if err != nil {
		if errors.Is(err, models.ErrNoRecord) {
			app.notFound(w)
		} else {
			app.serverError(w, r, err)
		}
		return
	}

	sort, direction := parseSwimSort(r)
	data := editSwimPageData{
		Swim:      swim,
		Sort:      sort,
		Direction: direction,
	}

	app.render(w, r, http.StatusOK, "swim-edit.tmpl", app.newTemplateData(r, data))
}

func (app *application) swimsList(w http.ResponseWriter, r *http.Request) {
	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")
	sort, direction := parseSwimSort(r)

	swims, err := app.swims.GetPaginated(userId, itemsPerPage, 0, sort, direction)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	data := swimsPageData{
		Swims:     swims,
		Offset:    0,
		Sort:      sort,
		Direction: direction,
		LoadMore:  newLoadMoreData(len(swims) == itemsPerPage, itemsPerPage, sort, direction),
	}

	app.render(w, r, http.StatusOK, swimsTemplate, app.newTemplateData(r, data))
}

func (app *application) swimsMore(w http.ResponseWriter, r *http.Request) {
	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")
	sort, direction := parseSwimSort(r)

	offset := parseOffset(r.URL.Query().Get("offset"))

	// Check if this is an HTMX request
	if r.Header.Get("HX-Request") == "true" {
		// Return partial HTML for HTMX
		swims, err := app.swims.GetPaginated(userId, itemsPerPage, offset, sort, direction)
		if err != nil {
			app.serverError(w, r, err)
			return
		}

		partialPageData := &swimsPageData{Sort: sort, Direction: direction}
		for _, swim := range swims {
			app.renderPartial(w, r, swimsTemplate, "swim-row", partialPageData, swim)
		}

		// Add the new button row or end
		if loadMore := newLoadMoreData(len(swims) == itemsPerPage, offset+itemsPerPage, sort, direction); loadMore != nil {
			app.renderPartial(w, r, swimsTemplate, "load-more-button", partialPageData, loadMore)
		}
		return
	}

	// For direct browser requests, show full page with all swims up to offset + 20
	limit := offset + itemsPerPage
	swims, err := app.swims.GetPaginated(userId, limit, 0, sort, direction)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	data := swimsPageData{
		Swims:     swims,
		Offset:    offset,
		Sort:      sort,
		Direction: direction,
		LoadMore:  newLoadMoreData(len(swims) == limit, limit, sort, direction),
	}

	app.render(w, r, http.StatusOK, swimsTemplate, app.newTemplateData(r, data))
}

func (app *application) storeSwim(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}

	date, err := time.Parse("2006-01-02", r.PostForm.Get("date"))
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}

	distanceM, err := strconv.Atoi(r.PostForm.Get("distance_m"))
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if distanceM <= 0 {
		app.logger.Error("invalid distance value")
		app.clientError(w, http.StatusBadRequest)
		return
	}

	assessment, err := strconv.Atoi(r.PostForm.Get("assessment"))
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if assessment < 0 || assessment > 2 {
		app.logger.Error("invalid assessment value")
		app.clientError(w, http.StatusBadRequest)
		return
	}

	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")
	err = app.swims.Insert(date, distanceM, assessment, userId)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.sessionManager.Put(r.Context(), "flashText", "Successfully created!")

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (app *application) updateSwim(w http.ResponseWriter, r *http.Request) {
	params := httprouter.ParamsFromContext(r.Context())
	swimID, err := strconv.Atoi(params.ByName("id"))
	if err != nil || swimID <= 0 {
		app.notFound(w)
		return
	}

	err = r.ParseForm()
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}

	date, err := time.Parse("2006-01-02", r.PostForm.Get("date"))
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}

	distanceM, err := strconv.Atoi(r.PostForm.Get("distance_m"))
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if distanceM <= 0 {
		app.logger.Error("invalid distance value")
		app.clientError(w, http.StatusBadRequest)
		return
	}

	assessment, err := strconv.Atoi(r.PostForm.Get("assessment"))
	if err != nil {
		app.logger.Error(err.Error())
		app.clientError(w, http.StatusBadRequest)
		return
	}
	if assessment < 0 || assessment > 2 {
		app.logger.Error("invalid assessment value")
		app.clientError(w, http.StatusBadRequest)
		return
	}

	sort := normalizeSwimSortValue(r.PostForm.Get("sort"))
	direction := normalizeSortDirectionValue(r.PostForm.Get("direction"))

	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")
	err = app.swims.Update(swimID, userId, date, distanceM, assessment)
	if err != nil {
		if errors.Is(err, models.ErrNoRecord) {
			app.notFound(w)
		} else {
			app.serverError(w, r, err)
		}
		return
	}

	app.sessionManager.Put(r.Context(), "flashText", "Successfully updated!")
	app.sessionManager.Put(r.Context(), "flashType", "flash-success")

	values := url.Values{}
	values.Set("sort", sort)
	values.Set("direction", direction)

	http.Redirect(w, r, "/swims?"+values.Encode(), http.StatusSeeOther)
}

func (app *application) deleteSwim(w http.ResponseWriter, r *http.Request) {
	params := httprouter.ParamsFromContext(r.Context())
	swimID, err := strconv.Atoi(params.ByName("id"))
	if err != nil || swimID <= 0 {
		app.notFound(w)
		return
	}

	userId := app.sessionManager.GetInt(r.Context(), "authenticatedUserID")
	err = app.swims.Delete(swimID, userId)
	if err != nil {
		if errors.Is(err, models.ErrNoRecord) {
			app.notFound(w)
		} else {
			app.serverError(w, r, err)
		}
		return
	}

	app.sessionManager.Put(r.Context(), "flashText", "Successfully deleted!")
	app.sessionManager.Put(r.Context(), "flashType", "flash-success")

	sort := normalizeSwimSortValue(r.URL.Query().Get("sort"))
	direction := normalizeSortDirectionValue(r.URL.Query().Get("direction"))

	values := url.Values{}
	values.Set("sort", sort)
	values.Set("direction", direction)

	http.Redirect(w, r, "/swims?"+values.Encode(), http.StatusSeeOther)
}

// parseYear returns the year from a query value, or fallback if the
// value is missing or not a plausible year.
func parseYear(value string, fallback int) int {
	year, err := strconv.Atoi(value)
	if err != nil || year < 1 || year > 9999 {
		return fallback
	}
	return year
}

// parseOffset returns the pagination offset from a query value,
// limited to the range [0, maxOffset].
func parseOffset(value string) int {
	offset, err := strconv.Atoi(value)
	if err != nil || offset < 0 {
		return 0
	}
	return min(offset, maxOffset)
}

func parseSwimSort(r *http.Request) (string, string) {
	sort := normalizeSwimSortValue(r.URL.Query().Get("sort"))
	direction := normalizeSortDirectionValue(r.URL.Query().Get("direction"))
	return sort, direction
}

func newLoadMoreData(hasMore bool, nextOffset int, sort, direction string) *loadMoreData {
	if !hasMore {
		return nil
	}

	return &loadMoreData{
		NextOffset: nextOffset,
		Sort:       sort,
		Direction:  direction,
	}
}

func normalizeSwimSortValue(sort string) string {
	sort = strings.ToLower(sort)
	if sort != models.SwimSortDate && sort != models.SwimSortDistance && sort != models.SwimSortAssessment {
		return models.SwimSortDate
	}
	return sort
}

func normalizeSortDirectionValue(direction string) string {
	direction = strings.ToLower(direction)
	if direction != models.SortDirectionAsc && direction != models.SortDirectionDesc {
		return models.SortDirectionDesc
	}
	return direction
}
