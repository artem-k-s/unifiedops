package rest

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) getImageSoftware(w http.ResponseWriter, r *http.Request) {
	_, page, ok := api.readImageSoftware(w, r)
	if ok {
		respondJSON(w, http.StatusOK, page)
	}
}

func (api *API) webImageSoftware(w http.ResponseWriter, r *http.Request) {
	search, page, ok := api.readImageSoftware(w, r)
	if !ok {
		return
	}
	previous, next := "", ""
	if page.Page > 1 {
		previous = imageSoftwareURL(page.AssetID, search, page.Page-1)
	}
	if len(page.Components) != 0 && (page.Page-1)*int64(page.PageSize)+int64(len(page.Components)) < page.Filtered {
		next = imageSoftwareURL(page.AssetID, search, page.Page+1)
	}
	api.renderTemplate(w, "image-software", map[string]any{
		"Title": "Image Software", "PageTitle": "Image Software", "Active": "assets",
		"User": auth.GetUserFromContext(r.Context()), "Page": page, "Query": search, "PreviousURL": previous, "NextURL": next,
	})
}

func (api *API) readImageSoftware(w http.ResponseWriter, r *http.Request) (string, database.ImageSoftwarePage, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Image software not found")
		return "", database.ImageSoftwarePage{}, false
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid software filters")
		return "", database.ImageSoftwarePage{}, false
	}
	search := strings.TrimSpace(values.Get("q"))
	if !validInventorySearch(search) {
		respondError(w, http.StatusBadRequest, "Invalid software search")
		return "", database.ImageSoftwarePage{}, false
	}
	number, err := parseInventoryPage(values.Get("page"), database.ImageSoftwarePageSize)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid software page")
		return "", database.ImageSoftwarePage{}, false
	}
	user := auth.GetUserFromContext(r.Context())
	page, err := api.db.GetImageSoftware(r.Context(), id.String(), user.TenantID, readViewerID(user), search, number)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Image software not found")
		return search, page, false
	}
	if err != nil {
		log.Printf("read software for image %s: %v", id, err)
		respondError(w, http.StatusInternalServerError, "Failed to read image software")
		return search, page, false
	}
	return search, page, true
}

func imageSoftwareURL(id, search string, page int64) string {
	query := url.Values{}
	if search != "" {
		query.Set("q", search)
	}
	if page != 1 {
		query.Set("page", strconv.FormatInt(page, 10))
	}
	return (&url.URL{Path: "/assets/" + id + "/software", RawQuery: query.Encode()}).String()
}
