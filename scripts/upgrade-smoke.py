#!/usr/bin/env python3
"""Seed/check a disposable upgrade fixture through the public HTTP interfaces.

Only standard-library dependencies. The state file contains disposable credentials.
"""
import http.cookiejar
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

mode, base, state_path = sys.argv[1:]
jar = http.cookiejar.CookieJar()
client = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def request(path, data=None, token=None, content_type=None):
    headers = {}
    if token:
        headers["Authorization"] = "Bearer " + token
    if content_type:
        headers["Content-Type"] = content_type
    req = urllib.request.Request(base + path, data=data, headers=headers)
    try:
        with client.open(req, timeout=15) as response:
            return response.read(), response.geturl()
    except urllib.error.HTTPError as exc:
        raise RuntimeError(f"{path}: HTTP {exc.code}: {exc.read().decode()}") from exc


def form(path, **values):
    return request(path, urllib.parse.urlencode(values).encode())


def api(path, data=None):
    body = json.dumps(data).encode() if data is not None else None
    return json.loads(request("/api/v1" + path, body, state["token"], "application/json")[0])


def mcp(name, arguments):
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                       "params": {"name": name, "arguments": arguments}}).encode()
    req = urllib.request.Request(base + "/mcp", body, {
        "Authorization": "Bearer " + state["token"],
        "Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
    with client.open(req, timeout=15) as response:
        raw = response.read().decode()
    if raw.startswith("{"):
        result = json.loads(raw)
    else:
        result = json.loads(next(line[6:] for line in raw.splitlines() if line.startswith("data: ")))
    assert "error" not in result, result
    assert not result["result"].get("isError"), result
    return result["result"]["structuredContent"]


content = b"Memi upgrade attachment\x00\xff\n"
if mode == "seed":
    state = {"email": "upgrade@example.test", "password": "upgrade-secret-123"}
    form("/signup", name="Ana Bogotá", email=state["email"], password=state["password"])
    state["session"] = next(cookie.value for cookie in jar if cookie.name == "memi_session")
    _, url = form("/app/collections/new", name="Upgrade household", timezone="America/Bogota", currency="COP")
    state["slug"] = re.search(r"/app/c/([^/]+)", url)[1]
    form(f"/app/c/{state['slug']}/invites", role="editor")
    page, _ = form("/app/tokens", name="upgrade-agent", scope="write", default_collection=state["slug"])
    state["token"] = re.search(rb"memi_[a-z0-9]{40,}", page)[0].decode()
    entry = api("/entries", {"type": "note", "title": "Bogotá café upgrade", "body": "Unicode café 🏠",
                            "tags": ["upgrade", "café"], "assignees": ["me", "agent:me"]})
    state["entry"] = entry["id"]
    api(f"/entries/{entry['id']}/annotations", {"text": "Preserved annotation"})
    expense = api("/entries", {"type": "expense", "title": "Upgrade groceries",
                               "data": {"amount": 123.45, "category": "groceries", "paid_by": "me"}})
    state["expense"] = expense["id"]
    boundary = "memi-upgrade-boundary"
    payload = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="receipt.bin"\r\n'
               'Content-Type: application/octet-stream\r\n\r\n').encode() + content + f"\r\n--{boundary}--\r\n".encode()
    attachment = json.loads(request(f"/api/v1/entries/{entry['id']}/attachments", payload,
                                   state["token"], "multipart/form-data; boundary=" + boundary)[0])
    state["attachment"] = attachment["id"]
    Path(state_path).write_text(json.dumps(state))
else:
    assert mode == "check", mode
    state = json.loads(Path(state_path).read_text())
    # Test the OLD browser session before creating another through password login.
    req = urllib.request.Request(base + f"/app/c/{state['slug']}/entries/{state['entry']}",
                                 headers={"Cookie": "memi_session=" + state["session"]})
    with urllib.request.urlopen(req, timeout=15) as response:
        assert "/login" not in response.geturl()
        assert "Bogotá café upgrade" in response.read().decode()
    form("/login", email=state["email"], password=state["password"])
    assert any(cookie.name == "memi_session" for cookie in jar)
    me = api("/me")
    assert me["email"] == state["email"]
    entry = api("/entries/" + state["entry"])
    assert entry["title"] == "Bogotá café upgrade"
    assert entry["body"] == "Unicode café 🏠"
    assert entry["annotations"][0]["text"] == "Preserved annotation"
    assert len(entry["assignees"]) == 2
    assert api("/entries/" + state["expense"])["data"]["amount"] == 123.45
    data, _ = request("/api/v1/attachments/" + state["attachment"], token=state["token"])
    assert data == content
    assert api("/entries?q=" + urllib.parse.quote("café"))["total"] == 1
    assert api("/entries?assignee=agent:me")["total"] == 1
    aggregate = api("/aggregate", {"op": "sum", "field": "amount", "types": ["expense"]})
    assert aggregate["total"] == 123.45, aggregate
    assert mcp("get_entry", {"id": state["entry"]})["title"] == entry["title"]
    assert mcp("remember", {"type": "note", "title": "MCP after restore"})["id"]
    assert api("/entries", {"type": "note", "title": "REST after restore"})["id"]
    title = "Web " + uuid.uuid4().hex
    form(f"/app/c/{state['slug']}/entries/new", type="note", title=title)
    assert api("/entries?q=" + urllib.parse.quote(title))["total"] == 1
print(f"{mode}: web, credentials, REST, MCP and attachment checks passed")
