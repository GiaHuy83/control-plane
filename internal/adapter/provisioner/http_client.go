package provisioner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"control-plane/internal/domain"
)

// HTTPClient implements domain.DownstreamServiceClient against real microservices.
type HTTPClient struct {
	serviceURLs    map[string]string
	internalSecret string
	httpClient     *http.Client
}

func NewHTTPClient(serviceURLs map[string]string, internalSecret string, httpClient *http.Client) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 8 * time.Second}
	}
	return &HTTPClient{
		serviceURLs:    serviceURLs,
		internalSecret: internalSecret,
		httpClient:     httpClient,
	}
}

// Provision sends POST <service_url>/internal/provision authenticated with X-Internal-Secret.
func (c *HTTPClient) Provision(ctx context.Context, serviceName string, project domain.Project, cfg map[string]any) (string, error) {
	baseURL := strings.TrimRight(c.serviceURLs[serviceName], "/")
	if baseURL == "" {
		return "", fmt.Errorf("service %q URL is not configured", serviceName)
	}

	payload := map[string]any{
		"tenant_id": project.ID,
		"slug":      project.Slug,
		"name":      project.Name,
		"config":    cfg,
	}
	raw, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/internal/provision", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Secret", c.internalSecret)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call %s /internal/provision failed: %w", serviceName, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("%s returned HTTP %d: %s", serviceName, resp.StatusCode, string(body))
	}

	var parsed struct {
		ExternalRef string `json:"external_ref"`
		ID          string `json:"id"`
	}
	_ = json.Unmarshal(body, &parsed)
	if parsed.ExternalRef != "" {
		return parsed.ExternalRef, nil
	}
	if parsed.ID != "" {
		return parsed.ID, nil
	}
	return serviceName + ":" + project.Slug, nil
}

// CheckHealth pings the downstream service's health endpoint and measures latency.
func (c *HTTPClient) CheckHealth(ctx context.Context, serviceName string) domain.ServiceHealth {
	baseURL := strings.TrimRight(c.serviceURLs[serviceName], "/")
	if baseURL == "" {
		return domain.ServiceHealth{Service: serviceName, Status: "UNCONFIGURED"}
	}

	healthPath := "/health"
	if serviceName == "auth" {
		healthPath = "/healthz/ready"
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+healthPath, nil)
	if err != nil {
		return domain.ServiceHealth{Service: serviceName, URL: baseURL, Status: "DOWN", Error: err.Error()}
	}

	resp, err := c.httpClient.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return domain.ServiceHealth{Service: serviceName, URL: baseURL, Status: "DOWN", LatencyMs: latency, Error: err.Error()}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	st := "UP"
	if resp.StatusCode >= 400 {
		st = "DOWN"
	}
	return domain.ServiceHealth{
		Service:   serviceName,
		URL:       baseURL,
		Status:    st,
		HTTPCode:  resp.StatusCode,
		LatencyMs: latency,
	}
}
