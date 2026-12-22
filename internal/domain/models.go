package domain

import "time"

type ProjectStatus string

const (
	ProjectActive    ProjectStatus = "ACTIVE"
	ProjectSuspended ProjectStatus = "SUSPENDED"
)

type ServiceStateStatus string

const (
	StatePending     ServiceStateStatus = "PENDING"
	StateProvisioned ServiceStateStatus = "PROVISIONED"
	StateFailed      ServiceStateStatus = "FAILED"
)

var AllPlatformServices = []string{"auth", "payment", "notification", "file", "chatbot", "search", "geo"}

type Project struct {
	ID            string                `json:"id"`
	Slug          string                `json:"slug"`
	Name          string                `json:"name"`
	Status        ProjectStatus         `json:"status"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
	ServiceStates []ProjectServiceState `json:"service_states,omitempty"`
}

type APIKey struct {
	ID        string     `json:"id"`
	ProjectID string     `json:"project_id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"` // pk_live_ | sk_live_ | pk_test_ | sk_test_
	KeyHint   string     `json:"key_hint"`
	KeyHash   string     `json:"-"` // Never expose SHA-256 hash in API
	Status    string     `json:"status"` // ACTIVE | REVOKED
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

// CreatedAPIKey is returned ONCE upon creation/rotation with the plaintext key.
type CreatedAPIKey struct {
	APIKey
	PlaintextKey string `json:"plaintext_key"`
}

type ProjectServiceState struct {
	ProjectID     string             `json:"project_id"`
	ServiceName   string             `json:"service_name"`
	Status        ServiceStateStatus `json:"status"`
	ExternalRef   string             `json:"external_ref,omitempty"`
	LastError     string             `json:"last_error,omitempty"`
	ProvisionedAt *time.Time         `json:"provisioned_at,omitempty"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

type TenantConfig struct {
	ProjectID        string            `json:"project_id"`
	Config           map[string]any    `json:"config"`
	EncryptedSecrets string            `json:"-"`
	MaskedSecrets    map[string]string `json:"secrets,omitempty"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// InternalTenantConfig is returned by GET /internal/config/{tenant_id} to downstream services.
type InternalTenantConfig struct {
	ProjectID string            `json:"project_id"`
	Slug      string            `json:"slug"`
	Status    ProjectStatus     `json:"status"`
	Config    map[string]any    `json:"config"`
	Secrets   map[string]string `json:"secrets,omitempty"`
}

type AuditLog struct {
	ID        int64          `json:"id"`
	Actor     string         `json:"actor"`
	Action    string         `json:"action"`
	ProjectID string         `json:"project_id,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

type ServiceHealth struct {
	Service   string `json:"service"`
	URL       string `json:"url"`
	Status    string `json:"status"` // UP | DOWN | UNCONFIGURED
	HTTPCode  int    `json:"http_code"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type ProvisionRequest struct {
	Services []string `json:"services,omitempty"` // Empty = all 6 services
	Force    bool     `json:"force,omitempty"`    // If false, skips already PROVISIONED services
}

type ProvisionResult struct {
	ProjectID string                `json:"project_id"`
	Slug      string                `json:"slug"`
	States    []ProjectServiceState `json:"states"`
}
