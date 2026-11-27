package commands

import (
	"os"
	"testing"
)

// TestNewProcessor_WithAPIKey_Success verifies processor creation with valid API key
func TestNewProcessor_WithAPIKey_Success(t *testing.T) {
	// Arrange
	testAPIKey := "test-api-key-12345-secure"
	os.Setenv("AGENT_API_KEY", testAPIKey)
	defer os.Unsetenv("AGENT_API_KEY")
	
	// Act
	processor := NewProcessor("test-agent-01", "http://localhost:8444")
	
	// Assert
	if processor == nil {
		t.Fatal("Expected processor to be created, got nil")
	}
	
	if processor.apiKey != testAPIKey {
		t.Errorf("Expected API key %s, got %s", testAPIKey, processor.apiKey)
	}
	
	if processor.agentID != "test-agent-01" {
		t.Errorf("Expected agentID test-agent-01, got %s", processor.agentID)
	}
	
	if processor.serverURL != "http://localhost:8444" {
		t.Errorf("Expected serverURL http://localhost:8444, got %s", processor.serverURL)
	}
}

// TestNewProcessor_NoAPIKey_ShouldFail verifies that processor fails without API key
// Note: This test documents expected behavior but cannot directly test log.Fatal
// In production code, NewProcessor will call log.Fatal and exit process
// For testability, consider refactoring to return error instead of Fatal
func TestNewProcessor_NoAPIKey_ExpectedBehavior(t *testing.T) {
	// Ensure AGENT_API_KEY is not set
	os.Unsetenv("AGENT_API_KEY")
	
	// Document expected behavior:
	// In production: NewProcessor will call log.Fatal and exit
	// Security requirement: No default API key fallback
	// Agent MUST NOT start without explicit AGENT_API_KEY configuration
	
	t.Log("DOCUMENTED BEHAVIOR:")
	t.Log("  - NewProcessor without AGENT_API_KEY calls log.Fatal")
	t.Log("  - Process exits with error message")
	t.Log("  - No default API key fallback")
	t.Log("  - See docs/SECURITY_BLOCKERS.md")
	
	// TODO Phase 0.1: Refactor NewProcessor to return (*Processor, error)
	// This would allow proper unit testing without process exit
}

// TestProcessor_APIKeyNotEmpty verifies API key is never empty after creation
func TestProcessor_APIKeyNotEmpty(t *testing.T) {
	testAPIKey := "secure-key-abc123"
	os.Setenv("AGENT_API_KEY", testAPIKey)
	defer os.Unsetenv("AGENT_API_KEY")
	
	processor := NewProcessor("agent-01", "http://localhost:8444")
	
	if processor.apiKey == "" {
		t.Error("API key should never be empty")
	}
	
	if processor.apiKey == "aidevops_default_agent_key_change_me_in_production" {
		t.Error("Default API key should not be used (security violation)")
	}
}
