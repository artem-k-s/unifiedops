package registration

import (
	"context"
	"fmt"
	"log"

	"github.com/ai-devops/infra-agent/internal/config"
	"github.com/ai-devops/infra-agent/internal/identity"
)

type Registrar struct {
	config *config.Config
}

func NewRegistrar(cfg *config.Config) *Registrar {
	return &Registrar{config: cfg}
}

func (r *Registrar) Register(ctx context.Context, id *identity.Identity) (string, error) {
	// TODO: Implement gRPC call to Control Plane
	log.Printf("Sending registration request for %s", id.Hostname)
	
	// Placeholder
	return "pending-agent-id", fmt.Errorf("gRPC client not implemented yet")
}

func (r *Registrar) CheckApproval(ctx context.Context, agentID string) (bool, string, error) {
	// TODO: Check if agent is approved and get certificate
	return false, "", fmt.Errorf("not implemented")
}
