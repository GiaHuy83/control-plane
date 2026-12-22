package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/lib/pq"

	"control-plane/internal/domain"
)

var validSchemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

type Store struct {
	db     *sql.DB
	schema string
}

func New(db *sql.DB, schema string) (*Store, error) {
	if schema == "" {
		schema = "svc_control_plane"
	}
	if !validSchemaRe.MatchString(schema) {
		return nil, fmt.Errorf("invalid schema %q", schema)
	}
	return &Store{db: db, schema: schema}, nil
}

func (s *Store) tbl(name string) string         { return s.schema + "." + name }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) Migrate(ctx context.Context) error {
	stmts := []string{
		fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS %s`, s.schema),
		fmt.Sprintf(`REVOKE ALL ON SCHEMA %s FROM PUBLIC`, s.schema),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id          TEXT PRIMARY KEY,
			slug        TEXT NOT NULL UNIQUE,
			name        TEXT NOT NULL,
			status      TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','SUSPENDED')),
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("projects")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id          TEXT PRIMARY KEY,
			project_id  TEXT NOT NULL REFERENCES %s (id) ON DELETE CASCADE,
			name        TEXT NOT NULL,
			prefix      TEXT NOT NULL CHECK (prefix IN ('pk_live_','sk_live_','pk_test_','sk_test_')),
			key_hint    TEXT NOT NULL,
			key_hash    TEXT NOT NULL UNIQUE,
			status      TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','REVOKED')),
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			revoked_at  TIMESTAMPTZ
		)`, s.tbl("api_keys"), s.tbl("projects")),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_keys_project ON %s (project_id)`, s.schema, s.tbl("api_keys")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			project_id     TEXT NOT NULL REFERENCES %s (id) ON DELETE CASCADE,
			service_name   TEXT NOT NULL CHECK (service_name IN ('auth','payment','notification','file','chatbot','search','geo')),
			status         TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PROVISIONED','FAILED')),
			external_ref   TEXT NOT NULL DEFAULT '',
			last_error     TEXT NOT NULL DEFAULT '',
			provisioned_at TIMESTAMPTZ,
			updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (project_id, service_name)
		)`, s.tbl("project_service_states"), s.tbl("projects")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			project_id        TEXT PRIMARY KEY REFERENCES %s (id) ON DELETE CASCADE,
			config            JSONB NOT NULL DEFAULT '{}'::jsonb,
			encrypted_secrets TEXT NOT NULL DEFAULT '',
			updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("tenant_configs"), s.tbl("projects")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			actor       TEXT NOT NULL,
			action      TEXT NOT NULL,
			project_id  TEXT NOT NULL DEFAULT '',
			details     JSONB NOT NULL DEFAULT '{}'::jsonb,
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("audit_logs")),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_audit_created ON %s (created_at DESC)`, s.schema, s.tbl("audit_logs")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("projects")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("api_keys")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("project_service_states")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("tenant_configs")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("audit_logs")),
	}
	for _, st := range stmts {
		if _, err := s.db.ExecContext(ctx, st); err != nil {
			return fmt.Errorf("migrate failed: %w", err)
		}
	}
	return nil
}

func (s *Store) CreateProject(ctx context.Context, p *domain.Project) error {
	q := fmt.Sprintf(`INSERT INTO %s (id, slug, name, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6)`, s.tbl("projects"))
	_, err := s.db.ExecContext(ctx, q, p.ID, p.Slug, p.Name, string(p.Status), p.CreatedAt, p.UpdatedAt)
	if isUniqueViolation(err) {
		return domain.ErrSlugConflict
	}
	return err
}

func (s *Store) GetProject(ctx context.Context, idOrSlug string) (*domain.Project, error) {
	q := fmt.Sprintf(`SELECT id, slug, name, status, created_at, updated_at FROM %s WHERE id = $1 OR slug = $1`, s.tbl("projects"))
	var p domain.Project
	var st string
	err := s.db.QueryRowContext(ctx, q, idOrSlug).Scan(&p.ID, &p.Slug, &p.Name, &st, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrProjectNotFound
		}
		return nil, err
	}
	p.Status = domain.ProjectStatus(st)
	return &p, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]*domain.Project, error) {
	q := fmt.Sprintf(`SELECT id, slug, name, status, created_at, updated_at FROM %s ORDER BY created_at DESC`, s.tbl("projects"))
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Project
	for rows.Next() {
		var p domain.Project
		var st string
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &st, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.Status = domain.ProjectStatus(st)
		out = append(out, &p)
	}
	return out, rows.Err()
}

func (s *Store) UpdateProject(ctx context.Context, id, name string, status domain.ProjectStatus) (*domain.Project, error) {
	q := fmt.Sprintf(`UPDATE %s SET name = CASE WHEN $1 <> '' THEN $1 ELSE name END,
		status = CASE WHEN $2 <> '' THEN $2 ELSE status END, updated_at = NOW()
		WHERE id = $3 RETURNING id, slug, name, status, created_at, updated_at`, s.tbl("projects"))
	var p domain.Project
	var st string
	err := s.db.QueryRowContext(ctx, q, name, string(status), id).Scan(&p.ID, &p.Slug, &p.Name, &st, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrProjectNotFound
		}
		return nil, err
	}
	p.Status = domain.ProjectStatus(st)
	return &p, nil
}

func (s *Store) CreateAPIKey(ctx context.Context, k *domain.APIKey) error {
	q := fmt.Sprintf(`INSERT INTO %s (id, project_id, name, prefix, key_hint, key_hash, status, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, s.tbl("api_keys"))
	_, err := s.db.ExecContext(ctx, q, k.ID, k.ProjectID, k.Name, k.Prefix, k.KeyHint, k.KeyHash, k.Status, k.CreatedAt)
	return err
}

