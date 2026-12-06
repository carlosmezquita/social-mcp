#!/usr/bin/env bash
# Exercise a freshly installed systemd service as an ordinary MCP client user.
set -euo pipefail
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
sudo install -o "$(id -un)" -m 0600 /etc/social-mcp/client.json "$dir/mcp.json"
systemctl is-enabled --quiet social-mcp.service
systemctl is-active --quiet social-mcp-backup.timer
sudo systemctl restart social-mcp
for ((i=0; i<20; i++)); do
  if curl -fsS http://127.0.0.1:8080/readyz >/dev/null 2>&1; then break; fi
  sleep 1
done
test "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/mcp)" = 401
client=(npx --yes --package=@modelcontextprotocol/inspector@2.17.0 mcp-inspector --cli
        --config "$dir/mcp.json" --server social-mcp --format json)
"${client[@]}" --method tools/list > "$dir/tools.json"
jq -e '.. | objects | select(.name? == "preview_post")' "$dir/tools.json" >/dev/null
# Confirm the installed binary exposes polls on all three existing post tools.
for tool in preview_post publish_now schedule_post; do
  jq -e --arg tool "$tool" 'any(.. | objects | select(.name? == $tool) | .inputSchema | .. | objects; has("poll"))' "$dir/tools.json" >/dev/null
done
target='{"platform":"linkedin","account_id":"sample-linkedin","text":"My first Social MCP preview"}'
"${client[@]}" --method tools/call --tool-name preview_post --tool-args-json "$target" > "$dir/result.json"
jq -e '.. | objects | select(.text? == "My first Social MCP preview" and .target.account_id? == "sample-linkedin")' "$dir/result.json" >/dev/null
sudo python3 - <<'PY'
import sqlite3
with sqlite3.connect("file:/var/lib/social-mcp/social.db?mode=ro", uri=True) as db:
    assert db.execute("SELECT COUNT(*) FROM deliveries").fetchone() == (0,)
PY
echo 'MCP Inspector discovered preview_post and returned the expected draft after a service restart. Zero deliveries queued.'
