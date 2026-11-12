"""Drives the Python client against a real gateway for scripts/client_sdk_e2e.py (--client python).

Not a unit test (its name does not start with test_, so unittest discovery skips it).
Inputs: P2P_AI_URL, P2P_AI_KEY_FILE (0600 file holding the user key), P2P_AI_CA_FILE and P2P_AI_MODEL from the
environment the script builds. Output: one JSON line per check {"name", "ok", "detail"}.
SECURITY: the key is read from the file and never printed (CWE-532); details hold statuses and counts, not secrets.
Exit code 0 (the Python script decides from the lines), 2 on missing settings.
"""
from __future__ import annotations

import hashlib
import io
import json
import os
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from p2pai import APIError, Client, InvalidIdError  # noqa: E402


def main() -> int:
    url, key_file = os.environ.get("P2P_AI_URL", ""), os.environ.get("P2P_AI_KEY_FILE", "")
    ca, model = os.environ.get("P2P_AI_CA_FILE", ""), os.environ.get("P2P_AI_MODEL", "")
    if not (url and key_file and ca and model):
        print("e2e_driver: P2P_AI_URL, P2P_AI_KEY_FILE, P2P_AI_CA_FILE and P2P_AI_MODEL are required", file=sys.stderr)
        return 2
    key = Path(key_file).read_text().strip()
    c = Client(url, key, ca_file=ca, user_agent="client-sdk-e2e")

    def check(name, fn):
        try:
            ok, detail = fn()
        except Exception as e:  # noqa: BLE001 - report any failure as a failed check
            ok, detail = False, f"{type(e).__name__}: {str(e)[:200]}"
        print(json.dumps({"name": name, "ok": bool(ok), "detail": str(detail)[:200]}), flush=True)

    check("health over verified TLS", lambda: ((h := c.health())["status"] == "ok" and h["nodes_online"] == 1, h))
    check("models lists the node's model", lambda: (any(m["id"] == model for m in c.models()), ""))
    check("model(id) returns the catalog entry", lambda: (c.model(model)["id"] == model, ""))

    def chat():
        r = c.chat(model, [{"role": "user", "content": "say hi"}])
        return r["choices"][0]["message"]["content"] == "hi there" and r["usage"]["total_tokens"] > 0, r["choices"][0]["message"]["content"]
    check("chat: the node's answer and usage", chat)

    def stream():
        parts = [ch["choices"][0]["delta"].get("content") or "" for ch in
                 c.chat_stream(model, [{"role": "system", "content": "brief"}, {"role": "user", "content": "q"}])]
        return "".join(parts) == "hi there" and len(parts) >= 2, f"{len(parts)} chunks"
    check("chat_stream: chunks until [DONE]", stream)

    def emb():
        d = c.embeddings(model, ["abcd", "ab"])["data"]
        return len(d) == 2 and d[0]["embedding"][0] == 4 and d[1]["embedding"][0] == 2, [x["embedding"][:3] for x in d]
    check("embeddings: one vector per input", emb)
    check("usage: requests and the key's cap", lambda: ((u := c.usage())["requests"] >= 3 and u["monthly_cap"] == 100000, u["requests"]))

    content = f"py client e2e {time.time()}".encode()
    state = {}

    def upload():
        f = c.upload_file("py-notes.txt", io.BytesIO(content))
        state["fid"] = f["id"]
        rec = c.file(f["id"])
        return rec["sha256"] == hashlib.sha256(content).hexdigest() and rec["filename"] == "py-notes.txt", rec.get("state")
    check("upload_file (stream), then file(): the gateway's SHA-256 matches", upload)
    check("files lists the upload", lambda: (any(f["id"] == state.get("fid") for f in c.files()), ""))

    def download():
        out = io.BytesIO()
        n = c.download_file(state["fid"], out)
        return n == len(content) and out.getvalue() == content, f"{n} bytes"
    check("download_file: the same bytes, checked against the ETag", download)

    def delete():
        c.delete_file(state["fid"])
        try:
            c.file(state["fid"])
            return False, "still there"
        except APIError as e:
            return e.status == 404, str(e)
    check("delete_file, then 404", delete)

    def projects():
        p = c.create_project("py-demo", "made by client_sdk_e2e")
        listed = any(x["id"] == p["id"] and x["role"] == "owner" for x in c.projects())
        got = c.project(p["id"])["name"] == "py-demo"
        c.delete_project(p["id"])
        gone = not any(x["id"] == p["id"] for x in c.projects())
        return listed and got and gone, f"{listed} {got} {gone}"
    check("create_project / projects / project / delete_project", projects)
    check("raw: a route without a typed method", lambda: (isinstance(c.raw("GET", "/v1/toolkits"), dict), ""))

    def no_ca():
        try:
            Client(url, key).health()
            return False, "accepted"
        except ConnectionError as e:
            return "CERTIFICATE_VERIFY_FAILED" in str(e) or "certificate" in str(e).lower(), str(e)[:120]
    check("without the CA file the certificate is refused", no_ca)

    def wrong_key():
        try:
            Client(url, "p2p-" + "0" * 40, ca_file=ca).usage()
            return False, "accepted"
        except APIError as e:
            return e.status == 401, str(e)
    check("a wrong key gets 401", wrong_key)

    def bad_id():
        try:
            c.file("../admin")
            return False, "accepted"
        except InvalidIdError:
            return True, ""
    check("an id with a path is refused before any request", bad_id)
    return 0


if __name__ == "__main__":
    sys.exit(main())