func (s *Store) ListAPIKeys(ctx context.Context, projectID string) ([]*domain.APIKey, error) {
	q := fmt.Sprintf(`SELECT id, project_id, name, prefix, key_hint, key_hash, status, created_at, revoked_at
		FROM %s WHERE project_id = $1 ORDER BY created_at DESC`, s.tbl("api_keys"))
	rows, err := s.db.QueryContext(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.APIKey
	for rows.Next() {
		var k domain.APIKey
		var rev sql.NullTime
		if err := rows.Scan(&k.ID, &k.ProjectID, &k.Name, &k.Prefix, &k.KeyHint, &k.KeyHash, &k.Status, &k.CreatedAt, &rev); err != nil {
			return nil, err
		}
		if rev.Valid {
			t := rev.Time.UTC()
			k.RevokedAt = &t
		}
		out = append(out, &k)
	}
	return out, rows.Err()
}

func (s *Store) GetAPIKeyByHash(ctx context.Context, hash string) (*domain.APIKey, error) {
	q := fmt.Sprintf(`SELECT id, project_id, name, prefix, key_hint, key_hash, status, created_at, revoked_at
		FROM %s WHERE key_hash = $1`, s.tbl("api_keys"))
	var k domain.APIKey
	var rev sql.NullTime
	err := s.db.QueryRowContext(ctx, q, hash).Scan(&k.ID, &k.ProjectID, &k.Name, &k.Prefix, &k.KeyHint, &k.KeyHash, &k.Status, &k.CreatedAt, &rev)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrKeyInvalid
		}
		return nil, err
	}
	if rev.Valid {
		t := rev.Time.UTC()
		k.RevokedAt = &t
	}
	return &k, nil
}

func (s *Store) RevokeAPIKey(ctx context.Context, projectID, keyID string) error {
	q := fmt.Sprintf(`UPDATE %s SET status = 'REVOKED', revoked_at = NOW() WHERE id = $1 AND project_id = $2`, s.tbl("api_keys"))
	res, err := s.db.ExecContext(ctx, q, keyID, projectID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrKeyNotFound
	}
	return nil
}

func (s *Store) UpsertServiceState(ctx context.Context, st domain.ProjectServiceState) error {
	var provAt any
	if st.Status == domain.StateProvisioned {
		now := time.Now().UTC()
		provAt = now
	}
	q := fmt.Sprintf(`INSERT INTO %s (project_id, service_name, status, external_ref, last_error, provisioned_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (project_id, service_name) DO UPDATE SET
			status = EXCLUDED.status,
			external_ref = CASE WHEN EXCLUDED.external_ref <> '' THEN EXCLUDED.external_ref ELSE %s.external_ref END,
			last_error = EXCLUDED.last_error,
			provisioned_at = COALESCE(EXCLUDED.provisioned_at, %s.provisioned_at),
			updated_at = NOW()`, s.tbl("project_service_states"), s.tbl("project_service_states"), s.tbl("project_service_states"))
	_, err := s.db.ExecContext(ctx, q, st.ProjectID, st.ServiceName, string(st.Status), st.ExternalRef, st.LastError, provAt)
	return err
}

