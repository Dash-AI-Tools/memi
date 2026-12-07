#!/usr/bin/env bash
# End-to-end household scenario against a running Memi at $B (default http://localhost:8080). Requires curl and jq.
set -euo pipefail
B=${B:-http://localhost:8080}
T=$(mktemp -d)
run=$RANDOM
ana=ana$run@example.com; luis=luis$run@example.com

post() { # jar path data...
  local jar=$1 path=$2; shift 2
  curl -s -b $T/$jar -c $T/$jar -o $T/out.html -w "%{http_code} %{redirect_url}" -X POST "$B$path" "$@"
}
get() { curl -s -b $T/$1 -c $T/$1 "$B$2"; }

echo "signup ana: $(post ana /signup --data-urlencode name=Ana --data-urlencode email=$ana --data-urlencode password=supersecret123)"
r=$(post ana /app/collections/new --data-urlencode name="Casa $run" --data-urlencode timezone=America/Bogota --data-urlencode currency=COP); echo "create Casa: $r"
slug=$(echo "$r" | grep -oE "/app/c/[a-z0-9-]+" | sed 's#/app/c/##')
echo "slug=$slug"
post ana /app/c/$slug/invites --data-urlencode role=editor >/dev/null
invite=$(grep -oE "/invite/[A-Za-z0-9_-]{20,}" $T/out.html | head -1)
echo "invite=$invite"
echo "signup luis via invite: $(post luis /signup --data-urlencode name=Luis --data-urlencode email=$luis --data-urlencode password=supersecret456 --data-urlencode invite=${invite#/invite/})"
echo "luis sees Casa: $(curl -s -o /dev/null -w %{http_code} -b $T/luis $B/app/c/$slug)"

cid=$slug
post ana /app/tokens --data-urlencode name="Claude Code" --data-urlencode scope=write --data-urlencode default_collection=$cid >/dev/null
tokA=$(grep -oE "memi_[a-z0-9]{40,}" $T/out.html | head -1)
post luis /app/tokens --data-urlencode name="Grok on phone" --data-urlencode scope=write --data-urlencode default_collection=$cid >/dev/null
tokL=$(grep -oE "memi_[a-z0-9]{40,}" $T/out.html | head -1)
echo "tokens: ${tokA:0:12}… ${tokL:0:12}…"

mcp() { # token method params
  curl -s "$B/mcp" -H "Authorization: Bearer $1" -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$2\",\"params\":$3}" | sed -n 's/^data: //p; /^{/p'
}
call() { mcp "$1" tools/call "{\"name\":\"$2\",\"arguments\":$3}"; }
mcp $tokA initialize '{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"1"}}' | jq -c '.result.serverInfo'
echo "tools: $(mcp $tokA tools/list '{}' | jq -r '[.result.tools[].name]|join(",")')"
call $tokA whoami '{}' | jq -r '.result.content[0].text' | head -3
call $tokA remember '{"type":"expense","title":"Supermarket","data":{"amount":182400,"category":"groceries","paid_by":"me"},"tags":["weekly"]}' | jq -r '.result.content[0].text' | head -2
call $tokL remember '{"type":"expense","title":"Pharmacy","data":{"amount":"45000","category":"health","paid_by":"me"}}' | jq -r '.result.content[0].text' | head -2
call $tokL remember '{"type":"reminder","title":"Renew car insurance","date":"2026-12-20T09:00:00"}' | jq -r '.result.content[0].text' | head -2
call $tokA remember '{"type":"expenses","title":"bad"}' | jq -c '{isError:.result.isError,msg:.result.content[0].text}'
echo "--- aggregate"
call $tokA aggregate '{"op":"sum","field":"amount","types":["expense"],"range":"this_month","group_by":"category"}' | jq -c '.result.structuredContent | {total,currency,groups:[.groups[]|{label,value}]}'
echo "--- search upcoming reminders (luis token)"
call $tokL search '{"types":["reminder"],"range":"upcoming","sort":"date_asc"}' | jq -c '.result.structuredContent.entries[] | {title,date,author,token_name}'
echo "--- REST"
curl -s "$B/api/v1/entries?type=expense&limit=5" -H "Authorization: Bearer $tokL" | jq -c '{total, entries:[.entries[]|{title,author_name,created_via}]}'
curl -s -o /dev/null -w "REST no token: %{http_code}\n" "$B/api/v1/entries"
echo "--- web overview as ana"
dash=$(get ana /app/c/$slug/dashboards | grep -oE "/app/c/$slug/dashboards/[0-9a-f-]{36}" | head -1)
get ana "$dash" > $T/dash.html
grep -oE "Spent this month|Spending by category|Coming up|Open debts|Goals|Recent notes" $T/dash.html | sort -u | tr '\n' ',' ; echo
grep -c "Renew car insurance" $T/dash.html | sed 's/^/reminder in Coming up: /'
get ana /app/c/$slug | grep -oE "via (Claude Code|Grok on phone)" | sort | uniq -c
echo "dashboard=$B$dash"
echo "ANA=$ana LUIS=$luis"
