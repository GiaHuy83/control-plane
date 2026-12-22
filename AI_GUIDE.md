# Control Plane ("Mini-Firebase") — AI Agent Integration Guide

Multi-tenant Control Plane orchestrating 6 microservices (`auth`, `payment`, `notification`, `file`, `chatbot`, `search`) in Go 1.22, backed by Supabase PostgreSQL (`svc_control_plane` schema).

## Endpoints
- **Admin UI**: `GET /console`
- **Health**: `GET /health`
- **Super Admin API** (`X-Admin-Token: <ADMIN_TOKEN>`):
  - `POST /api/v1/projects`, `GET /api/v1/projects`, `PATCH /api/v1/projects/{id}`
  - `POST /api/v1/projects/{id}/provision` (idempotent; only retries `PENDING`/`FAILED` services)
  - `POST /api/v1/projects/{id}/keys`, `GET /api/v1/projects/{id}/keys`, `POST /api/v1/projects/{id}/keys/{keyId}/rotate`, `DELETE /api/v1/projects/{id}/keys/{keyId}`
  - `GET /api/v1/projects/{id}/config`, `PUT /api/v1/projects/{id}/config` (AES-256-GCM encrypted secrets)
  - `GET /api/v1/health/services`, `GET /api/v1/audit-logs`
- **Internal Service API** (`X-Internal-Secret: <INTERNAL_ADMIN_SECRET>`):
  - `GET /internal/config/{tenant_id}` (cached with `cp:` prefix)
  - `POST /internal/verify-key` (SHA-256 verification)
