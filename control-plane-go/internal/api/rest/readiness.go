package rest

import (
	"context"
	"net/http"
	"time"
)

func (api *API) readinessCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	var schemaReady bool
	if api.db != nil && api.db.Pool != nil {
		err := api.db.Pool.QueryRow(ctx, `
			SELECT to_regclass('public.tenants') IS NOT NULL
				AND to_regclass('public.trivy_host_scans') IS NOT NULL
		`).Scan(&schemaReady)
		if err == nil && schemaReady {
			respondJSON(w, http.StatusOK, map[string]interface{}{"status": "ready"})
			return
		}
	}
	respondJSON(w, http.StatusServiceUnavailable, map[string]interface{}{"status": "unavailable"})
}
