package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"control-plane/internal/domain"
)

type Store struct {
	mu       sync.RWMutex
	projects map[string]*domain.Project
	bySlug   map[string]string
	keys     map[string]*domain.APIKey
	byHash   map[string]string
	states   map[string]map[string]domain.ProjectServiceState
	configs  map[string]*domain.TenantConfig
	audits   []domain.AuditLog
}

func New() *Store {
	return &Store{
		projects: make(map[string]*domain.Project),
		bySlug:   make(map[string]string),
		keys:     make(map[string]*domain.APIKey),
		byHash:   make(map[string]string),
		states:   make(map[string]map[string]domain.ProjectServiceState),
		configs:  make(map[string]*domain.TenantConfig),
	}
}

func (s *Store) Ping(_ context.Context) error { return nil }

func (s *Store) CreateProject(_ context.Context, p *domain.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.bySlug[p.Slug]; exists {
		return domain.ErrSlugConflict
	}
	cp := *p
	s.projects[cp.ID] = &cp
	s.bySlug[cp.Slug] = cp.ID
	return nil
}

func (s *Store) GetProject(_ context.Context, idOrSlug string) (*domain.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if p, ok := s.projects[idOrSlug]; ok {
		cp := *p
		return &cp, nil
	}
	if id, ok := s.bySlug[idOrSlug]; ok {
		cp := *s.projects[id]
		return &cp, nil
	}
	return nil, domain.ErrProjectNotFound
}

func (s *Store) ListProjects(_ context.Context) ([]*domain.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*domain.Project, 0, len(s.projects))
	for _, p := range s.projects {
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) UpdateProject(_ context.Context, id, name string, status domain.ProjectStatus) (*domain.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[id]
	if !ok {
		return nil, domain.ErrProjectNotFound
	}
	if name != "" {
		p.Name = name
	}
	if status != "" {
		p.Status = status
	}
	p.UpdatedAt = time.Now().UTC()
	cp := *p
	return &cp, nil
}

func (s *Store) CreateAPIKey(_ context.Context, k *domain.APIKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *k
	s.keys[cp.ID] = &cp
	s.byHash[cp.KeyHash] = cp.ID
	return nil
}

func (s *Store) ListAPIKeys(_ context.Context, projectID string) ([]*domain.APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*domain.APIKey
	for _, k := range s.keys {
		if k.ProjectID == projectID {
			cp := *k
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) GetAPIKeyByHash(_ context.Context, hash string) (*domain.APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byHash[hash]
	if !ok {
		return nil, domain.ErrKeyInvalid
	}
	cp := *s.keys[id]
	return &cp, nil
}

func (s *Store) RevokeAPIKey(_ context.Context, projectID, keyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.keys[keyID]
	if !ok || k.ProjectID != projectID {
		return domain.ErrKeyNotFound
	}
	now := time.Now().UTC()
	k.Status = "REVOKED"
	k.RevokedAt = &now
	return nil
}

func (s *Store) UpsertServiceState(_ context.Context, st domain.ProjectServiceState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.states[st.ProjectID] == nil {
		s.states[st.ProjectID] = make(map[string]domain.ProjectServiceState)
	}
	now := time.Now().UTC()
	st.UpdatedAt = now
	if st.Status == domain.StateProvisioned && st.ProvisionedAt == nil {
		st.ProvisionedAt = &now
	}
	s.states[st.ProjectID][st.ServiceName] = st
	return nil
}

func (s *Store) ListServiceStates(_ context.Context, projectID string) ([]domain.ProjectServiceState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.states[projectID]
	out := make([]domain.ProjectServiceState, 0, len(m))
	for _, st := range m {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ServiceName < out[j].ServiceName })
	return out, nil
}

func (s *Store) UpsertTenantConfig(_ context.Context, projectID string, cfg map[string]any, encryptedSecrets string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing := s.configs[projectID]
	enc := encryptedSecrets
	if enc == "" && existing != nil {
		enc = existing.EncryptedSecrets
	}
	s.configs[projectID] = &domain.TenantConfig{
		ProjectID:        projectID,
		Config:           cfg,
		EncryptedSecrets: enc,
		UpdatedAt:        time.Now().UTC(),
	}
	return nil
}

func (s *Store) GetTenantConfig(_ context.Context, projectID string) (*domain.TenantConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tc, ok := s.configs[projectID]
	if !ok {
		return &domain.TenantConfig{ProjectID: projectID, Config: map[string]any{}}, nil
	}
	cp := *tc
	return &cp, nil
}

func (s *Store) AppendAuditLog(_ context.Context, entry domain.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry.ID = int64(len(s.audits) + 1)
	entry.CreatedAt = time.Now().UTC()
	s.audits = append(s.audits, entry)
	return nil
}

func (s *Store) ListAuditLogs(_ context.Context, projectID string, limit int) ([]domain.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	var out []domain.AuditLog
	for i := len(s.audits) - 1; i >= 0 && len(out) < limit; i-- {
		if projectID != "" && s.audits[i].ProjectID != projectID {
			continue
		}
		out = append(out, s.audits[i])
	}
	return out, nil
}
