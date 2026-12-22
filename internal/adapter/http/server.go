package httpserver

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"control-plane/internal/adapter/console"
	"control-plane/internal/domain"
	"control-plane/internal/service"
)

type Server struct {
	svc            *service.ControlPlaneService
	adminToken     string
	internalSecret string
	logger         *slog.Logger
	mux            *http.ServeMux
}

func New(svc *service.ControlPlaneService, adminToken, internalSecret string, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		svc:            svc,
		adminToken:     adminToken,
		internalSecret: internalSecret,
		logger:         logger,
		mux:            http.NewServeMux(),
	}

	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/console", http.StatusFound)
	})
	s.mux.HandleFunc("GET /console", console.HandleUI)
	s.mux.HandleFunc("GET /console/", console.HandleUI)

	// Super-Admin protected API
	s.mux.Handle("POST /api/v1/projects", s.requireAdmin(http.HandlerFunc(s.handleCreateProject)))
	s.mux.Handle("GET /api/v1/projects", s.requireAdmin(http.HandlerFunc(s.handleListProjects)))
	s.mux.Handle("GET /api/v1/projects/{id}", s.requireAdmin(http.HandlerFunc(s.handleGetProject)))
	s.mux.Handle("PATCH /api/v1/projects/{id}", s.requireAdmin(http.HandlerFunc(s.handleUpdateProject)))
	s.mux.Handle("POST /api/v1/projects/{id}/provision", s.requireAdmin(http.HandlerFunc(s.handleProvision)))

	s.mux.Handle("POST /api/v1/projects/{id}/keys", s.requireAdmin(http.HandlerFunc(s.handleCreateKey)))
	s.mux.Handle("GET /api/v1/projects/{id}/keys", s.requireAdmin(http.HandlerFunc(s.handleListKeys)))
	s.mux.Handle("POST /api/v1/projects/{id}/keys/{keyId}/rotate", s.requireAdmin(http.HandlerFunc(s.handleRotateKey)))
	s.mux.Handle("DELETE /api/v1/projects/{id}/keys/{keyId}", s.requireAdmin(http.HandlerFunc(s.handleRevokeKey)))

	s.mux.Handle("GET /api/v1/projects/{id}/config", s.requireAdmin(http.HandlerFunc(s.handleGetConfig)))
	s.mux.Handle("PUT /api/v1/projects/{id}/config", s.requireAdmin(http.HandlerFunc(s.handleUpdateConfig)))

	s.mux.Handle("GET /api/v1/health/services", s.requireAdmin(http.HandlerFunc(s.handleServicesHealth)))
	s.mux.Handle("GET /api/v1/audit-logs", s.requireAdmin(http.HandlerFunc(s.handleAuditLogs)))

	// Internal Service-to-Service Endpoints (X-Internal-Secret)
	s.mux.Handle("GET /internal/config/{tenant_id}", s.requireInternal(http.HandlerFunc(s.handleInternalConfig)))
	s.mux.Handle("POST /internal/verify-key", s.requireInternal(http.HandlerFunc(s.handleInternalVerifyKey)))

	return s
}

func (s *Server) MountMCP(handler http.Handler) {
	if handler != nil {
		s.mux.Handle("/mcp", handler)
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
		if tok == "" {
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
				tok = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.adminToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid admin token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireInternal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sec := strings.TrimSpace(r.Header.Get("X-Internal-Secret"))
		if sec == "" || subtle.ConstantTimeCompare([]byte(sec), []byte(s.internalSecret)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Internal-Secret")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unhealthy", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "control-plane"})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	p, err := s.svc.CreateProject(r.Context(), "super_admin", req.Slug, req.Name)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListProjects(r.Context())
	if err != nil {
		s.mapError(w, err)
		return
	}
	if items == nil {
		items = []*domain.Project{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.svc.GetProject(r.Context(), r.PathValue("id"))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string               `json:"name"`
		Status domain.ProjectStatus `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	p, err := s.svc.UpdateProject(r.Context(), "super_admin", r.PathValue("id"), req.Name, req.Status)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleProvision(w http.ResponseWriter, r *http.Request) {
	var req domain.ProvisionRequest
	_ = decodeJSON(r, &req)
	res, err := s.svc.ProvisionProject(r.Context(), "super_admin", r.PathValue("id"), req)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Prefix string `json:"prefix"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	created, err := s.svc.GenerateAPIKey(r.Context(), "super_admin", r.PathValue("id"), req.Name, req.Prefix)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListAPIKeys(r.Context(), r.PathValue("id"))
	if err != nil {
		s.mapError(w, err)
		return
	}
	if items == nil {
		items = []*domain.APIKey{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleRotateKey(w http.ResponseWriter, r *http.Request) {
	created, err := s.svc.RotateAPIKey(r.Context(), "super_admin", r.PathValue("id"), r.PathValue("keyId"))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, created)
}

func (s *Server) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.RevokeAPIKey(r.Context(), "super_admin", r.PathValue("id"), r.PathValue("keyId")); err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	tc, err := s.svc.GetTenantConfigView(r.Context(), r.PathValue("id"))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tc)
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config  map[string]any    `json:"config"`
		Secrets map[string]string `json:"secrets"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	tc, err := s.svc.UpdateTenantConfig(r.Context(), "super_admin", r.PathValue("id"), req.Config, req.Secrets)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tc)
}

func (s *Server) handleServicesHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"services": s.svc.CheckAllServicesHealth(r.Context()),
	})
}

func (s *Server) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.svc.ListAuditLogs(r.Context(), r.URL.Query().Get("project_id"), limit)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if items == nil {
		items = []domain.AuditLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleInternalConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.svc.GetInternalTenantConfig(r.Context(), r.PathValue("tenant_id"))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleInternalVerifyKey(w http.ResponseWriter, r *http.Request) {
	var req struct{ APIKey string `json:"api_key"` }
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	proj, key, err := s.svc.VerifyAPIKey(r.Context(), req.APIKey)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_key", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":      true,
		"project_id": proj.ID,
		"slug":       proj.Slug,
		"key_id":     key.ID,
		"prefix":     key.Prefix,
	})
}

func (s *Server) mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, domain.ErrProjectNotFound), errors.Is(err, domain.ErrKeyNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, domain.ErrSlugConflict):
		writeError(w, http.StatusConflict, "slug_conflict", err.Error())
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrKeyInvalid):
		writeError(w, http.StatusUnauthorized, "unauthorized", err.Error())
	default:
		s.logger.Error("unhandled error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func decodeJSON(r *http.Request, dst any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil
	}
	return json.Unmarshal(b, dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}
