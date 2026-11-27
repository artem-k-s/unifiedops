package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/ai-devops/infra-agent/internal/executor"
)

type Command struct {
	ID             string `json:"id"`
	AgentID        string `json:"agent_id"`
	Command        string `json:"command"`
	Status         string `json:"status"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type CommandResult struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Error    string `json:"error"`
}

type Processor struct {
	agentID      string
	serverURL    string
	pollInterval time.Duration
	apiKey       string
}

func NewProcessor(agentID, serverURL string) *Processor {
	// Get API key from environment variable
	apiKey := os.Getenv("AGENT_API_KEY")
	if apiKey == "" {
		// SECURITY FIX Phase 0: No default API key fallback
		// Every agent MUST have explicit API key configured
		log.Fatal("❌ AGENT_API_KEY environment variable is required. No default key allowed.")
		log.Fatal("❌ Generate API key through Control Plane UI or API.")
		log.Fatal("❌ See docs/SECURITY_BLOCKERS.md for details.")
	}
	
	return &Processor{
		agentID:      agentID,
		serverURL:    serverURL,
		pollInterval: 10 * time.Second, // Check every 10 seconds
		apiKey:       apiKey,
	}
}

// Start begins processing commands in background
// SECURITY: Command execution is DISABLED in Phase 0
// See docs/SECURITY_BLOCKERS.md
func (p *Processor) Start(ctx context.Context) {
	log.Println("⚠️  ========================================")
	log.Println("⚠️  Command processor is DISABLED")
	log.Println("⚠️  Arbitrary command execution blocked for security")
	log.Println("⚠️  Typed operations will be available in Phase 1")
	log.Println("⚠️  See: docs/SECURITY_BLOCKERS.md")
	log.Println("⚠️  ========================================")
	
	// Wait for context cancellation without processing commands
	<-ctx.Done()
	log.Println("Command processor stopped")
	
	// Original implementation blocked below
	// DO NOT UNCOMMENT without implementing security model from ADR-0002
	
	/*
	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()
	
	log.Println("🔄 Command processor started")
	
	for {
		select {
		case <-ctx.Done():
			log.Println("Command processor stopped")
			return
		case <-ticker.C:
			p.processPendingCommands(ctx)
		}
	}
	*/
}

func (p *Processor) processPendingCommands(ctx context.Context) {
	// Get pending commands
	commands, err := p.fetchPendingCommands(ctx)
	if err != nil {
		log.Printf("Failed to fetch pending commands: %v", err)
		return
	}
	
	if len(commands) == 0 {
		return
	}
	
	log.Printf("📥 Received %d pending command(s)", len(commands))
	
	// Execute each command
	for _, cmd := range commands {
		p.executeCommand(ctx, cmd)
	}
}

func (p *Processor) fetchPendingCommands(ctx context.Context) ([]Command, error) {
	url := fmt.Sprintf("%s/api/v1/agents/%s/commands/pending", p.serverURL, p.agentID)
	
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	
	// Add API key header
	req.Header.Set("X-Agent-API-Key", p.apiKey)
	
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned %d", resp.StatusCode)
	}
	
	var response struct {
		Data []Command `json:"data"`
	}
	
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, err
	}
	
	return response.Data, nil
}

func (p *Processor) executeCommand(ctx context.Context, cmd Command) {
	log.Printf("⚡ Executing command: %s (ID: %s)", cmd.Command, cmd.ID)
	
	// Mark as running
	p.updateCommandStatus(ctx, cmd.ID, "running")
	
	// Execute with timeout
	result := executor.Execute(cmd.Command, cmd.TimeoutSeconds)
	
	log.Printf("✅ Command completed: exit_code=%d", result.ExitCode)
	
	// Send result back
	p.sendResult(ctx, cmd.ID, result)
}

func (p *Processor) updateCommandStatus(ctx context.Context, commandID, status string) {
	url := fmt.Sprintf("%s/api/v1/commands/%s/status", p.serverURL, commandID)
	
	payload := map[string]string{"status": status}
	data, _ := json.Marshal(payload)
	
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	
	http.DefaultClient.Do(req)
}

func (p *Processor) sendResult(ctx context.Context, commandID string, result *executor.Result) {
	url := fmt.Sprintf("%s/api/v1/commands/%s/result", p.serverURL, commandID)
	
	payload := CommandResult{
		ExitCode: result.ExitCode,
		Stdout:   result.Stdout,
		Stderr:   result.Stderr,
		Error:    result.Error,
	}
	
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Failed to marshal result: %v", err)
		return
	}
	
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		log.Printf("Failed to create request: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-API-Key", p.apiKey) // Add API key
	
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("Failed to send result: %v", err)
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode == http.StatusOK {
		log.Printf("📤 Result sent for command %s", commandID)
	} else {
		log.Printf("Failed to send result: status=%d", resp.StatusCode)
	}
}