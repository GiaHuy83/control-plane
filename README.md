# Control Plane Service ("Mini-Firebase")

Standalone Go 1.22 Multi-Tenant Control Plane orchestrating all 6 platform microservices (`Auth`, `Payment`, `Notification`, `File`, `AI RAG Chatbot`, `Search`), backed by Supabase PostgreSQL (`svc_control_plane` schema) with AES-256-GCM secret encryption, SHA-256 API keys, idempotent one-click provisioning, embedded Admin Console (`/console`), and MCP (`/mcp`).

## Run Locally & Test
```bash
cp .env.example .env
go test -v ./...
go run ./cmd/server
```
