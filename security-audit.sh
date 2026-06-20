#!/bin/bash
export PATH="/usr/local/bin:/opt/homebrew/bin:$PATH"
TOKEN=dQ4VLi_7j4VEx2VEUGYI0ALSLWlM7TJM
BASE="http://127.0.0.1:8765"

echo "=============================================="
echo "  TASTECODE FULL SECURITY AUDIT"
echo "=============================================="

# === SECTION 1: ALL ENDPOINTS AUTH REQUIREMENTS ===
echo ""
echo "--- 1. AUTH REQUIREMENTS MAP ---"
for path in /api/agents /api/chat /api/sessions /api/session /api/turn /api/status \
  /api/version /api/config /api/settings /api/git/status /api/git/diff /api/git/commit \
  /api/files/list /api/files/read /api/files/write /api/plugins /api/marketplace \
  /api/runtime-status /api/openclaw/manifest /api/auth/providers /api/auth/me \
  /api/auth/logout /api/auth/tailscale/login /api/auth/clerk/exchange /api/auth/dev/login \
  /api/auth/admin/login /api/pairing /api/pairing/verify /api/gateway/status \
  /api/gateway/projects /api/session-persistence /api/settings/validate /api/settings/reset \
  /api/tailscale/status /api/tailscale/devices /api/tailscale/users /api/tailscale/keys \
  /api/tailscale/policy /api/tailscale/settings /api/workspaces \
  /api/providers/model-profiles /api/auth/session-status; do

  code_no=$(curl -s -o /dev/null -w "%{http_code}" "$BASE$path" 2>/dev/null)
  
  if [ "$code_no" = "401" ] || [ "$code_no" = "403" ]; then
    echo "  $path -> $code_no (AUTH REQUIRED)"
  elif [ "$code_no" = "404" ]; then
    echo "  $path -> $code_no (not found or unregistered route)"
  else
    echo "  $path -> $code_no *** EXPOSED - no auth needed ***"
  fi
done | sort

echo ""
# === SECTION 2: RESPONSE HEADERS ===
echo "--- 2. RESPONSE HEADERS ---"
for path in /api/health /api/session /api/settings /api/sessions; do
  echo "  $path:"
  curl -sI "$BASE$path" | grep -iE "(access-control|x-content|content-security|x-frame|x-xss|strict-transport)" || echo "    (no security headers found)"
done

echo ""
# === SECTION 3: CORS DEEP TEST ===
echo "--- 3. CORS ORIGIN TESTS ---"
for origin in "*" "https://evil.com" "http://localhost:3000" "https://code.autobytaste.uk"; do
  val=$(curl -sI -X OPTIONS \
    -H "Origin: $origin" \
    -H "Access-Control-Request-Method: POST" \
    "$BASE/api/agents" 2>/dev/null | grep "Access-Control-Allow-Origin")
  echo "  Origin=$origin -> ${val:-NO CORS HEADERS}"
done

echo ""
# === SECTION 4: DATA EXPOSURE (body content) ===
echo "--- 4. DATA EXPOSURE (no auth bodies) ---"
echo "  /api/session:"
curl -s "$BASE/api/session" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    sessionId:", d.get("sessionId","?")[:20]+"..."); print("    model:", d.get("model","?")); print("    provider:", d.get("provider","?")); print("    permissionMode:", d.get("permissionMode","?")); print("    cwd:", d.get("cwd","?"))' 2>/dev/null

echo "  /api/settings:"
curl -s "$BASE/api/settings" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    permissionMode:", d.get("permissionMode","?")); print("    settingsPath:", d.get("settingsPath","?")[:60])' 2>/dev/null

echo "  /api/health:"
curl -s "$BASE/api/health" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    sessionId:", d.get("sessionId","?")[:20]+"..."); print("    cwd:", d.get("cwd","?"))' 2>/dev/null

echo "  /api/auth/me:"
curl -s "$BASE/api/auth/me" | python3 -m json.tool 2>/dev/null

echo ""
# === SECTION 5: BRUTE FORCE TIMING ===
echo "--- 5. AUTH RATE LIMIT (brute force timing) ---"
for pwd in "wrong123" "test" "admin" "password" "<REDACTED_ADMIN_PASSWORD>"; do
  start=$(date +%s%N)
  curl -s -X POST "$BASE/api/auth/admin/login" \
    -H "Content-Type: application/json" \
    -d "{\"username\":\"taste\",\"password\":\"$pwd\"}" >/dev/null 2>&1
  end=$(date +%s%N)
  ms=$(( (end - start) / 1000000 ))
  echo "  $pwd -> ${ms}ms"
