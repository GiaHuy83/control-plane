# Control Plane — MCP Server Guide

Connect any AI Agent via Streamable HTTP (`/mcp`) using `mcp.example.json`:
```json
{
  "mcpServers": {
    "control-plane": {
      "url": "http://localhost:8090/mcp",
      "headers": { "X-Admin-Token": "cp-super-admin-token-change-me" }
    }
  }
}
```
Tools: `list_projects`, `create_project`, `provision_project`, `create_api_key`, `check_services_health`, `get_integration_guide`.