func (s *Store) ListServiceStates(ctx context.Context, projectID string) ([]domain.ProjectServiceState, error) {
	q := fmt.Sprintf(`SELECT project_id, service_name, status, external_ref, last_error, provisioned_at, updated_at
		FROM %s WHERE project_id = $1 ORDER BY service_name ASC`, s.tbl("project_service_states"))
	rows, err := s.db.QueryContext(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ProjectServiceState
	for rows.Next() {
		var st domain.ProjectServiceState
		var status string
		var provAt sql.NullTime
		if err := rows.Scan(&st.ProjectID, &st.ServiceName, &status, &st.ExternalRef, &st.LastError, &provAt, &st.UpdatedAt); err != nil {
			return nil, err
		}
		st.Status = domain.ServiceStateStatus(status)
		if provAt.Valid {
			t := provAt.Time.UTC()
			st.ProvisionedAt = &t
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) UpsertTenantConfig(ctx context.Context, projectID string, cfg map[string]any, encryptedSecrets string) error {
	cfgJSON := []byte("{}")
	if len(cfg) > 0 {
		if b, err := json.Marshal(cfg); err == nil {
			cfgJSON = b
		}
	}
	q := fmt.Sprintf(`INSERT INTO %s (project_id, config, encrypted_secrets, updated_at)
		VALUES ($1,$2,$3,NOW())
		ON CONFLICT (project_id) DO UPDATE SET
			config = EXCLUDED.config,
			encrypted_secrets = CASE WHEN EXCLUDED.encrypted_secrets <> '' THEN EXCLUDED.encrypted_secrets ELSE %s.encrypted_secrets END,
			updated_at = NOW()`, s.tbl("tenant_configs"), s.tbl("tenant_configs"))
	_, err := s.db.ExecContext(ctx, q, projectID, cfgJSON, encryptedSecrets)
	return err
}

func (s *Store) GetTenantConfig(ctx context.Context, projectID string) (*domain.TenantConfig, error) {
	q := fmt.Sprintf(`SELECT project_id, config, encrypted_secrets, updated_at FROM %s WHERE project_id = $1`, s.tbl("tenant_configs"))
	var tc domain.TenantConfig
	var cfgBytes []byte
	err := s.db.QueryRowContext(ctx, q, projectID).Scan(&tc.ProjectID, &cfgBytes, &tc.EncryptedSecrets, &tc.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &domain.TenantConfig{ProjectID: projectID, Config: map[string]any{}}, nil
		}
		return nil, err
	}
	tc.Config = map[string]any{}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &tc.Config)
	}
	return &tc, nil
}

func (s *Store) AppendAuditLog(ctx context.Context, entry domain.AuditLog) error {
	detJSON := []byte("{}")
	if len(entry.Details) > 0 {
		if b, err := json.Marshal(entry.Details); err == nil {
			detJSON = b
		}
	}
	q := fmt.Sprintf(`INSERT INTO %s (actor, action, project_id, details) VALUES ($1,$2,$3,$4)`, s.tbl("audit_logs"))
	_, err := s.db.ExecContext(ctx, q, entry.Actor, entry.Action, entry.ProjectID, detJSON)
	return err
}

func (s *Store) ListAuditLogs(ctx context.Context, projectID string, limit int) ([]domain.AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if projectID != "" {
		q := fmt.Sprintf(`SELECT id, actor, action, project_id, details, created_at FROM %s WHERE project_id = $1 ORDER BY created_at DESC LIMIT $2`, s.tbl("audit_logs"))
		rows, err = s.db.QueryContext(ctx, q, projectID, limit)
	} else {
		q := fmt.Sprintf(`SELECT id, actor, action, project_id, details, created_at FROM %s ORDER BY created_at DESC LIMIT $1`, s.tbl("audit_logs"))
		rows, err = s.db.QueryContext(ctx, q, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditLog
	for rows.Next() {
		var l domain.AuditLog
		var detBytes []byte
		if err := rows.Scan(&l.ID, &l.Actor, &l.Action, &l.ProjectID, &detBytes, &l.CreatedAt); err != nil {
			return nil, err
		}
		if len(detBytes) > 0 {
			_ = json.Unmarshal(detBytes, &l.Details)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505"
	}
	return false
}