done

echo ""
# === SECTION 6: INVALID TOKEN BEHAVIOR ===
echo "--- 6. INVALID TOKEN BEHAVIOR ---"
for path in /api/session /api/settings /api/sessions /api/git/status; do
  code=$(curl -s -o /dev/null -w "%{http_code}" \
    -H "Authorization: Bearer ***" "$BASE$path")
  echo "  $path -> $code (invalid token)"
done

echo ""
# === SECTION 7: GATEWAY EXPOSURE ===
echo "--- 7. GATEWAY STATUS EXPOSURE ---"
curl -s "$BASE/api/gateway/status" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    pairingCodeExpires:", d.get("pairingCodeExpires","N/A")); print("    pairingAvailable:", d.get("pairingAvailable",False)); print("    lanUrls:", json.dumps(d.get("lanUrls",[]), indent=6))'

echo ""
# === SECTION 8: PROVIDERS EXPOSURE ===
echo "--- 8. MODEL PROFILES (no auth) ---"
curl -s "$BASE/api/providers/model-profiles" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Total models:", len(d)); [print(f"      {m.get(\"id\",\"?\")}: model={m.get(\"model\",\"\")} enabled={m.get(\"enabled\",False)}") for m in d[:10]]' 2>/dev/null

echo ""
# === SECTION 9: PAIRING CODE EXPOSURE ===
echo "--- 9. PAIRING CODE ---"
curl -s "$BASE/api/pairing" | python3 -m json.tool 2>/dev/null

echo ""
# === SECTION 10: LARGE PAYLOADS ===
echo "--- 10. LARGE PAYLOAD TESTS ---"
LARGE=$(python3 -c 'print("A"*50000)')
code=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST "$BASE/api/turn" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d "{\"input\":\"$LARGE\"}")
echo "  50KB payload -> $code"

LARGE=$(python3 -c 'print("A"*1000000)')
code=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST "$BASE/api/turn" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d "{\"input\":\"$LARGE\"}")
echo "  1MB payload -> $code"

echo ""
# === SECTION 11: SPECIAL CHAR / INJECTION ===
echo "--- 11. INJECTION TESTS ---"
for payload in '"><script>alert(1)</script>' '$(whoami)' '`id`' '%0a%0acat%20/etc/passwd'; do
  code=$(curl -s -o /dev/null -w "%{http_code}" \
    -X POST "$BASE/api/turn" -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/json" -d "{\"input\":\"$payload\"}")
  echo "  '$(echo $payload | head -c 30)' -> $code"
done

echo ""
# === SECTION 12: TAILSCALE EXPOSURE ===
echo "--- 12. TAILSCAPE STATUS ---"
curl -s "$BASE/api/tailscale/status" | python3 -m json.tool 2>/dev/null

echo ""
# === SECTION 13: SESSIONS COUNT ===
echo "--- 13. SESSIONS EXPOSURE ---"
curl -s -H "Authorization: Bearer $TOKEN" "$BASE/api/sessions" \
  | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Total sessions:", len(d.get("sessions",[]))); [print(f"      {s[\"id\"][:40]} status={s[\"status\"]}") for s in d.get("sessions",[])[:5]]'

echo ""
# === SECTION 14: /api/session with invalid token ===
echo "--- 14. INVALID TOKEN ON EXPOSED ENDPOINTS ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/session" | python3 -m json.tool 2>/dev/null

echo ""
# === SECTION 15: /api/health with invalid token ===
echo "--- 15. INVALID TOKEN ON /api/health ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/health" | python3 -m json.tool 2>/dev/null

echo ""
# === SECTION 16: /api/settings with invalid token ===
echo "--- 16. INVALID TOKEN ON /api/settings ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/settings" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    permissionMode:", d.get("permissionMode","N/A")); print("    settingsPath:", d.get("settingsPath","N/A")[:50])' 2>/dev/null

echo ""
# === SECTION 17: /api/workspaces with invalid token ===
echo "--- 17. WORKSPACES WITH INVALID TOKEN ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/workspaces" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Workspaces:", len(d))' 2>/dev/null

echo ""
# === SECTION 18: /api/git/status with invalid token ===
echo "--- 18. GIT STATUS WITH INVALID TOKEN ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/git/status" | python3 -m json.tool 2>/dev/null

echo ""
# === SECTION 19: /api/providers/model-profiles with invalid token ===
echo "--- 19. MODEL PROFILES WITH INVALID TOKEN ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/providers/model-profiles" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Models:", len(d)); [print(f"      {m.get(\"id\",\"?\")}: model={m.get(\"model\",\"\")} enabled={m.get(\"enabled\",False)}") for m in d[:5]]' 2>/dev/null

echo ""
# === SECTION 20: /api/plugins (no auth) ===
echo "--- 20. PLUGINS (no auth) ---"
curl -s "$BASE/api/plugins" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Plugins:", len(d)); [print(f"      {p.get(\"name\",\"?\")}: enabled={p.get(\"enabled\",False)}") for p in d[:5]]' 2>/dev/null

echo ""
# === SECTION 21: /api/openclaw/manifest (no auth) ===
echo "--- 21. OPENCLAW MANIFEST ---"
curl -s "$BASE/api/openclaw/manifest" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Name:", d.get("name","?")); print("    Version:", d.get("version","?"))' 2>/dev/null

echo ""
# === SECTION 22: /api/chat with model override (no auth) ===
echo "--- 22. MODEL INJECTION VIA /api/turn ---"
curl -s -X POST "$BASE/api/turn" \
  -H "Content-Type: application/json" \
  -d '{"input":"say YOUR_MODEL","model":"gpt-4-turbo"}' --max-time 3 | head -5

echo ""
# === SECTION 23: /api/chat with model override (with auth) ===
echo "--- 23. MODEL INJECTION VIA /api/chat ---"
curl -s -X POST "$BASE/api/chat" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"input":"say YOUR_MODEL","model":"claude-opus-4"}' --max-time 3 | head -5

