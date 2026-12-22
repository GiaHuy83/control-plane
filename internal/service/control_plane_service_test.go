package service_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"control-plane/internal/adapter/storage/memory"
	"control-plane/internal/crypto"
	"control-plane/internal/domain"
	"control-plane/internal/service"
)

type stubDownstream struct {
	mu          sync.Mutex
	calls       map[string]int
	failService map[string]bool
}

func (s *stubDownstream) Provision(_ context.Context, serviceName string, project domain.Project, _ map[string]any) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[serviceName]++
	if s.failService[serviceName] {
		return "", fmt.Errorf("%s temporarily unavailable", serviceName)
	}
	return serviceName + ":" + project.Slug, nil
}

func (s *stubDownstream) CheckHealth(_ context.Context, serviceName string) domain.ServiceHealth {
	return domain.ServiceHealth{Service: serviceName, Status: "UP", HTTPCode: 200, LatencyMs: 12}
}

func TestControlPlane_APIKeysAndIdempotentProvisioning(t *testing.T) {
	repo := memory.New()
	ds := &stubDownstream{
		calls:       make(map[string]int),
		failService: map[string]bool{"search": true, "chatbot": true},
	}
	svc := service.NewControlPlaneService(repo, ds, crypto.NewEncryptor("test-aes-key"), "cp:", nil)
	ctx := context.Background()

	// 1. Create Project
	proj, err := svc.CreateProject(ctx, "admin", "my-shop", "My Shop")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// 2. Generate, Verify, Rotate & Revoke API Key
	created, err := svc.GenerateAPIKey(ctx, "admin", proj.ID, "Backend Key", "sk_live_")
	if err != nil {
		t.Fatalf("GenerateAPIKey failed: %v", err)
	}
	if _, _, err := svc.VerifyAPIKey(ctx, created.PlaintextKey); err != nil {
		t.Fatalf("VerifyAPIKey failed for valid key: %v", err)
	}

	rotated, err := svc.RotateAPIKey(ctx, "admin", proj.ID, created.ID)
	if err != nil {
		t.Fatalf("RotateAPIKey failed: %v", err)
	}
	// Old key must now be rejected
	if _, _, err := svc.VerifyAPIKey(ctx, created.PlaintextKey); !errors.Is(err, domain.ErrKeyInvalid) {
		t.Fatalf("expected ErrKeyInvalid for rotated-out key, got %v", err)
	}
	// New key must succeed
	if _, _, err := svc.VerifyAPIKey(ctx, rotated.PlaintextKey); err != nil {
		t.Fatalf("VerifyAPIKey failed for rotated key: %v", err)
	}

	// 3. First Provision: 4 succeed, 2 fail (search & chatbot)
	res1, err := svc.ProvisionProject(ctx, "admin", proj.ID, domain.ProvisionRequest{})
	if err != nil {
		t.Fatalf("first ProvisionProject failed: %v", err)
	}
	failedCount := 0
	for _, st := range res1.States {
		if st.Status == domain.StateFailed {
			failedCount++
		}
	}
	if failedCount != 2 {
		t.Fatalf("expected 2 failed services on first run, got %d", failedCount)
	}

	// 4. Fix search & chatbot, then Retry Provision -> MUST NOT re-call already PROVISIONED services!
	ds.failService["search"] = false
	ds.failService["chatbot"] = false

	res2, err := svc.ProvisionProject(ctx, "admin", proj.ID, domain.ProvisionRequest{})
	if err != nil {
		t.Fatalf("retry ProvisionProject failed: %v", err)
	}
	for _, st := range res2.States {
		if st.Status != domain.StateProvisioned {
			t.Fatalf("expected all services PROVISIONED after retry, got %s=%s", st.ServiceName, st.Status)
		}
	}
	if ds.calls["auth"] != 1 || ds.calls["payment"] != 1 || ds.calls["file"] != 1 || ds.calls["notification"] != 1 {
		t.Fatalf("already-provisioned services must be skipped on retry; calls=%+v", ds.calls)
	}
	if ds.calls["search"] != 2 || ds.calls["chatbot"] != 2 {
		t.Fatalf("failed services should have been called twice (initial + retry); calls=%+v", ds.calls)
	}

	// 5. Encrypted Tenant Config & Internal Fetch
	_, err = svc.UpdateTenantConfig(ctx, "admin", proj.ID,
		map[string]any{"file_provider": "r2", "payment_provider": "payos"},
		map[string]string{"custom_smtp_pass": "secret-pass"},
	)
	if err != nil {
		t.Fatalf("UpdateTenantConfig failed: %v", err)
	}
	internalCfg, err := svc.GetInternalTenantConfig(ctx, proj.Slug)
	if err != nil {
		t.Fatalf("GetInternalTenantConfig failed: %v", err)
	}
	if internalCfg.Config["file_provider"] != "r2" || internalCfg.Secrets["custom_smtp_pass"] != "secret-pass" {
		t.Fatalf("unexpected internal config: %+v", internalCfg)
	}

	// 6. Audit logs recorded
	audits, _ := svc.ListAuditLogs(ctx, proj.ID, 20)
	if len(audits) < 5 {
		t.Fatalf("expected at least 5 audit log entries, got %d", len(audits))
	}
}
