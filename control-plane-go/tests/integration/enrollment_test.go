package integration

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/ai-devops/control-plane/api/proto"
	agentgrpc "github.com/ai-devops/control-plane/internal/api/grpc"
	"github.com/ai-devops/control-plane/internal/tlsconfig"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAgentEnrollmentScope(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping PostgreSQL integration test in short mode")
	}
	env := SetupTestEnvironment(t)
	defer env.Cleanup(t)
	// This deadline covers enrollment and all inventory subtests, including race builds.
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	tenant := env.CreateTestTenant(t, "Enrollment Tenant")
	externalTenant := env.CreateTestTenant(t, "External Tenant")
	org := env.CreateTestOrganization(t, tenant, "Enrollment Org")
	otherOrg := env.CreateTestOrganization(t, tenant, "Other Org")
	externalOrg := env.CreateTestOrganization(t, externalTenant, "External Org")

	insertKey := func(tenant, org string) string {
		t.Helper()
		key := uuid.NewString()
		_, err := env.DB.Pool.Exec(ctx, `
			INSERT INTO api_keys (tenant_id, organization_id, key_hash, name)
			VALUES ($1, NULLIF($2, '')::uuid, sha256(convert_to($3, 'UTF8')), 'enrollment test')
		`, tenant, org, key)
		if err != nil {
			t.Fatal("could not create fixture API key")
		}
		return key
	}
	key := insertKey(tenant, org)
	otherKey := insertKey(tenant, otherOrg)
	externalKey := insertKey(externalTenant, externalOrg)
	unscopedKey := insertKey(tenant, "")
	inconsistentKey := insertKey(externalTenant, org)
	expiredKey := insertKey(tenant, org)
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE api_keys SET expires_at = NOW() - INTERVAL '1 hour' WHERE key_hash = sha256(convert_to($1, 'UTF8'))", expiredKey); err != nil {
		t.Fatal("could not expire fixture API key")
	}

	certPath := func(path string) string {
		return filepath.Join("..", "..", "testdata", "certs", path)
	}
	serverTLS, err := tlsconfig.ServerConfig(certPath("server/server.pem"), certPath("server/server-key.pem"), certPath("ca/ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := agentgrpc.NewServerWithTLS(env.DB, nil, grpc.Creds(credentials.NewTLS(serverTLS)))
	defer server.GracefulStop()
	serviceRestartKey := configureServiceRestartSigner(t, server)
	go func() { _ = server.Serve(listener) }()

	newClient := func(cert, privateKey string) pb.AgentServiceClient {
		t.Helper()
		config, err := tlsconfig.ClientConfig(certPath(cert), certPath(privateKey), certPath("ca/ca.pem"))
		if err != nil {
			t.Fatal(err)
		}
		conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(config)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return pb.NewAgentServiceClient(conn)
	}
	client := newClient("client/client.pem", "client/client-key.pem")
	secondClient := newClient("server/server.pem", "server/server-key.pem")

	withKey := func(key string) context.Context {
		return metadata.AppendToOutgoingContext(ctx, "x-agent-api-key", key)
	}
	checkCode := func(err error, want codes.Code) {
		t.Helper()
		if got := status.Code(err); got != want {
			t.Fatalf("got %s, want %s (%v)", got, want, err)
		}
	}

	request := &pb.RegisterRequest{Hostname: "shared-hostname", Platform: "linux"}
	_, err = client.Register(ctx, request)
	checkCode(err, codes.Unauthenticated)
	for _, invalid := range []string{unscopedKey, inconsistentKey, expiredKey, uuid.NewString()} {
		_, err = client.Register(withKey(invalid), request)
		checkCode(err, codes.PermissionDenied)
	}
	for _, invalid := range []context.Context{withKey(strings.Repeat("x", 256)), metadata.AppendToOutgoingContext(withKey(key), "x-agent-api-key", key)} {
		_, err = client.Register(invalid, request)
		checkCode(err, codes.Unauthenticated)
	}
	first, err := client.Register(withKey(key), request)
	checkCode(err, codes.OK)
	if first.GetStatus() != "pending" {
		t.Fatalf("got registration status %q, want pending", first.GetStatus())
	}
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE agents SET status = 'active' WHERE id = $1", first.GetAgentId()); err != nil {
		t.Fatal(err)
	}
	retry, err := client.Register(withKey(key), request)
	checkCode(err, codes.OK)
	if retry.GetAgentId() != first.GetAgentId() || retry.GetStatus() != "active" {
		t.Fatal("repeat registration changed the agent ID or approval status")
	}
	renewed := newClient("client/renewed.pem", "client/client-key.pem")
	renewedRegistration, err := renewed.Register(withKey(key), request)
	checkCode(err, codes.OK)
	if renewedRegistration.GetAgentId() != first.GetAgentId() || renewedRegistration.GetStatus() != "active" {
		t.Fatal("certificate renewal changed agent identity or approval")
	}
	for _, wrongKey := range []string{otherKey, externalKey, expiredKey} {
		_, err = client.Register(withKey(wrongKey), request)
		checkCode(err, codes.PermissionDenied)
	}
	second, err := secondClient.Register(withKey(externalKey), request)
	checkCode(err, codes.OK)
	if second.GetAgentId() == first.GetAgentId() {
		t.Fatal("duplicate hostname reused an agent from another tenant")
	}

	heartbeat := &pb.HeartbeatRequest{AgentId: first.GetAgentId()}
	for _, wrongKey := range []string{otherKey, externalKey, expiredKey} {
		_, err = client.Heartbeat(withKey(wrongKey), heartbeat)
		checkCode(err, codes.PermissionDenied)
	}
	_, err = secondClient.Heartbeat(withKey(key), heartbeat)
	checkCode(err, codes.PermissionDenied)
	_, err = client.Heartbeat(withKey(key), &pb.HeartbeatRequest{AgentId: second.GetAgentId()})
	checkCode(err, codes.PermissionDenied)
	var actualTenant, actualOrg string
	var lastHeartbeat *time.Time
	err = env.DB.Pool.QueryRow(ctx, "SELECT tenant_id, organization_id, last_heartbeat FROM agents WHERE id = $1", first.GetAgentId()).Scan(&actualTenant, &actualOrg, &lastHeartbeat)
	if err != nil || actualTenant != tenant || actualOrg != org || lastHeartbeat != nil {
		t.Fatalf("unexpected agent scope or heartbeat after denied requests: %s %s %v (%v)", actualTenant, actualOrg, lastHeartbeat, err)
	}
	_, err = client.Heartbeat(withKey(key), heartbeat)
	checkCode(err, codes.OK)
	err = env.DB.Pool.QueryRow(ctx, "SELECT last_heartbeat FROM agents WHERE id = $1", first.GetAgentId()).Scan(&lastHeartbeat)
	if err != nil || lastHeartbeat == nil {
		t.Fatalf("heartbeat was not saved: %v", err)
	}
	// Exercise the real transport limit and verify the connection remains usable.
	_, err = client.ReportInventory(withKey(key), &pb.InventoryReport{
		AgentId: first.GetAgentId(), CollectedAt: timestamppb.Now(),
		OperatingSystem: &pb.OperatingSystem{Name: strings.Repeat("x", 4<<20)},
	})
	checkCode(err, codes.ResourceExhausted)
	t.Run("inventory", func(t *testing.T) {
		testInventoryRoundTrip(t, env, client, secondClient, first.GetAgentId(),
			withKey(key), withKey(otherKey), withKey(externalKey), tenant, org, otherOrg, externalTenant, externalOrg)
	})
	t.Run("docker inventory", func(t *testing.T) {
		testDockerInventoryRoundTrip(t, env, client, withKey(key), first.GetAgentId(), tenant, org)
	})
	t.Run("VMware inventory", func(t *testing.T) {
		testVMwareInventoryRoundTrip(t, env, client, withKey(key), first.GetAgentId(), tenant, org, otherOrg)
	})
	t.Run("SNMP inventory", func(t *testing.T) {
		testSNMPInventoryRoundTrip(t, env, client, withKey(key), first.GetAgentId(), tenant, org, otherOrg)
	})
	t.Run("service restart delivery", func(t *testing.T) {
		testServiceRestartDelivery(t, env, client, secondClient, withKey(key), withKey(otherKey),
			first.GetAgentId(), tenant, org, serviceRestartKey)
	})
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE api_keys SET status = 'revoked' WHERE key_hash = sha256(convert_to($1, 'UTF8'))", key); err != nil {
		t.Fatal("could not revoke fixture API key")
	}
	_, err = client.Heartbeat(withKey(key), heartbeat)
	checkCode(err, codes.PermissionDenied)

	_, err = client.Register(withKey(key), request)
	checkCode(err, codes.PermissionDenied)
	report := &pb.InventoryReport{AgentId: first.GetAgentId(), CollectedAt: timestamppb.Now(), Hardware: &pb.Hardware{CpuCount: 2}}
	for _, denied := range []string{expiredKey, key} {
		_, err = client.ReportInventory(withKey(denied), report)
		checkCode(err, codes.PermissionDenied)
	}

	// Replacing the organization credential must preserve the agent binding.
	replacement := insertKey(tenant, org)
	_, err = secondClient.Heartbeat(withKey(replacement), heartbeat)
	checkCode(err, codes.PermissionDenied)
	_, err = client.Heartbeat(withKey(replacement), heartbeat)
	checkCode(err, codes.OK)

	_, err = renewed.Heartbeat(withKey(replacement), heartbeat)
	checkCode(err, codes.OK)

	// Expiration must take effect on both already authenticated connections.
	if _, err := env.DB.Pool.Exec(ctx, "UPDATE api_keys SET expires_at = NOW() WHERE key_hash = sha256(convert_to($1, 'UTF8'))", replacement); err != nil {
		t.Fatal("could not expire replacement credential")
	}
	for _, agent := range []pb.AgentServiceClient{client, renewed} {
		_, err = agent.Register(withKey(replacement), request)
		checkCode(err, codes.PermissionDenied)
		_, err = agent.Heartbeat(withKey(replacement), heartbeat)
		checkCode(err, codes.PermissionDenied)
		_, err = agent.ReportInventory(withKey(replacement), report)
		checkCode(err, codes.PermissionDenied)
	}

	t.Run("individual rotation and revocation", func(t *testing.T) {
		id := first.GetAgentId()
		fingerprint := func(name string) string {
			t.Helper()
			pair, err := tls.LoadX509KeyPair(certPath(name+".pem"), certPath(name+"-key.pem"))
			if err != nil {
				t.Fatal(err)
			}
			leaf, err := x509.ParseCertificate(pair.Certificate[0])
			if err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf("%x", sha256.Sum256(leaf.RawSubjectPublicKeyInfo))
		}
		old, next := fingerprint("client/client"), fingerprint("client/rotated")
		defer func() {
			if _, err := env.DB.Pool.Exec(ctx, "DELETE FROM revoked_agent_keys WHERE agent_id=$1", id); err != nil {
				t.Error(err)
			}
		}()
		const retire = "SELECT retire_agent_key($1,$2,$3,$4,$5)"
		deny := func(scope, organization, expected, replacement, code string) {
			t.Helper()
			_, err := env.DB.Pool.Exec(ctx, retire, scope, organization, id, expected, replacement)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != code {
				t.Fatalf("expected SQLSTATE %s, got %v", code, err)
			}
		}
		deny(externalTenant, org, old, next, "P0002")
		deny(tenant, otherOrg, old, next, "P0002")
		deny(tenant, org, old, old, "22023")
		deny(tenant, org, old, fingerprint("server/server"), "23505")
		active := withKey(insertKey(tenant, org))
		rotated := newClient("client/rotated.pem", "client/rotated-key.pem")
		_, err := rotated.Heartbeat(active, heartbeat)
		checkCode(err, codes.PermissionDenied)

		// Abort the audit insert in this transaction only. Both writes must roll back.
		tx, err := env.DB.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "ALTER TABLE audit_log ADD CONSTRAINT test_reject_rotation CHECK (action <> 'agent_key_rotate') NOT VALID"); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, retire, tenant, org, id, old, next)
		var auditErr *pgconn.PgError
		if !errors.As(err, &auditErr) || auditErr.ConstraintName != "test_reject_rotation" {
			t.Fatalf("expected audit failure, got %v", err)
		}
		if err = tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		_, err = client.Heartbeat(active, heartbeat)
		checkCode(err, codes.OK)

		rotation, err := env.DB.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer rotation.Rollback(ctx)
		if _, err = rotation.Exec(ctx, retire, tenant, org, id, old, next); err != nil {
			t.Fatal(err)
		}
		retry := make(chan error, 1)
		go func() { _, err := client.Register(active, request); retry <- err }()
		// Commit only after the concurrent registration actually waits on this rotation.
		deadline := time.Now().Add(5 * time.Second)
		for {
			var waiting bool
			if err := rotation.QueryRow(ctx, `SELECT EXISTS (
				SELECT FROM pg_locks WHERE locktype='advisory' AND NOT granted
				AND pg_backend_pid() = ANY(pg_blocking_pids(pid)))`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("registration did not wait for rotation")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err = rotation.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		checkCode(<-retry, codes.PermissionDenied)
		deny(tenant, org, old, next, "P0002")
		deny(tenant, org, next, old, "23514")
		deniedRPCs := func(agent pb.AgentServiceClient) {
			t.Helper()
			_, err := agent.Register(active, request)
			checkCode(err, codes.PermissionDenied)
			_, err = agent.Heartbeat(active, heartbeat)
			checkCode(err, codes.PermissionDenied)
			_, err = agent.ReportInventory(active, report)
			checkCode(err, codes.PermissionDenied)
			// Verify that revoked key also blocks service restart claims.
			_, err = agent.ClaimServiceRestart(active, &pb.ClaimServiceRestartRequest{AgentId: first.GetAgentId()})
			checkCode(err, codes.PermissionDenied)
		}
		deniedRPCs(client)
		deniedRPCs(renewed)
		deniedRPCs(newClient("client/client.pem", "client/client-key.pem"))
		reg, err := rotated.Register(active, request)
		checkCode(err, codes.OK)
		if reg.GetAgentId() != id || reg.GetStatus() != "active" {
			t.Fatal("rotation changed agent identity or approval")
		}
		_, err = rotated.Heartbeat(active, heartbeat)
		checkCode(err, codes.OK)
		report.CollectedAt = timestamppb.Now()
		_, err = rotated.ReportInventory(active, report)
		checkCode(err, codes.OK)
		if _, err = env.DB.Pool.Exec(ctx, retire, tenant, org, id, next, nil); err != nil {
			t.Fatal(err)
		}
		deniedRPCs(rotated)
		deniedRPCs(newClient("client/rotated.pem", "client/rotated-key.pem"))
		_, err = secondClient.Heartbeat(withKey(externalKey), &pb.HeartbeatRequest{AgentId: second.GetAgentId()})
		checkCode(err, codes.OK)
		var count int
		if err = env.DB.Pool.QueryRow(ctx, `SELECT count(DISTINCT action) FROM audit_log WHERE tenant_id=$1 AND agent_id=$2 AND actor=session_user AND action IN ('agent_key_rotate','agent_key_revoke')`, tenant, id).Scan(&count); err != nil || count != 2 {
			t.Fatalf("missing lifecycle audit: %d %v", count, err)
		}
		_, err = rotated.Register(withKey(externalKey), request)
		checkCode(err, codes.PermissionDenied)
	})

	// Verify that revoked key also blocks service restart claims.
	_, err = client.ClaimServiceRestart(withKey(key), &pb.ClaimServiceRestartRequest{AgentId: first.GetAgentId()})
	checkCode(err, codes.PermissionDenied)
}