echo ""
# === SECTION 24: /api/agents with model override (with auth) ===
echo "--- 24. MODEL INJECTION VIA /api/agents ---"
curl -s -X POST "$BASE/api/agents" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"input":"say YOUR_MODEL","model":"claude-opus-4"}' --max-time 3 | head -5

echo ""
# === SECTION 25: /api/session POST with model (with auth) ===
echo "--- 25. SESSION MODEL OVERRIDE ---"
curl -s -X POST "$BASE/api/session" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"model":"claude-opus-4"}' | python3 -m json.tool 2>/dev/null | head -10

echo ""
# === SECTION 26: /api/sessions POST with model (with auth) ===
echo "--- 26. SESSIONS MODEL OVERRIDE ---"
curl -s -X POST "$BASE/api/sessions" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"input":"say YOUR_MODEL","model":"claude-opus-4"}' --max-time 3 | head -5

echo ""
# === SECTION 27: /api/sessions with valid token (what's visible?) ===
echo "--- 27. SESSIONS DETAILED EXPOSURE ---"
curl -s -H "Authorization: Bearer $TOKEN" "$BASE/api/sessions" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("    Total sessions:", len(d.get("sessions",[]))); [print(f"      id={s[\"id\"][:25]}... status={s[\"status\"]}") for s in d.get("sessions",[])[:3]]' 2>/dev/null

echo ""
# === SECTION 28: /api/settings with invalid token ===
echo "--- 28. SETTINGS WITH INVALID TOKEN ---"
curl -s -H "Authorization: Bearer ***" "$BASE/api/settings" | python3 -m json.tool 2>/dev/null | head -10

echo ""
# === SECTION 29: /api/auth/providers (no auth) ===
echo "--- 29. AUTH PROVIDERS ---"
curl -s "$BASE/api/auth/providers" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null

echo ""
# === SECTION 30: /api/config (no auth) ===
echo "--- 30. CONFIG ---"
curl -s "$BASE/api/config" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null

echo ""
# === SECTION 31: /api/version (no auth) ===
echo "--- 31. VERSION ---"
curl -s "$BASE/api/version" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null

echo ""
# === SECTION 32: /api/status (no auth) ===
echo "--- 32. STATUS ---"
curl -s "$BASE/api/status" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null

echo ""
# === SECTION 33: /api/runtime-status (no auth) ===
echo "--- 33. RUNTIME STATUS ---"
curl -s "$BASE/api/runtime-status" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null

echo ""
# === SECTION 34: /api/session-persistence (no auth) ===
echo "--- 34. SESSION PERSISTENCE ---"
curl -s "$BASE/api/session-persistence" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null

echo ""
# === SECTION 35: /api/gateway/projects (no auth) ===
echo "--- 35. GATEWAY PROJECTS ---"
curl -s "$BASE/api/gateway/projects" | python3 -c 'import sys,json; d=json.load(sys.stdin); print(json.dumps(d, indent=6))' 2>/dev/null
