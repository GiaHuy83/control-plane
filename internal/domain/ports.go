package domain

import "context"

// DownstreamServiceClient calls a downstream microservice's internal provisioning endpoint
// (`POST /internal/provision` authenticated with `INTERNAL_ADMIN_SECRET`) and health check.
type DownstreamServiceClient interface {
	Provision(ctx context.Context, serviceName string, project Project, config map[string]any) (externalRef string, err error)
	CheckHealth(ctx context.Context, serviceName string) ServiceHealth
}

// Repository is the persistence Port backed by Supabase PostgreSQL (`svc_control_plane` schema)
// or an in-memory store for unit tests.
type Repository interface {
	Ping(ctx context.Context) error

	// Projects
	CreateProject(ctx context.Context, p *Project) error
	GetProject(ctx context.Context, idOrSlug string) (*Project, error)
	ListProjects(ctx context.Context) ([]*Project, error)
	UpdateProject(ctx context.Context, id, name string, status ProjectStatus) (*Project, error)

	// API Keys
	CreateAPIKey(ctx context.Context, k *APIKey) error
	ListAPIKeys(ctx context.Context, projectID string) ([]*APIKey, error)
	GetAPIKeyByHash(ctx context.Context, hash string) (*APIKey, error)
	RevokeAPIKey(ctx context.Context, projectID, keyID string) error

	// Provisioning States
	UpsertServiceState(ctx context.Context, st ProjectServiceState) error
	ListServiceStates(ctx context.Context, projectID string) ([]ProjectServiceState, error)

	// Tenant Configs
	UpsertTenantConfig(ctx context.Context, projectID string, cfg map[string]any, encryptedSecrets string) error
	GetTenantConfig(ctx context.Context, projectID string) (*TenantConfig, error)

	// Audit Logs
	AppendAuditLog(ctx context.Context, log AuditLog) error
	ListAuditLogs(ctx context.Context, projectID string, limit int) ([]AuditLog, error)
}
