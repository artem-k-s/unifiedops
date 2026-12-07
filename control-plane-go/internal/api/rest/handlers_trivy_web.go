package rest

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (api *API) webTrivyFindings(w http.ResponseWriter, r *http.Request) {
	search, state, page, ok := api.readTrivyImageFindings(w, r)
	if !ok {
		return
	}
	path := "/assets/" + page.AssetID + "/findings"
	filters := url.Values{}
	if search != "" {
		filters.Set("q", search)
	}
	if state != "" {
		filters.Set("state", state)
	}
	previous, next := pagedTrivyLinks(path, filters, page.Page, page.PageSize, len(page.Findings), page.Filtered)
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "trivy-findings", map[string]any{
		"Title": "Image Findings", "PageTitle": "Image Findings", "Active": "assets",
		"User": user, "Page": page, "Query": search, "State": state, "CanManage": user.Role == auth.RoleAdmin,
		"PreviousURL": previous, "NextURL": next, "Notice": trivyDecisionNotice(r),
	})
}

func (api *API) webTrivyExceptions(w http.ResponseWriter, r *http.Request) {
	history, ok := api.readTrivyExceptions(w, r)
	if !ok {
		return
	}
	previous, next := pagedTrivyLinks("/assets/"+history.AssetID+"/finding-exceptions", url.Values{},
		history.Page, history.PageSize, len(history.Entries), history.Total)
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "trivy-exceptions", map[string]any{
		"Title": "Finding Exceptions", "PageTitle": "Finding Exceptions", "Active": "assets",
		"User": user, "History": history, "CanManage": user.Role == auth.RoleAdmin,
		"PreviousURL": previous, "NextURL": next, "Notice": trivyDecisionNotice(r),
	})
}

func (api *API) webCreateTrivyException(w http.ResponseWriter, r *http.Request) {
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	path := "/assets/" + assetID.String() + "/findings"
	r.Body = http.MaxBytesReader(w, r.Body, maxTrivyDecisionBytes)
	if err := r.ParseForm(); err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			http.Error(w, "Exception request is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Redirect(w, r, path+"?decision=invalid", http.StatusSeeOther)
		return
	}
	expiresAt, err := time.Parse("2006-01-02T15:04", r.PostForm.Get("expires_at"))
	if err != nil {
		http.Redirect(w, r, path+"?decision=invalid", http.StatusSeeOther)
		return
	}
	input := trivyDecisionInput{
		FindingID: r.PostForm.Get("finding_id"), Reason: r.PostForm.Get("reason"), ExpiresAt: expiresAt,
	}
	key, err := input.validate()
	if err != nil {
		http.Redirect(w, r, path+"?decision=invalid", http.StatusSeeOther)
		return
	}
	_, err = api.db.CreateTrivyException(r.Context(), assetID.String(), key,
		auth.GetUserFromContext(r.Context()), input.Reason, input.ExpiresAt)
	switch {
	case errors.Is(err, database.ErrTrivyExceptionExists):
		http.Redirect(w, r, path+"?decision=exists", http.StatusSeeOther)
	case errors.Is(err, database.ErrTrivyExceptionExpiry):
		http.Redirect(w, r, path+"?decision=invalid", http.StatusSeeOther)
	case err != nil:
		writeTrivyExceptionError(w, err)
	default:
		http.Redirect(w, r, "/assets/"+assetID.String()+"/finding-exceptions?decision=created", http.StatusSeeOther)
	}
}

func (api *API) webRevokeTrivyException(w http.ResponseWriter, r *http.Request) {
	assetID, assetErr := uuid.Parse(chi.URLParam(r, "assetId"))
	exceptionID, exceptionErr := uuid.Parse(chi.URLParam(r, "exceptionId"))
	if assetErr != nil || exceptionErr != nil {
		http.NotFound(w, r)
		return
	}
	err := api.db.RevokeTrivyException(r.Context(), assetID.String(), exceptionID.String(), auth.GetUserFromContext(r.Context()))
	if writeTrivyExceptionError(w, err) {
		return
	}
	http.Redirect(w, r, "/assets/"+assetID.String()+"/finding-exceptions?decision=revoked", http.StatusSeeOther)
}

func pagedTrivyLinks(path string, filters url.Values, page int64, size, count int, total int64) (previous, next string) {
	pageURL := func(number int64) string {
		if number == 1 {
			filters.Del("page")
		} else {
			filters.Set("page", strconv.FormatInt(number, 10))
		}
		return (&url.URL{Path: path, RawQuery: filters.Encode()}).String()
	}
	if page > 1 {
		previous = pageURL(page - 1)
	}
	if count != 0 && (page-1)*int64(size)+int64(count) < total {
		next = pageURL(page + 1)
	}
	return previous, next
}

func trivyDecisionNotice(r *http.Request) string {
	switch r.URL.Query().Get("decision") {
	case "created":
		return "The exception was recorded."
	case "revoked":
		return "The exception was revoked."
	case "exists":
		return "This finding already has an active exception."
	case "invalid":
		return "Enter a reason and a future expiry in UTC."
	default:
		return ""
	}
}
