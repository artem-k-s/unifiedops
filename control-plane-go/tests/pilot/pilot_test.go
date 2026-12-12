package pilot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/ai-devops/control-plane/internal/tlsconfig"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Only the isolated Docker test supplies these endpoints and disposable credentials.
func TestPilotEnrollment(t *testing.T) {
	dir := os.Getenv("PILOT_E2E_DIR")
	if dir == "" {
		t.Skip("run via tests/deployment/pilot-archive.sh")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cfg, err := tlsconfig.ClientConfig(dir+"/pki/clients/agent.pem", dir+"/pki/clients/agent-key.pem", dir+"/pki/ca/ca.pem")
	if err != nil {
		t.Fatal(err)
	}
	web := cfg.Clone()
	web.Certificates = nil
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: web}, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	call := func(method, path, body string, want int, out any) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, "https://"+os.Getenv("PILOT_E2E_WEB")+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if path == "/login" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.StatusCode, want)
		}
		if path == "/login" && res.Header.Get("Location") != "/" {
			t.Fatal("login failed")
		}
		if out != nil {
			if err = json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}
	pass, err := os.ReadFile(dir + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/login", url.Values{"username": {"pilot-admin"}, "password": {strings.TrimSpace(string(pass))}}.Encode(), 303, nil)
	checkInventory := func(path string) {
		var result struct {
			Report struct {
				Hardware struct {
					CPU int `json:"cpu_count"`
				}
			}
		}
		call("GET", path+"/inventory", "", 200, &result)
		if result.Report.Hardware.CPU != 4 {
			t.Fatal("inventory did not round-trip")
		}
	}
	if id, err := os.ReadFile(dir + "/agent-id"); err == nil {
		checkInventory("/api/v1/agents/" + string(id))
		return
	}
	var org struct{ Data struct{ ID string } }
	call("POST", "/api/v1/organizations", `{"name":"Pilot","slug":"pilot-check"}`, 201, &org)
	if org.Data.ID == "" {
		t.Fatal("missing organization")
	}
	var key struct{ Key string }
	call("POST", "/api/v1/api-keys", `{"name":"pilot","organization_id":"`+org.Data.ID+`"}`, 201, &key)
	if key.Key == "" {
		t.Fatal("missing key")
	}
	conn, err := grpc.NewClient(os.Getenv("PILOT_E2E_GRPC"), grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rpc := pb.NewAgentServiceClient(conn)
	auth := metadata.AppendToOutgoingContext(ctx, "x-agent-api-key", key.Key)
	req := &pb.RegisterRequest{Hostname: "pilot-e2e", Platform: "linux"}
	agent, err := rpc.Register(auth, req)
	if err != nil || agent.GetStatus() != "pending" {
		t.Fatalf("register: %v, %s", err, agent.GetStatus())
	}
	path := "/api/v1/agents/" + agent.AgentId
	call("POST", path+"/approve", "", 200, nil)
	active, err := rpc.Register(auth, req)
	if err != nil || active.GetAgentId() != agent.AgentId || active.GetStatus() != "active" {
		t.Fatalf("approval: %v", err)
	}
	if _, err = rpc.Heartbeat(auth, &pb.HeartbeatRequest{AgentId: agent.AgentId}); err != nil {
		t.Fatal(err)
	}
	if _, err = rpc.ReportInventory(auth, &pb.InventoryReport{AgentId: agent.AgentId, CollectedAt: timestamppb.Now(), Hardware: &pb.Hardware{CpuCount: 4}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/agent-id", []byte(agent.AgentId), 0600); err != nil {
		t.Fatal(err)
	}
	checkInventory(path)
}
