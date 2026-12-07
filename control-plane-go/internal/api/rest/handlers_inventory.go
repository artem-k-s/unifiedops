package rest

import (
	"errors"
	"log"
	"net/http"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/encoding/protojson"
)

func (api *API) getAgentInventory(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Inventory not found")
		return
	}
	user := auth.GetUserFromContext(r.Context())
	inventory, err := api.db.GetAgentInventory(r.Context(), agentID.String(), user.TenantID, readViewerID(user))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(w, http.StatusNotFound, "Inventory not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to read inventory")
		return
	}
	respondJSON(w, http.StatusOK, inventory)
}

func (api *API) webAgentInventory(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	user := auth.GetUserFromContext(r.Context())
	snapshot, err := api.db.GetAgentInventory(r.Context(), agentID, user.TenantID, readViewerID(user))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("read inventory for agent %s: %v", agentID, err)
		http.Error(w, "Failed to read inventory", http.StatusInternalServerError)
		return
	}

	data := map[string]any{
		"Title":     "Agent Inventory",
		"PageTitle": "Agent Inventory",
		"Active":    "agents",
		"User":      user,
		"AgentID":   agentID,
		"Snapshot":  snapshot,
	}
	if err == nil {
		var report pb.InventoryReport
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(snapshot.Report, &report); err != nil {
			log.Printf("decode inventory for agent %s: %v", agentID, err)
			http.Error(w, "Failed to read inventory", http.StatusInternalServerError)
			return
		}
		data["Report"] = &report
		data["ServiceCount"] = len(report.GetServiceInventory().GetServices())
		data["PackageCount"] = len(report.GetPackageInventory().GetPackages())
		data["ContainerCount"] = len(report.GetDockerInventory().GetContainers())
		data["ImageCount"] = len(report.GetDockerInventory().GetImages())
		data["VMwareHostCount"] = len(report.GetVmwareInventory().GetHosts())
		data["VMwareVMCount"] = len(report.GetVmwareInventory().GetVirtualMachines())
		data["SNMPInterfaceCount"] = len(report.GetSnmpInventory().GetInterfaces())
	}
	api.renderTemplate(w, "agent-inventory", data)
}
