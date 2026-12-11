package rest

import (
	"errors"
	"log"
	"net/http"
	"sort"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/encoding/protojson"
)

func (api *API) getAgentServices(w http.ResponseWriter, r *http.Request) {
	agent, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Agent not found")
		return
	}
	agentID := agent.String()
	user := auth.GetUserFromContext(r.Context())
	ctx := r.Context()
	viewerID := readViewerID(user)

	inventory, err := api.db.GetAgentInventory(ctx, agentID, user.TenantID, viewerID)
	if err == nil {
		var report pb.InventoryReport
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(inventory.Report, &report); err != nil {
			log.Printf("Decode service inventory for agent %s: %v", agentID, err)
			respondError(w, http.StatusInternalServerError, "Failed to read services")
			return
		}
		if snapshot := report.GetServiceInventory(); snapshot != nil {
			services := make([]database.Service, 0, len(snapshot.GetServices()))
			for _, service := range snapshot.GetServices() {
				services = append(services, database.Service{
					ID:      uuid.NewSHA1(agent, []byte(service.GetType()+"\x00"+service.GetName())).String(),
					AgentID: agentID, Name: service.GetName(), DisplayName: service.GetDisplayName(),
					Status: service.GetStatus(), Enabled: service.GetEnabled(), ServiceType: service.GetType(),
					DiscoveredAt: inventory.CollectedAt, LastSeenAt: inventory.CollectedAt,
				})
			}
			sort.SliceStable(services, func(i, j int) bool {
				return services[i].Name < services[j].Name
			})
			respondJSON(w, http.StatusOK, services)
			return
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("Read service inventory for agent %s: %v", agentID, err)
		respondError(w, http.StatusInternalServerError, "Failed to read services")
		return
	}

	services, err := api.db.GetServicesByAgent(ctx, agentID, user.TenantID, viewerID)
	if err != nil {
		log.Printf("Read legacy services for agent %s: %v", agentID, err)
		respondError(w, http.StatusInternalServerError, "Failed to read services")
		return
	}
	if services == nil {
		services = []database.Service{}
	}
	respondJSON(w, http.StatusOK, services)
}
