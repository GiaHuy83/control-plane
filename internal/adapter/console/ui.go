package console

import "net/http"

func HandleUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(consoleHTML))
}

const consoleHTML = `<!DOCTYPE html>
<html lang="vi">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Core Platform — Control Plane ("Mini-Firebase")</title>
  <style>
    :root {
      --bg: #0b0f19; --surface: #121826; --surface-2: #1a2235;
      --border: #263149; --text: #e6edf7; --muted: #8b9bb4;
      --accent: #3b82f6; --accent-hover: #2563eb; --green: #10b981;
      --amber: #f59e0b; --red: #ef4444;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Inter, sans-serif; background: var(--bg); color: var(--text); line-height: 1.5; min-height: 100vh; }
    .hidden { display: none !important; }
    button { cursor: pointer; border: none; border-radius: 8px; font-weight: 600; font-size: 13px; padding: 8px 14px; }
    .btn-primary { background: var(--accent); color: #fff; }
    .btn-primary:hover { background: var(--accent-hover); }
    .btn-secondary { background: var(--surface-2); color: var(--text); border: 1px solid var(--border); }
    .btn-danger { background: rgba(239,68,68,0.16); color: #fca5a5; border: 1px solid rgba(239,68,68,0.35); }
    .btn-sm { padding: 5px 10px; font-size: 12px; }
    input, select, textarea { width: 100%; background: #0d1320; color: var(--text); border: 1px solid var(--border); border-radius: 8px; padding: 9px 12px; font-size: 13px; outline: none; }
    textarea { min-height: 140px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
    #login-screen { display: flex; align-items: center; justify-content: center; min-height: 100vh; padding: 20px; }
    .login-card { width: 100%; max-width: 420px; background: var(--surface); border: 1px solid var(--border); border-radius: 14px; padding: 32px; }
    .form-group { margin-bottom: 13px; }
    .form-group label { display: block; font-size: 12px; color: var(--muted); margin-bottom: 5px; }
    header { background: var(--surface); border-bottom: 1px solid var(--border); padding: 14px 24px; display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
    .brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 16px; }
    .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--green); box-shadow: 0 0 10px var(--green); }
    .nav-tabs { display: flex; gap: 8px; flex-wrap: wrap; }
    .nav-tab { background: transparent; color: var(--muted); padding: 8px 14px; border-radius: 8px; }
    .nav-tab.active { background: var(--surface-2); color: var(--text); border: 1px solid var(--border); }
    main { max-width: 1280px; margin: 0 auto; padding: 24px; }
    .panel { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; padding: 18px; margin-bottom: 20px; }
    .toolbar { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; justify-content: space-between; margin-bottom: 16px; }
    table { width: 100%; border-collapse: collapse; font-size: 13px; }
    th, td { text-align: left; padding: 10px 12px; border-bottom: 1px solid var(--border); }
    th { color: var(--muted); font-size: 12px; text-transform: uppercase; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }
    .badge { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 11px; font-weight: 700; margin: 2px; }
    .st-ACTIVE, .st-PROVISIONED, .st-UP { background: rgba(16,185,129,0.16); color: #34d399; }
    .st-PENDING, .st-UNCONFIGURED { background: rgba(245,158,11,0.16); color: #fbbf24; }
    .st-SUSPENDED, .st-FAILED, .st-REVOKED, .st-DOWN { background: rgba(239,68,68,0.16); color: #f87171; }
    .health-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 14px; }
    .health-card { background: var(--surface-2); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
    .secret-banner { background: rgba(16,185,129,0.12); border: 1px solid var(--green); border-radius: 10px; padding: 14px; margin-bottom: 16px; word-break: break-all; }
    .toast { position: fixed; right: 20px; bottom: 20px; background: var(--surface-2); border: 1px solid var(--border); padding: 11px 16px; border-radius: 10px; font-size: 13px; z-index: 100; }
  </style>
</head>
<body>
  <div id="login-screen">
    <div class="login-card">
      <h1 style="font-size:20px;margin-bottom:6px">Control Plane ("Mini-Firebase")</h1>
      <p style="color:var(--muted);font-size:13px;margin-bottom:18px">Đăng nhập Super Admin bằng <code>ADMIN_TOKEN</code> để quản lý Projects, Provisioning, API Keys, Configs và Health 6 services.</p>
      <div class="form-group">
        <label>Super Admin Token</label>
        <input id="login-token" type="password" placeholder="Nhập ADMIN_TOKEN..." />
      </div>
      <div id="login-err" style="color:#f87171;font-size:12px;margin-bottom:10px" class="hidden"></div>
      <button class="btn-primary" style="width:100%" onclick="login()">Đăng nhập</button>
    </div>
  </div>

  <div id="app-shell" class="hidden">
    <header>
      <div class="brand"><span class="dot"></span><span>Core Platform Control Plane</span></div>
      <div class="nav-tabs">
        <button class="nav-tab active" data-tab="projects" onclick="switchTab('projects')">Projects &amp; Provision</button>
        <button class="nav-tab" data-tab="keys" onclick="switchTab('keys')">API Keys</button>
        <button class="nav-tab" data-tab="config" onclick="switchTab('config')">Tenant Config (AES-256)</button>
        <button class="nav-tab" data-tab="health" onclick="switchTab('health')">6-Service Health</button>
        <button class="nav-tab" data-tab="audit" onclick="switchTab('audit')">Audit Logs</button>
      </div>
      <button class="btn-secondary btn-sm" onclick="logout()">Đăng xuất</button>
    </header>

    <main>
      <!-- TAB 1: Projects -->
      <section id="tab-projects">
        <div class="panel">
          <h3 style="margin-bottom:12px">Tạo Project (Tenant) mới</h3>
          <div style="display:grid;grid-template-columns:1fr 1fr auto;gap:10px">
            <input id="np-slug" placeholder="slug (vd: my-shop)" />
            <input id="np-name" placeholder="Tên dự án (vd: My Clothing Shop)" />
            <button class="btn-primary" onclick="createProject()">+ Tạo Project</button>
          </div>
        </div>
        <div class="panel">
          <div class="toolbar"><h3>Danh sách Projects &amp; Trạng thái Provision</h3><button class="btn-secondary btn-sm" onclick="loadProjects()">Làm mới</button></div>
          <div style="overflow-x:auto">
            <table>
              <thead><tr><th>Slug / ID</th><th>Tên</th><th>Trạng thái</th><th>Provision 6 Services</th><th>Thao tác</th></tr></thead>
              <tbody id="proj-tbody"></tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- TAB 2: API Keys -->
      <section id="tab-keys" class="hidden">
        <div class="panel">
          <div class="toolbar">
            <select id="key-proj" style="max-width:300px" onchange="loadKeys()"></select>
            <div style="display:flex;gap:8px;flex-wrap:wrap">
              <input id="nk-name" placeholder="Key name" style="max-width:180px" />
              <select id="nk-prefix" style="max-width:130px">
                <option value="sk_live_">sk_live_</option>
                <option value="pk_live_">pk_live_</option>
                <option value="sk_test_">sk_test_</option>
                <option value="pk_test_">pk_test_</option>
              </select>
              <button class="btn-primary" onclick="createKey()">+ Tạo API Key</button>
            </div>
          </div>
          <div id="new-key-banner" class="secret-banner hidden"></div>
          <table>
            <thead><tr><th>Key ID</th><th>Tên</th><th>Hint</th><th>Trạng thái</th><th>Thao tác</th></tr></thead>
            <tbody id="keys-tbody"></tbody>
          </table>
        </div>
      </section>

      <!-- TAB 3: Tenant Config -->
      <section id="tab-config" class="hidden">
        <div class="panel">
          <div class="toolbar">
            <select id="cfg-proj" style="max-width:300px" onchange="loadConfig()"></select>
            <button class="btn-primary" onclick="saveConfig()">Lưu Config &amp; Mã hóa AES-256-GCM</button>
          </div>
          <div class="form-group">
            <label>Feature Flags &amp; Config JSON (JSONB)</label>
            <textarea id="cfg-json">{ "file_provider": "r2", "payment_provider": "payos", "ai_daily_token_limit": 50000 }</textarea>
          </div>
          <div class="form-group">
            <label>Encrypted Secrets JSON (tự động mã hóa AES-256-GCM trước khi lưu Supabase — để trống nếu không đổi)</label>
            <textarea id="cfg-secrets" placeholder='{ "custom_smtp_password": "...", "webhook_secret": "..." }'></textarea>
          </div>
        </div>
      </section>

      <!-- TAB 4: 6-Service Health -->
      <section id="tab-health" class="hidden">
        <div class="panel">
          <div class="toolbar"><h3>Live Health &amp; Latency của 6 Microservices</h3><button class="btn-primary btn-sm" onclick="loadHealth()">Ping lại toàn bộ</button></div>
          <div id="health-grid" class="health-grid"></div>
        </div>
      </section>

      <!-- TAB 5: Audit Logs -->
      <section id="tab-audit" class="hidden">
        <div class="panel">
          <div class="toolbar"><h3>Audit Logs</h3><button class="btn-secondary btn-sm" onclick="loadAudits()">Làm mới</button></div>
          <table>
            <thead><tr><th>Thời gian</th><th>Actor</th><th>Action</th><th>Project ID</th><th>Details</th></tr></thead>
            <tbody id="audit-tbody"></tbody>
          </table>
        </div>
      </section>
    </main>
  </div>

  <div id="toast" class="toast hidden"></div>

  <script>
    let token = sessionStorage.getItem("cp_admin_token") || "";
    let projectsCache = [];

    function toast(msg) {
      const el = document.getElementById("toast");
      el.textContent = msg;
      el.classList.remove("hidden");
      setTimeout(() => el.classList.add("hidden"), 3500);
    }

    async function api(url, opts = {}) {
      const headers = Object.assign({ "X-Admin-Token": token }, opts.headers || {});
      const res = await fetch(url, Object.assign({}, opts, { headers }));
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error?.message || data.error || ("HTTP " + res.status));
      return data;
    }

    async function login() {
      const t = document.getElementById("login-token").value.trim();
      const err = document.getElementById("login-err");
      err.classList.add("hidden");
      if (!t) return;
      token = t;
      try {
        await loadProjects();
        sessionStorage.setItem("cp_admin_token", token);
        document.getElementById("login-screen").classList.add("hidden");
        document.getElementById("app-shell").classList.remove("hidden");
      } catch (e) {
        token = "";
        err.textContent = "Sai Admin Token: " + e.message;
        err.classList.remove("hidden");
      }
    }

    function logout() { sessionStorage.removeItem("cp_admin_token"); location.reload(); }

    function switchTab(name) {
      ["projects","keys","config","health","audit"].forEach(t => document.getElementById("tab-"+t).classList.toggle("hidden", t !== name));
      document.querySelectorAll(".nav-tab").forEach(b => b.classList.toggle("active", b.dataset.tab === name));
      if (name === "projects") loadProjects();
      if (name === "keys") { populateProjectSelects(); loadKeys(); }
      if (name === "config") { populateProjectSelects(); loadConfig(); }
      if (name === "health") loadHealth();
      if (name === "audit") loadAudits();
    }

    function populateProjectSelects() {
      const opts = projectsCache.map(p => '<option value="'+p.id+'">'+p.slug+' ('+p.name+')</option>').join("");
      ["key-proj","cfg-proj"].forEach(id => {
        const el = document.getElementById(id);
        const prev = el.value;
        el.innerHTML = opts || '<option value="">Chưa có project</option>';
        if (prev) el.value = prev;
      });
    }

    async function loadProjects() {
      const data = await api("/api/v1/projects");
      projectsCache = data.items || [];
      populateProjectSelects();
      const tb = document.getElementById("proj-tbody");
      if (!projectsCache.length) { tb.innerHTML = '<tr><td colspan="5" style="text-align:center;color:var(--muted)">Chưa có project nào.</td></tr>'; return; }
      tb.innerHTML = projectsCache.map(p => {
        const pills = (p.service_states || []).map(s => '<span class="badge st-'+s.status+'" title="'+(s.last_error||s.external_ref||'')+'">'+s.service_name+': '+s.status+'</span>').join(" ");
        const toggleSt = p.status === "ACTIVE" ? "SUSPENDED" : "ACTIVE";
        return '<tr><td><strong>'+p.slug+'</strong><div class="mono" style="color:var(--muted)">'+p.id+'</div></td><td>'+p.name+'</td><td><span class="badge st-'+p.status+'">'+p.status+'</span></td><td>'+pills+'</td><td style="display:flex;gap:6px;flex-wrap:wrap"><button class="btn-primary btn-sm" onclick="provision(\''+p.id+'\')">Provision / Retry</button><button class="btn-secondary btn-sm" onclick="toggleStatus(\''+p.id+'\',\''+toggleSt+'\')">'+(toggleSt==="SUSPENDED"?"Suspend":"Activate")+'</button></td></tr>';
      }).join("");
    }

    async function createProject() {
      try {
        await api("/api/v1/projects", {
          method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ slug: document.getElementById("np-slug").value.trim(), name: document.getElementById("np-name").value.trim() })
        });
        toast("Tạo project thành công!");
        document.getElementById("np-slug").value = ""; document.getElementById("np-name").value = "";
        loadProjects();
      } catch (e) { toast("Lỗi: " + e.message); }
    }

    async function provision(id) {
      toast("Đang provision 6 services (chỉ chạy dịch vụ PENDING/FAILED)...");
      try {
        await api("/api/v1/projects/"+id+"/provision", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
        toast("Đã hoàn tất Provision!");
        loadProjects();
      } catch (e) { toast("Lỗi provision: " + e.message); }
    }

    async function toggleStatus(id, status) {
      try {
        await api("/api/v1/projects/"+id, { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ status }) });
        toast("Đã cập nhật trạng thái: " + status);
        loadProjects();
      } catch (e) { toast("Lỗi: " + e.message); }
    }

    async function loadKeys() {
      const pid = document.getElementById("key-proj").value;
      if (!pid) return;
      const data = await api("/api/v1/projects/"+pid+"/keys");
      const tb = document.getElementById("keys-tbody");
      tb.innerHTML = (data.items||[]).map(k => '<tr><td class="mono">'+k.id+'</td><td>'+k.name+'</td><td class="mono">'+k.key_hint+'</td><td><span class="badge st-'+k.status+'">'+k.status+'</span></td><td>'+(k.status==="ACTIVE"?'<button class="btn-secondary btn-sm" onclick="rotateKey(\''+pid+'\',\''+k.id+'\')">Rotate</button> <button class="btn-danger btn-sm" onclick="revokeKey(\''+pid+'\',\''+k.id+'\')">Revoke</button>':'—')+'</td></tr>').join("") || '<tr><td colspan="5" style="text-align:center;color:var(--muted)">Chưa có API key.</td></tr>';
    }

    async function createKey() {
      const pid = document.getElementById("key-proj").value;
      if (!pid) return;
      try {
        const res = await api("/api/v1/projects/"+pid+"/keys", {
          method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name: document.getElementById("nk-name").value.trim(), prefix: document.getElementById("nk-prefix").value })
        });
        const b = document.getElementById("new-key-banner");
        b.innerHTML = '<strong>COPY NGAY (chỉ hiển thị 1 lần duy nhất):</strong> <code class="mono">' + res.plaintext_key + '</code>';
        b.classList.remove("hidden");
        loadKeys();
      } catch (e) { toast("Lỗi: " + e.message); }
    }

    async function rotateKey(pid, kid) {
      const res = await api("/api/v1/projects/"+pid+"/keys/"+kid+"/rotate", { method: "POST" });
      const b = document.getElementById("new-key-banner");
      b.innerHTML = '<strong>KEY MỚI SAU KHI ROTATE (chỉ hiện 1 lần):</strong> <code class="mono">' + res.plaintext_key + '</code>';
      b.classList.remove("hidden");
      loadKeys();
    }

    async function revokeKey(pid, kid) {
      if (!confirm("Thu hồi (Revoke) API key này?")) return;
      await api("/api/v1/projects/"+pid+"/keys/"+kid, { method: "DELETE" });
      toast("Đã revoke key!");
      loadKeys();
    }

    async function loadConfig() {
      const pid = document.getElementById("cfg-proj").value;
      if (!pid) return;
      const data = await api("/api/v1/projects/"+pid+"/config");
      document.getElementById("cfg-json").value = JSON.stringify(data.config || {}, null, 2);
      document.getElementById("cfg-secrets").value = data.secrets ? JSON.stringify(data.secrets, null, 2) : "";
    }

    async function saveConfig() {
      const pid = document.getElementById("cfg-proj").value;
      if (!pid) return;
      try {
        const cfg = JSON.parse(document.getElementById("cfg-json").value || "{}");
        const secRaw = document.getElementById("cfg-secrets").value.trim();
        const secrets = secRaw ? JSON.parse(secRaw) : {};
        await api("/api/v1/projects/"+pid+"/config", {
          method: "PUT", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ config: cfg, secrets })
        });
        toast("Đã lưu config & mã hóa AES-256-GCM thành công!");
        loadConfig();
      } catch (e) { toast("Lỗi JSON/Lưu: " + e.message); }
    }

    async function loadHealth() {
      const data = await api("/api/v1/health/services");
      document.getElementById("health-grid").innerHTML = (data.services||[]).map(s =>
        '<div class="health-card"><div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px"><strong style="text-transform:uppercase">'+s.service+'</strong><span class="badge st-'+s.status+'">'+s.status+'</span></div><div class="mono" style="color:var(--muted);word-break:break-all">'+(s.url||'chưa cấu hình URL')+'</div><div style="margin-top:8px;font-size:12px">HTTP: <strong>'+s.http_code+'</strong> • Latency: <strong>'+s.latency_ms+'ms</strong></div>'+(s.error?'<div style="color:#f87171;font-size:11px;margin-top:4px">'+s.error+'</div>':'')+'</div>'
      ).join("");
    }

    async function loadAudits() {
      const data = await api("/api/v1/audit-logs?limit=50");
      document.getElementById("audit-tbody").innerHTML = (data.items||[]).map(l =>
        '<tr><td style="font-size:12px;color:var(--muted)">'+new Date(l.created_at).toLocaleString("vi-VN")+'</td><td>'+l.actor+'</td><td><strong>'+l.action+'</strong></td><td class="mono">'+(l.project_id||'—')+'</td><td class="mono">'+JSON.stringify(l.details||{})+'</td></tr>'
      ).join("") || '<tr><td colspan="5" style="text-align:center;color:var(--muted)">Chưa có audit log.</td></tr>';
    }

    if (token) { document.getElementById("login-token").value = token; login(); }
  </script>
</body>
</html>
`
