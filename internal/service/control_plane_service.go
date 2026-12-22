package service

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"control-plane/internal/crypto"
	"control-plane/internal/domain"
)

var validSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$`)

type cachedConfig struct {
	val       *domain.InternalTenantConfig
	expiresAt time.Time
}

// ControlPlaneService orchestrates multi-tenant projects, SHA-256 API keys,
// idempotent one-click downstream provisioning, AES-256-GCM encrypted configs,
// service health aggregation, and audit logging.
type ControlPlaneService struct {
	repo        domain.Repository
	downstream  domain.DownstreamServiceClient
	encryptor   *crypto.Encryptor
	redisPrefix string
	logger      *slog.Logger

	cacheMu sync.RWMutex
	cache   map[string]cachedConfig // keyed by "<redisPrefix>cfg:<tenant_id>"
}

func NewControlPlaneService(
	repo domain.Repository,
	downstream domain.DownstreamServiceClient,
	encryptor *crypto.Encryptor,
	redisPrefix string,
	logger *slog.Logger,
) *ControlPlaneService {
	if redisPrefix == "" {
		redisPrefix = "cp:"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &ControlPlaneService{
		repo:        repo,
		downstream:  downstream,
		encryptor:   encryptor,
		redisPrefix: redisPrefix,
		logger:      logger,
		cache:       make(map[string]cachedConfig),
	}
}

func (s *ControlPlaneService) Ping(ctx context.Context) error { return s.repo.Ping(ctx) }

// --- 1. Project (Tenant) Management ---

func (s *ControlPlaneService) CreateProject(ctx context.Context, actor, slug, name string) (*domain.Project, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	name = strings.TrimSpace(name)
	if !validSlugRe.MatchString(slug) {
		return nil, fmt.Errorf("%w: slug must be 3-50 lowercase alphanumeric/hyphen chars", domain.ErrInvalidInput)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: name is required", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	p := &domain.Project{
		ID:        crypto.NewUUID(),
		Slug:      slug,
		Name:      name,
		Status:    domain.ProjectActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateProject(ctx, p); err != nil {
		return nil, err
	}

	// Initialize PENDING state for all 6 platform services
	for _, svcName := range domain.AllPlatformServices {
		_ = s.repo.UpsertServiceState(ctx, domain.ProjectServiceState{
			ProjectID:   p.ID,
			ServiceName: svcName,
			Status:      domain.StatePending,
		})
	}
	p.ServiceStates, _ = s.repo.ListServiceStates(ctx, p.ID)

	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "project.created",
		ProjectID: p.ID,
		Details:   map[string]any{"slug": p.Slug, "name": p.Name},
	})
	return p, nil
}

func (s *ControlPlaneService) GetProject(ctx context.Context, idOrSlug string) (*domain.Project, error) {
	p, err := s.repo.GetProject(ctx, idOrSlug)
	if err != nil {
		return nil, err
	}
	p.ServiceStates, _ = s.repo.ListServiceStates(ctx, p.ID)
	return p, nil
}

func (s *ControlPlaneService) ListProjects(ctx context.Context) ([]*domain.Project, error) {
	list, err := s.repo.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		p.ServiceStates, _ = s.repo.ListServiceStates(ctx, p.ID)
	}
	return list, nil
}

func (s *ControlPlaneService) UpdateProject(ctx context.Context, actor, id, name string, status domain.ProjectStatus) (*domain.Project, error) {
	if status != "" && status != domain.ProjectActive && status != domain.ProjectSuspended {
		return nil, fmt.Errorf("%w: status must be ACTIVE or SUSPENDED", domain.ErrInvalidInput)
	}
	updated, err := s.repo.UpdateProject(ctx, id, strings.TrimSpace(name), status)
	if err != nil {
		return nil, err
	}
	s.invalidateConfigCache(updated.ID, updated.Slug)
	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "project.updated",
		ProjectID: updated.ID,
		Details:   map[string]any{"name": updated.Name, "status": updated.Status},
	})
	return updated, nil
}

// --- 2. API Key Management (SHA-256 hashed at rest, plaintext shown ONCE) ---

func (s *ControlPlaneService) GenerateAPIKey(ctx context.Context, actor, projectID, name, prefix string) (*domain.CreatedAPIKey, error) {
	p, err := s.repo.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if prefix == "" {
		prefix = "sk_live_"
	}
	if prefix != "pk_live_" && prefix != "sk_live_" && prefix != "pk_test_" && prefix != "sk_test_" {
		return nil, fmt.Errorf("%w: invalid key prefix %q", domain.ErrInvalidInput, prefix)
	}
	if strings.TrimSpace(name) == "" {
		name = "Default Key"
	}

	plaintext, hashHex, hint, err := crypto.GenerateAPIKey(prefix)
	if err != nil {
		return nil, err
	}

	k := &domain.APIKey{
		ID:        "key_" + crypto.NewUUID()[:12],
		ProjectID: p.ID,
		Name:      strings.TrimSpace(name),
		Prefix:    prefix,
		KeyHint:   hint,
		KeyHash:   hashHex,
		Status:    "ACTIVE",
		CreatedAt: time.Now().UTC(),
	}
	if err := s.repo.CreateAPIKey(ctx, k); err != nil {
		return nil, err
	}

	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "api_key.created",
		ProjectID: p.ID,
		Details:   map[string]any{"key_id": k.ID, "prefix": k.Prefix, "hint": k.KeyHint},
	})
	return &domain.CreatedAPIKey{APIKey: *k, PlaintextKey: plaintext}, nil
}

func (s *ControlPlaneService) ListAPIKeys(ctx context.Context, projectID string) ([]*domain.APIKey, error) {
	return s.repo.ListAPIKeys(ctx, projectID)
}

func (s *ControlPlaneService) RevokeAPIKey(ctx context.Context, actor, projectID, keyID string) error {
	if err := s.repo.RevokeAPIKey(ctx, projectID, keyID); err != nil {
		return err
	}
	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "api_key.revoked",
		ProjectID: projectID,
		Details:   map[string]any{"key_id": keyID},
	})
	return nil
}

func (s *ControlPlaneService) RotateAPIKey(ctx context.Context, actor, projectID, oldKeyID string) (*domain.CreatedAPIKey, error) {
	keys, err := s.repo.ListAPIKeys(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var oldKey *domain.APIKey
	for _, k := range keys {
		if k.ID == oldKeyID {
			oldKey = k
			break
		}
	}
	if oldKey == nil {
		return nil, domain.ErrKeyNotFound
	}
	if err := s.repo.RevokeAPIKey(ctx, projectID, oldKeyID); err != nil {
		return nil, err
	}
	created, err := s.GenerateAPIKey(ctx, actor, projectID, oldKey.Name+" (rotated)", oldKey.Prefix)
	if err != nil {
		return nil, err
	}
	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "api_key.rotated",
		ProjectID: projectID,
		Details:   map[string]any{"old_key_id": oldKeyID, "new_key_id": created.ID},
	})
	return created, nil
}

// VerifyAPIKey hashes the provided plaintext key with SHA-256 and checks active key + active project.
func (s *ControlPlaneService) VerifyAPIKey(ctx context.Context, plaintext string) (*domain.Project, *domain.APIKey, error) {
	hash := crypto.HashAPIKey(strings.TrimSpace(plaintext))
	key, err := s.repo.GetAPIKeyByHash(ctx, hash)
	if err != nil || key.Status != "ACTIVE" {
		return nil, nil, domain.ErrKeyInvalid
	}
	proj, err := s.repo.GetProject(ctx, key.ProjectID)
	if err != nil || proj.Status != domain.ProjectActive {
		return nil, nil, domain.ErrKeyInvalid
	}
	return proj, key, nil
}

// --- 3. Idempotent One-Click Provisioning Orchestrator ---

// ProvisionProject iterates through target services and provisions each downstream service.
// Idempotent: skips any service already in PROVISIONED state unless req.Force == true.
func (s *ControlPlaneService) ProvisionProject(ctx context.Context, actor, projectID string, req domain.ProvisionRequest) (*domain.ProvisionResult, error) {
	proj, err := s.repo.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}

	targets := req.Services
	if len(targets) == 0 {
		targets = domain.AllPlatformServices
	}

	existingList, _ := s.repo.ListServiceStates(ctx, proj.ID)
	existingMap := make(map[string]domain.ProjectServiceState, len(existingList))
	for _, st := range existingList {
		existingMap[st.ServiceName] = st
	}

	tc, _ := s.repo.GetTenantConfig(ctx, proj.ID)
	cfgMap := map[string]any{}
	if tc != nil && tc.Config != nil {
		cfgMap = tc.Config
	}

	for _, svcName := range targets {
		if prev, ok := existingMap[svcName]; ok && prev.Status == domain.StateProvisioned && !req.Force {
			// Idempotent skip — already provisioned!
			continue
		}

		ref, provErr := s.downstream.Provision(ctx, svcName, *proj, cfgMap)
		if provErr != nil {
			_ = s.repo.UpsertServiceState(ctx, domain.ProjectServiceState{
				ProjectID:   proj.ID,
				ServiceName: svcName,
				Status:      domain.StateFailed,
				LastError:   provErr.Error(),
			})
			s.logger.Warn("downstream service provisioning failed", "project", proj.Slug, "service", svcName, "err", provErr)
			continue
		}

		_ = s.repo.UpsertServiceState(ctx, domain.ProjectServiceState{
			ProjectID:   proj.ID,
			ServiceName: svcName,
			Status:      domain.StateProvisioned,
			ExternalRef: ref,
			LastError:   "",
		})
	}

	states, err := s.repo.ListServiceStates(ctx, proj.ID)
	if err != nil {
		return nil, err
	}

	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "project.provisioned",
		ProjectID: proj.ID,
		Details:   map[string]any{"services": targets, "force": req.Force},
	})
	return &domain.ProvisionResult{
		ProjectID: proj.ID,
		Slug:      proj.Slug,
		States:    states,
	}, nil
}

// --- 4. Centralized Config & AES-256-GCM Encrypted Secrets ---

func (s *ControlPlaneService) GetTenantConfigView(ctx context.Context, projectID string) (*domain.TenantConfig, error) {
	p, err := s.repo.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tc, err := s.repo.GetTenantConfig(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if tc.EncryptedSecrets != "" {
		dec, err := s.encryptor.DecryptMap(tc.EncryptedSecrets)
		if err == nil {
			masked := make(map[string]string, len(dec))
			for k := range dec {
				masked[k] = "••••••••"
			}
			tc.MaskedSecrets = masked
		}
	}
	return tc, nil
}

func (s *ControlPlaneService) UpdateTenantConfig(ctx context.Context, actor, projectID string, cfg map[string]any, secrets map[string]string) (*domain.TenantConfig, error) {
	p, err := s.repo.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = map[string]any{}
	}

	encStr := ""
	if len(secrets) > 0 {
		// Merge with existing decrypted secrets so blank/masked entries preserve old values
		merged := map[string]string{}
		if prev, err := s.repo.GetTenantConfig(ctx, p.ID); err == nil && prev.EncryptedSecrets != "" {
			if dec, err := s.encryptor.DecryptMap(prev.EncryptedSecrets); err == nil {
				for k, v := range dec {
					merged[k] = v
				}
			}
		}
		for k, v := range secrets {
			if strings.TrimSpace(v) == "" || strings.Contains(v, "••••") {
				continue
			}
			merged[k] = strings.TrimSpace(v)
		}
		enc, err := s.encryptor.EncryptMap(merged)
		if err != nil {
			return nil, err
		}
		encStr = enc
	}

	if err := s.repo.UpsertTenantConfig(ctx, p.ID, cfg, encStr); err != nil {
		return nil, err
	}
	s.invalidateConfigCache(p.ID, p.Slug)

	_ = s.repo.AppendAuditLog(ctx, domain.AuditLog{
		Actor:     actor,
		Action:    "tenant_config.updated",
		ProjectID: p.ID,
		Details:   map[string]any{"config_keys": mapKeys(cfg), "secrets_updated": len(secrets) > 0},
	})
	return s.GetTenantConfigView(ctx, p.ID)
}

// GetInternalTenantConfig serves GET /internal/config/{tenant_id} with short TTL caching (prefix `cp:`).
func (s *ControlPlaneService) GetInternalTenantConfig(ctx context.Context, tenantIDOrSlug string) (*domain.InternalTenantConfig, error) {
	cacheKey := s.redisPrefix + "cfg:" + tenantIDOrSlug
	s.cacheMu.RLock()
	if item, ok := s.cache[cacheKey]; ok && time.Now().Before(item.expiresAt) {
		s.cacheMu.RUnlock()
		return item.val, nil
	}
	s.cacheMu.RUnlock()

	p, err := s.repo.GetProject(ctx, tenantIDOrSlug)
	if err != nil {
		return nil, err
	}
	tc, err := s.repo.GetTenantConfig(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	secrets := map[string]string{}
	if tc.EncryptedSecrets != "" {
		if dec, err := s.encryptor.DecryptMap(tc.EncryptedSecrets); err == nil {
			secrets = dec
		}
	}

	res := &domain.InternalTenantConfig{
		ProjectID: p.ID,
		Slug:      p.Slug,
		Status:    p.Status,
		Config:    tc.Config,
		Secrets:   secrets,
	}

	s.cacheMu.Lock()
	s.cache[cacheKey] = cachedConfig{val: res, expiresAt: time.Now().Add(30 * time.Second)}
	s.cacheMu.Unlock()
	return res, nil
}

// --- 5. Health Aggregator & Audit Logs ---

func (s *ControlPlaneService) CheckAllServicesHealth(ctx context.Context) []domain.ServiceHealth {
	results := make([]domain.ServiceHealth, len(domain.AllPlatformServices))
	var wg sync.WaitGroup
	for i, svcName := range domain.AllPlatformServices {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			results[idx] = s.downstream.CheckHealth(ctx, name)
		}(i, svcName)
	}
	wg.Wait()
	return results
}

func (s *ControlPlaneService) ListAuditLogs(ctx context.Context, projectID string, limit int) ([]domain.AuditLog, error) {
	return s.repo.ListAuditLogs(ctx, projectID, limit)
}

func (s *ControlPlaneService) invalidateConfigCache(id, slug string) {
	s.cacheMu.Lock()
	delete(s.cache, s.redisPrefix+"cfg:"+id)
	delete(s.cache, s.redisPrefix+"cfg:"+slug)
	s.cacheMu.Unlock()
}

func mapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
