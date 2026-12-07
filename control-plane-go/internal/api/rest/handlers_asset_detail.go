package rest

import (
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (api *API) getAssetDetail(w http.ResponseWriter, r *http.Request) {
	asset, ok := api.readAssetDetail(w, r)
	if ok {
		respondJSON(w, http.StatusOK, asset)
	}
}

func (api *API) webAssetDetail(w http.ResponseWriter, r *http.Request) {
	asset, ok := api.readAssetDetail(w, r)
	if !ok {
		return
	}
	fields, err := assetProperties(asset)
	if err != nil {
		log.Printf("read properties for asset %s: %v", asset.ID, err)
		http.Error(w, "Failed to read asset properties", http.StatusInternalServerError)
		return
	}
	previous, next := "", ""
	if asset.RelationshipPage > 1 {
		previous = assetRelationshipURL(asset.ID, asset.RelationshipPage-1)
	}
	if asset.RelationshipPage <= math.MaxInt64/database.AssetRelationshipPageSize &&
		asset.RelationshipPage*database.AssetRelationshipPageSize < asset.RelationshipTotal {
		next = assetRelationshipURL(asset.ID, asset.RelationshipPage+1)
	}
	type relationship struct {
		database.AssetRelationship
		Label    string
		PeerType string
	}
	related := make([]relationship, 0, len(asset.Relationships))
	for _, edge := range asset.Relationships {
		related = append(related, relationship{edge, relationshipLabel(edge), assetTypeLabel(edge.PeerKind)})
	}
	api.renderTemplate(w, "asset-detail", map[string]any{
		"Title": "Asset Details", "PageTitle": "Asset Details", "Active": "assets",
		"User": auth.GetUserFromContext(r.Context()), "Asset": asset, "AssetType": assetTypeLabel(asset.Kind),
		"Properties": fields, "Relationships": related, "PreviousURL": previous, "NextURL": next,
	})
}

func (api *API) readAssetDetail(w http.ResponseWriter, r *http.Request) (database.AssetDetail, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Asset not found")
		return database.AssetDetail{}, false
	}
	page := int64(1)
	if raw := r.URL.Query().Get("related_page"); raw != "" {
		page, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || page < 1 || (page-1) > math.MaxInt64/database.AssetRelationshipPageSize {
			respondError(w, http.StatusBadRequest, "Invalid relationship page")
			return database.AssetDetail{}, false
		}
	}

	user := auth.GetUserFromContext(r.Context())
	asset, err := api.db.GetAssetDetail(r.Context(), id.String(), user.TenantID, readViewerID(user), page)
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Asset not found")
		return database.AssetDetail{}, false
	}
	if err != nil {
		log.Printf("read asset %s: %v", id, err)
		respondError(w, http.StatusInternalServerError, "Failed to read asset")
		return database.AssetDetail{}, false
	}
	return asset, true
}

func assetRelationshipURL(id string, page int64) string {
	path := "/assets/" + id
	if page == 1 {
		return path
	}
	return (&url.URL{
		Path: path, RawQuery: url.Values{"related_page": {strconv.FormatInt(page, 10)}}.Encode(),
	}).String()
}
