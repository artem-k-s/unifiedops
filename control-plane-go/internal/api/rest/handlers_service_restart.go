package rest

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var restartUnitPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:@-]{0,246}\.service$`)

func (api *API) requireServiceRestartEnabled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !api.serviceRestartEnabled {
			respondError(w, http.StatusServiceUnavailable, "Service restart requests are disabled")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (api *API) requestServiceRestart(w http.ResponseWriter, r *http.Request) {
	agent, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Restart target not available")
		return
	}
	var input struct {
		Unit string `json:"unit"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF ||
		!restartUnitPattern.MatchString(input.Unit) || strings.Contains(input.Unit, "@.") {
		respondError(w, http.StatusBadRequest, "Expected one systemd service unit")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	request, err := api.db.RequestServiceRestart(r.Context(), user.TenantID, user.ID, agent.String(), input.Unit)
	writeServiceRestartResponse(w, http.StatusCreated, request, err)
}

func (api *API) approveServiceRestart(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "requestId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Restart request not available")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	request, err := api.db.ApproveServiceRestart(r.Context(), user.TenantID, user.ID, id.String())
	writeServiceRestartResponse(w, http.StatusOK, request, err)
}

func writeServiceRestartResponse(w http.ResponseWriter, status int, request database.ServiceRestartRequest, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Restart request or target not available")
		return
	}
	if err != nil {
		log.Printf("Persist service restart transition: %v", err)
		respondError(w, http.StatusInternalServerError, "Failed to write service restart request")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respondJSON(w, status, request)
}
