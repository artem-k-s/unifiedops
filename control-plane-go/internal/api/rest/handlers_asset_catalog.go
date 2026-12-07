package rest

import (
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/google/uuid"
)

const defaultAssetPageSize = 50
const maxAssetPageSize = 100

type assetKind struct{ Value, Label string }

var assetKinds = []assetKind{
	{"host", "Host"},
	{"network_interface", "Network interface"},
	{"service", "Service"},
	{"installed_package", "Installed package"},
	{"docker_engine", "Docker engine"},
	{"docker_container", "Docker container"},
	{"docker_image", "Docker image"},
	{"vmware_vcenter", "vCenter"},
	{"vmware_host", "ESXi host"},
	{"vmware_vm", "VMware virtual machine"},
	{"snmp_device", "SNMP device"},
	{"snmp_interface", "SNMP interface"},
}

type assetCatalogPage struct {
	Assets     []database.AssetCatalogItem `json:"assets"`
	NextCursor string                      `json:"next_cursor,omitempty"`
}

func (api *API) listAssets(w http.ResponseWriter, r *http.Request) {
	_, page, ok := api.readAssetCatalog(w, r)
	if ok {
		respondJSON(w, http.StatusOK, page)
	}
}

func (api *API) webAssetCatalog(w http.ResponseWriter, r *http.Request) {
	filter, page, ok := api.readAssetCatalog(w, r)
	if !ok {
		return
	}
	user := auth.GetUserFromContext(r.Context())
	organizations, err := api.visibleOrganizations(r.Context(), user)
	if err != nil {
		log.Printf("list organizations for asset catalog: %v", err)
		http.Error(w, "Failed to load organizations", http.StatusInternalServerError)
		return
	}
	links := url.Values{}
	organizationID, agentID := "", ""
	if filter.OrganizationID != nil {
		organizationID = *filter.OrganizationID
		links.Set("organization_id", organizationID)
	}
	if filter.AgentID != nil {
		agentID = *filter.AgentID
		links.Set("agent_id", agentID)
	}
	if filter.Kind != "" {
		links.Set("kind", filter.Kind)
	}
	if filter.Search != "" {
		links.Set("q", filter.Search)
	}
	if filter.Observation != "" {
		links.Set("observation", filter.Observation)
	}
	if filter.Limit != defaultAssetPageSize {
		links.Set("limit", strconv.Itoa(filter.Limit))
	}
	firstURL, nextURL := "", ""
	if filter.Before != nil {
		firstURL = (&url.URL{Path: "/assets", RawQuery: links.Encode()}).String()
	}
	if page.NextCursor != "" {
		links.Set("cursor", page.NextCursor)
		nextURL = (&url.URL{Path: "/assets", RawQuery: links.Encode()}).String()
	}
	kindLabels := make(map[string]string, len(assetKinds))
	for _, kind := range assetKinds {
		kindLabels[kind.Value] = kind.Label
	}
	api.renderTemplate(w, "assets", map[string]any{
		"Title": "Assets", "PageTitle": "Assets", "Active": "assets", "User": user,
		"Organizations": organizations, "OrganizationID": organizationID, "AgentID": agentID,
		"Kinds": assetKinds, "KindLabels": kindLabels, "Kind": filter.Kind, "Query": filter.Search, "Observation": filter.Observation,
		"Assets": page.Assets, "FirstURL": firstURL, "NextURL": nextURL,
	})
}

func (api *API) readAssetCatalog(w http.ResponseWriter, r *http.Request) (database.AssetCatalogFilter, assetCatalogPage, bool) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid asset filters")
		return database.AssetCatalogFilter{}, assetCatalogPage{}, false
	}
	filter, err := parseAssetCatalogFilter(values)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return filter, assetCatalogPage{}, false
	}
	user := auth.GetUserFromContext(r.Context())
	viewerID := readViewerID(user)
	if filter.OrganizationID != nil && api.readOrganization(w, r, *filter.OrganizationID) == nil {
		return filter, assetCatalogPage{}, false
	}
	if filter.AgentID != nil {
		visible, err := api.db.AgentVisible(r.Context(), *filter.AgentID, user.TenantID, viewerID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to check agent access")
			return filter, assetCatalogPage{}, false
		}
		if !visible {
			respondError(w, http.StatusNotFound, "Agent not found")
			return filter, assetCatalogPage{}, false
		}
	}

	limit := filter.Limit
	query := filter
	query.Limit++
	assets, err := api.db.ListAssetCatalog(r.Context(), user.TenantID, viewerID, query)
	if err != nil {
		log.Printf("list asset catalog: %v", err)
		respondError(w, http.StatusInternalServerError, "Failed to read assets")
		return filter, assetCatalogPage{}, false
	}
	page := assetCatalogPage{Assets: assets}
	if len(assets) > limit {
		last := assets[limit-1]
		cursor := last.ObservedAt.UTC().Format(time.RFC3339Nano) + "|" + last.ID
		page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(cursor))
		page.Assets = assets[:limit]
	}
	return filter, page, true
}

func parseAssetCatalogFilter(query url.Values) (database.AssetCatalogFilter, error) {
	filter := database.AssetCatalogFilter{
		Kind: query.Get("kind"), Search: strings.TrimSpace(query.Get("q")),
		Observation: query.Get("observation"), Limit: defaultAssetPageSize,
	}
	if filter.Kind != "" && !slices.ContainsFunc(assetKinds, func(kind assetKind) bool {
		return kind.Value == filter.Kind
	}) {
		return filter, errors.New("Unknown asset kind")
	}
	if !validInventorySearch(filter.Search) {
		return filter, errors.New("Invalid asset search")
	}
	if filter.Observation != "" && filter.Observation != "latest" && filter.Observation != "earlier" {
		return filter, errors.New("Unknown asset observation")
	}
	if raw := query.Get("organization_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return filter, errors.New("Invalid organization ID")
		}
		canonical := id.String()
		filter.OrganizationID = &canonical
	}
	if raw := query.Get("agent_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return filter, errors.New("Invalid agent ID")
		}
		canonical := id.String()
		filter.AgentID = &canonical
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxAssetPageSize {
			return filter, errors.New("Asset limit must be between 1 and 100")
		}
		filter.Limit = limit
	}
	if raw := query.Get("cursor"); raw != "" {
		position, err := parseAssetCatalogCursor(raw)
		if err != nil {
			return filter, err
		}
		filter.Before = &position
	}
	return filter, nil
}

func parseAssetCatalogCursor(raw string) (database.AssetCatalogPosition, error) {
	var position database.AssetCatalogPosition
	invalid := errors.New("Invalid asset cursor")
	if len(raw) > 128 {
		return position, invalid
	}
	value, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return position, invalid
	}
	timestamp, rawID, ok := strings.Cut(string(value), "|")
	if !ok {
		return position, invalid
	}
	observed, timeErr := time.Parse(time.RFC3339Nano, timestamp)
	id, idErr := uuid.Parse(rawID)
	if timeErr != nil || idErr != nil {
		return position, invalid
	}
	position.ObservedAt, position.ID = observed, id.String()
	return position, nil
}
