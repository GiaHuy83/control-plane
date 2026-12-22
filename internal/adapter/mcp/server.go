package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const protocolVersion = "2024-11-05"

type Config struct {
	BaseURL      string
	AdminToken   string
	GuidePath    string
	MCPGuidePath string
}

type Server struct {
	cfg        Config
	httpClient *http.Client
}

func NewServer(cfg Config, httpClient *http.Client) *Server {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://127.0.0.1:8090"
	}
	if cfg.GuidePath == "" {
		cfg.GuidePath = "AI_GUIDE.md"
	}
	if cfg.MCPGuidePath == "" {
		cfg.MCPGuidePath = "MCP_GUIDE.md"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Server{cfg: cfg, httpClient: httpClient}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func NewInProcessClient(handler http.Handler) *http.Client {
	return &http.Client{Transport: inProcessRT{handler: handler}}
}

type inProcessRT struct{ handler http.Handler }

func (rt inProcessRT) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := &memRW{header: make(http.Header), code: http.StatusOK}
	r2 := req.Clone(req.Context())
	r2.RequestURI = req.URL.RequestURI()
	rt.handler.ServeHTTP(rec, r2)
	return &http.Response{
		StatusCode: rec.code,
		Header:     rec.header,
		Body:       io.NopCloser(bytes.NewReader(rec.body.Bytes())),
		Request:    req,
	}, nil
}

type memRW struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (w *memRW) Header() http.Header         { return w.header }
func (w *memRW) WriteHeader(c int)           { w.code = c }
func (w *memRW) Write(b []byte) (int, error) { return w.body.Write(b) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
	if tok == "" {
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			tok = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if s.cfg.AdminToken != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.AdminToken)) != 1 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "control-plane-mcp", "protocolVersion": protocolVersion, "endpoint": s.cfg.BaseURL + "/mcp"})
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.HandleRequest(r.Context(), req))
}

func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		if err := enc.Encode(s.HandleRequest(ctx, req)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) HandleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "control-plane-mcp", "version": "1.0.0"}}}
	case "tools/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": []map[string]any{
			{"name": "list_projects", "description": "List all tenant projects and their 6-service provisioning states.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
			{"name": "create_project", "description": "Create a new multi-tenant project.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"slug": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"}}, "required": []string{"slug", "name"}}},
			{"name": "provision_project", "description": "Idempotently provision (or retry failed) downstream microservices for a project.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"project_id": map[string]any{"type": "string"}}, "required": []string{"project_id"}}},
			{"name": "create_api_key", "description": "Generate a prefixed API key (pk_live_/sk_live_) for a project (plaintext shown once).", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"project_id": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"}, "prefix": map[string]any{"type": "string"}}, "required": []string{"project_id"}}},
			{"name": "check_services_health", "description": "Check live health & latency of all 6 platform microservices.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
			{"name": "get_integration_guide", "description": "Read AI_GUIDE.md for the Control Plane.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		}}}
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &params)
		var text string
		var isErr bool
		switch params.Name {
		case "list_projects":
			text, isErr = s.callAPI(ctx, http.MethodGet, "/api/v1/projects", nil)
		case "create_project":
			var a map[string]any
			_ = json.Unmarshal(params.Arguments, &a)
			text, isErr = s.callAPI(ctx, http.MethodPost, "/api/v1/projects", a)
		case "provision_project":
			var a struct{ ProjectID string `json:"project_id"` }
			_ = json.Unmarshal(params.Arguments, &a)
			text, isErr = s.callAPI(ctx, http.MethodPost, "/api/v1/projects/"+url.PathEscape(a.ProjectID)+"/provision", map[string]any{})
		case "create_api_key":
			var a struct {
				ProjectID string `json:"project_id"`
				Name      string `json:"name"`
				Prefix    string `json:"prefix"`
			}
			_ = json.Unmarshal(params.Arguments, &a)
			text, isErr = s.callAPI(ctx, http.MethodPost, "/api/v1/projects/"+url.PathEscape(a.ProjectID)+"/keys", map[string]any{"name": a.Name, "prefix": a.Prefix})
		case "check_services_health":
			text, isErr = s.callAPI(ctx, http.MethodGet, "/api/v1/health/services", nil)
		case "get_integration_guide":
			b, err := os.ReadFile(s.cfg.GuidePath)
			if err != nil {
				text, isErr = err.Error(), true
			} else {
				text = string(b)
			}
		default:
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool"}}
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}}
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}}
	}
}

func (s *Server) callAPI(ctx context.Context, method, path string, body any) (string, bool) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.BaseURL+path, r)
	if err != nil {
		return err.Error(), true
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Admin-Token", s.cfg.AdminToken)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err.Error(), true
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return string(b), resp.StatusCode >= 400
}
