package client

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"github.com/ai-devops/infra-agent/internal/executor"
	pb "github.com/ai-devops/infra-agent/pkg/proto"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (c *GRPCClient) StartServiceRestarts(ctx context.Context, agentID string) error {
	path := os.Getenv("AGENT_SERVICE_RESTART_PUBLIC_KEY_FILE")
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("expected a single service restart public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return err
	}
	public, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return errors.New("expected an Ed25519 service restart public key")
	}
	agent, err := uuid.Parse(agentID)
	if err != nil {
		return err
	}
	tenant, err := uuid.Parse(os.Getenv("AGENT_SERVICE_RESTART_TENANT_ID"))
	if err != nil {
		return err
	}
	organization, err := uuid.Parse(os.Getenv("AGENT_SERVICE_RESTART_ORGANIZATION_ID"))
	if err != nil {
		return err
	}
	restarter, err := executor.NewServiceRestarter(executor.ServiceRestartConfig{
		TenantID: tenant, OrganizationID: organization, AgentID: agent,
		AgentKeySHA256: c.certificateFingerprint, SigningKey: public,
		AllowedUnits:    strings.Split(os.Getenv("AGENT_SERVICE_RESTART_ALLOWED_UNITS"), ","),
		ReplayDirectory: os.Getenv("AGENT_SERVICE_RESTART_REPLAY_DIRECTORY"),
	})
	if err != nil {
		return err
	}
	go c.pollServiceRestarts(ctx, agent.String(), restarter.RestartWithJobID)
	return nil
}

func (c *GRPCClient) pollServiceRestarts(ctx context.Context, agentID string,
	restart func(context.Context, []byte, []byte) (uuid.UUID, error)) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pollCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		job, err := c.client.ClaimServiceRestart(pollCtx, &pb.ClaimServiceRestartRequest{AgentId: agentID})
		cancel()
		switch status.Code(err) {
		case codes.Unimplemented, codes.FailedPrecondition:
			log.Print("Service restart delivery disabled by server")
			return
		case codes.OK:
		default:
			log.Printf("Service restart claim failed: %s", status.Code(err))
			continue
		}
		if len(job.GetPayload()) == 0 {
			continue
		}
		jobID, err := restart(ctx, job.GetPayload(), job.GetSignature())
		if jobID == uuid.Nil {
			log.Print("Rejected service restart job before execution")
			continue
		}
		outcome := pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_SUCCEEDED
		if err != nil {
			outcome = pb.ServiceRestartOutcome_SERVICE_RESTART_OUTCOME_UNKNOWN
			log.Printf("Service restart job %s did not confirm active state", jobID)
		}
		report := &pb.ReportServiceRestartRequest{AgentId: agentID, JobId: jobID.String(), Outcome: outcome}
		for range 3 {
			reportCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, err = c.client.ReportServiceRestart(reportCtx, report)
			cancel()
			if err == nil || (status.Code(err) != codes.Unavailable && status.Code(err) != codes.DeadlineExceeded) {
				break
			}
		}
		if err != nil {
			log.Printf("Service restart job %s result not acknowledged: %s", jobID, status.Code(err))
		}
	}
}
