package rest

import (
	"net/http"
	"os"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/backup"
)

// backupStatus reads the receipt produced by the existing pilot backup
// procedure. The path is deployment configuration, never a request parameter, so
// a caller cannot point the server at an arbitrary file.
func backupStatus() backup.Status {
	return backup.Read(
		os.Getenv("UNIFIEDOPS_BACKUP_RECEIPT_FILE"),
		os.Getenv("UNIFIEDOPS_BACKUP_ARCHIVE_DIR"),
	)
}

// webBackupReport renders the manager view of backup state.
func (api *API) webBackupReport(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUserFromContext(r.Context())
	api.renderTemplate(w, "backup-status", map[string]interface{}{
		"Title":     "Backup",
		"PageTitle": "Backup",
		"Active":    "backup-status",
		"User":      user,
	})
}

// getBackupReport returns the last verified backup and whether it is overdue.
// Backups protect the whole installation, so the report is installation-wide and
// carries no organization scope; it never invents a per-organization breakdown.
func (api *API) getBackupReport(w http.ResponseWriter, r *http.Request) {
	if user := auth.GetUserFromContext(r.Context()); user == nil {
		respondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	status := backupStatus()
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"backup": status,
		"scope": map[string]interface{}{
			"installation_wide": true,
			"per_organization":  false,
			"covered":           []string{"PostgreSQL domain database (all organizations)"},
			"not_covered":       []string{"agent endpoints", "gateway configuration", "external monitoring stack volumes"},
		},
	})
}
