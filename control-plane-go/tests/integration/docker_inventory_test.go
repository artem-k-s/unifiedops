package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func testDockerInventoryRoundTrip(t *testing.T, env *TestEnvironment, client pb.AgentServiceClient, ctx context.Context, id, tenant, org string) {
	t.Helper()
	viewer := env.CreateTestUser(t, tenant, "docker-inventory-reader", "docker@example.test", "viewer")
	env.AddUserToOrganization(t, viewer.ID, org, "org_viewer")
	env.LoginUser(t, viewer)

	type dockerGraph struct {
		Assets []struct {
			ID         string `json:"id"`
			Kind       string `json:"kind"`
			Provider   string `json:"provider"`
			Attributes struct {
				RepoDigests []string `json:"repo_digests"`
			} `json:"attributes"`
		} `json:"assets"`
		Relationships []struct {
			Kind   string `json:"kind"`
			Source string `json:"source_id"`
			Target string `json:"target_id"`
		} `json:"relationships"`
	}
	read := func() dockerGraph {
		t.Helper()
		response := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/assets", viewer)
		defer response.Body.Close()
		AssertHTTPStatus(t, response, http.StatusOK)
		var graph dockerGraph
		if err := json.NewDecoder(response.Body).Decode(&graph); err != nil {
			t.Fatal(err)
		}
		return graph
	}

	observed := time.Now().UTC().Truncate(time.Microsecond).Add(5 * time.Second)
	report := &pb.InventoryReport{
		AgentId: id, CollectedAt: timestamppb.New(observed), DockerInventory: &pb.DockerInventory{},
	}
	if _, err := client.ReportInventory(ctx, report); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid Docker snapshot: %v", err)
	}
	imageID := "sha256:" + strings.Repeat("a", 64)
	manifestDigest := "sha256:" + strings.Repeat("b", 64)
	docker := &pb.DockerInventory{
		Engine: &pb.DockerEngine{Version: "29.1", ApiVersion: "1.52", OperatingSystem: "linux", Architecture: "amd64"},
		Containers: []*pb.DockerContainer{
			{Id: "container-1", Names: []string{"fixture"}, ImageId: imageID, State: "exited"},
		},
		Images: []*pb.DockerImage{
			{Id: imageID, RepoTags: []string{"example:latest"}, RepoDigests: []string{"example@" + manifestDigest}},
		},
	}
	report.DockerInventory = docker
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	graph := read()
	if len(graph.Assets) != 4 || len(graph.Relationships) != 4 {
		t.Fatalf("unexpected Docker graph: %+v", graph)
	}
	ids := make(map[string]string)
	for _, asset := range graph.Assets {
		ids[asset.Kind] = asset.ID
		if asset.Kind != "host" && asset.Provider != "docker" {
			t.Fatalf("unexpected Docker provenance: %+v", asset)
		}
		if asset.Kind == "docker_image" && (len(asset.Attributes.RepoDigests) != 1 ||
			asset.Attributes.RepoDigests[0] != "example@"+manifestDigest) {
			t.Fatalf("image digest missing: %+v", asset)
		}
	}
	expected := map[string][2]string{
		"has_docker_engine":      {ids["host"], ids["docker_engine"]},
		"hosts_docker_container": {ids["docker_engine"], ids["docker_container"]},
		"has_docker_image":       {ids["docker_engine"], ids["docker_image"]},
		"uses_docker_image":      {ids["docker_container"], ids["docker_image"]},
	}
	for _, edge := range graph.Relationships {
		if expected[edge.Kind] != [2]string{edge.Source, edge.Target} {
			t.Fatalf("unexpected relationship: %+v", edge)
		}
	}
	t.Run("Trivy import", func(t *testing.T) {
		testTrivyImport(t, env, id, tenant, org, ids["docker_image"], imageID, manifestDigest)
	})
	t.Run("Trivy SBOM", func(t *testing.T) {
		testTrivySBOM(t, env, id, tenant, org, ids["docker_image"], imageID, manifestDigest)
	})
	report.CollectedAt = timestamppb.New(observed.Add(time.Second))
	report.DockerInventory = nil
	report.Hardware = &pb.Hardware{CpuCount: 2}
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	if partial := read(); len(partial.Assets) != 4 || len(partial.Relationships) != 4 {
		t.Fatalf("unavailable Docker collection retired assets: %+v", partial)
	}

	report.CollectedAt = timestamppb.New(observed.Add(2 * time.Second))
	report.DockerInventory = &pb.DockerInventory{Engine: docker.Engine}
	if _, err := client.ReportInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	empty := read()
	if len(empty.Assets) != 2 || len(empty.Relationships) != 1 || empty.Relationships[0].Target != ids["docker_engine"] {
		t.Fatalf("empty Docker collections did not retire workloads and images: %+v", empty)
	}
	retiredSBOM := env.MakeAuthenticatedRequest(t, http.MethodGet, "/api/v1/agents/"+id+"/assets/"+ids["docker_image"]+"/sbom/trivy", viewer)
	defer retiredSBOM.Body.Close()
	AssertHTTPStatus(t, retiredSBOM, http.StatusNotFound)
}
