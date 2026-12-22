-- ============================================================================
-- Control Plane ("Mini-Firebase") — Supabase PostgreSQL Schema Migration
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS svc_control_plane;
REVOKE ALL ON SCHEMA svc_control_plane FROM PUBLIC;

CREATE TABLE IF NOT EXISTS svc_control_plane.projects (
    id          TEXT PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS svc_control_plane.api_keys (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES svc_control_plane.projects (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    prefix      TEXT NOT NULL CHECK (prefix IN ('pk_live_', 'sk_live_', 'pk_test_', 'sk_test_')),
    key_hint    TEXT NOT NULL,
    key_hash    TEXT NOT NULL UNIQUE,
    status      TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'REVOKED')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_cp_api_keys_project ON svc_control_plane.api_keys (project_id);

CREATE TABLE IF NOT EXISTS svc_control_plane.project_service_states (
    project_id     TEXT NOT NULL REFERENCES svc_control_plane.projects (id) ON DELETE CASCADE,
    service_name   TEXT NOT NULL CHECK (service_name IN ('auth', 'payment', 'notification', 'file', 'chatbot', 'search', 'geo')),
    status         TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PROVISIONED', 'FAILED')),
    external_ref   TEXT NOT NULL DEFAULT '',
    last_error     TEXT NOT NULL DEFAULT '',
    provisioned_at TIMESTAMPTZ,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, service_name)
);

CREATE TABLE IF NOT EXISTS svc_control_plane.tenant_configs (
    project_id        TEXT PRIMARY KEY REFERENCES svc_control_plane.projects (id) ON DELETE CASCADE,
    config            JSONB NOT NULL DEFAULT '{}'::jsonb,
    encrypted_secrets TEXT NOT NULL DEFAULT '',
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS svc_control_plane.audit_logs (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor       TEXT NOT NULL,
    action      TEXT NOT NULL,
    project_id  TEXT NOT NULL DEFAULT '',
    details     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cp_audit_logs_created ON svc_control_plane.audit_logs (created_at DESC);

ALTER TABLE svc_control_plane.projects               ENABLE ROW LEVEL SECURITY;
ALTER TABLE svc_control_plane.api_keys               ENABLE ROW LEVEL SECURITY;
ALTER TABLE svc_control_plane.project_service_states ENABLE ROW LEVEL SECURITY;
ALTER TABLE svc_control_plane.tenant_configs         ENABLE ROW LEVEL SECURITY;
ALTER TABLE svc_control_plane.audit_logs             ENABLE ROW LEVEL SECURITY;
