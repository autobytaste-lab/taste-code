// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import "net/http"

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>TasteCode Runtime Monitor</title>
  <style>
    body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;margin:24px;background:#0f172a;color:#e2e8f0}
    h1{margin-bottom:4px}.muted{color:#94a3b8}.card{background:#111827;border:1px solid #334155;border-radius:12px;padding:16px;margin:12px 0}
    table{width:100%;border-collapse:collapse}th,td{border-bottom:1px solid #334155;padding:8px;text-align:left}code{color:#93c5fd}
  </style>
</head>
<body>
  <h1>TasteCode Runtime Monitor</h1>
  <p class="muted">Read-only central coordinator dashboard.</p>
  <div class="card"><strong>Fleet API:</strong> <code>/admin/monitor/v1/runtimes</code></div>
  <div class="card"><table id="runtimes"><thead><tr><th>Runtime</th><th>Status</th><th>Host</th><th>CPU</th><th>RAM</th><th>Goroutines</th><th>Active Tools</th></tr></thead><tbody></tbody></table></div>
<script>
async function loadRuntimes(){
  const res = await fetch('/admin/monitor/v1/runtimes', {headers: {'Authorization': localStorage.monitorToken ? 'Bearer '+localStorage.monitorToken : ''}});
  if(!res.ok){document.querySelector('#runtimes tbody').innerHTML='<tr><td colspan="7">Set localStorage.monitorToken to the admin token, then refresh.</td></tr>';return;}
  const body = await res.json();
  document.querySelector('#runtimes tbody').innerHTML = (body.runtimes || []).map(r => '<tr><td>'+r.runtimeId+'</td><td>'+r.status+'</td><td>'+(r.host||'')+'</td><td>'+(r.latestSnapshot?.cpuPercent||0)+'</td><td>'+(r.latestSnapshot?.memoryBytes||0)+'</td><td>'+(r.latestSnapshot?.goroutines||0)+'</td><td>'+(r.latestSnapshot?.activeTools||0)+'</td></tr>').join('') || '<tr><td colspan="7">No runtimes connected.</td></tr>';
}
loadRuntimes(); setInterval(loadRuntimes, 5000);
</script>
</body>
</html>`

// Coordinator.handleDashboard implements the handle dashboard operation for the Coordinator receiver.
func (c *Coordinator) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(dashboardHTML))
}
