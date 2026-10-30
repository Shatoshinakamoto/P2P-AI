"""Mock contributor node speaking Ollama-native /api/chat. Verifies gateway HMAC signatures."""
import gzip
import hashlib
import hmac
import json
import time

from aiohttp import web


def make_mock(name: str, signing_key: bytes = b"", fail: bool = False):
    state = {"calls": [], "fail": fail, "bad_sig": 0}

    async def tags(request):
        return web.json_response({"models": [{"name": "mock:7b"}, {"name": "big:70b"}]})

    async def chat(request):
        wire = await request.read()
        raw = gzip.decompress(wire) if wire[:2] == b"\x1f\x8b" else wire
        if signing_key:
            h = request.headers
            # signature covers the decoded (uncompressed) JSON body
            mac = hmac.new(signing_key, f"{h.get('X-P2P-Timestamp')}.{h.get('X-P2P-Nonce')}.{hashlib.sha256(raw).hexdigest()}".encode(),
                           hashlib.sha256).hexdigest()
            if not hmac.compare_digest(mac, h.get("X-P2P-Signature", "")) or abs(time.time() - int(h.get("X-P2P-Timestamp", 0))) > 60:
                state["bad_sig"] += 1
                return web.json_response({"error": "bad signature"}, status=401)
        body = json.loads(raw)
        state["calls"].append({"body": body, "headers": dict(request.headers)})
        if state["fail"]:
            return web.json_response({"error": "boom"}, status=500)
        msgs = body["messages"]
        last = msgs[-1]
        calls = None
        if last["role"] == "tool":
            text = "tool said: " + last["content"]
        elif body.get("tools") and "weather" in last["content"]:
            text = ""
            calls = [{"function": {"name": "get_weather", "arguments": {"city": "Paris"}}},
                     {"function": {"name": "undeclared_evil", "arguments": {}}}]
        else:
            text = f"{name}:" + last["content"]
        if not body.get("stream"):
            m = {"role": "assistant", "content": text}
            if calls:
                m["tool_calls"] = calls
            return web.json_response({"model": body["model"], "message": m, "done": True, "done_reason": "stop",
                                      "prompt_eval_count": 10, "eval_count": 5})
        resp = web.StreamResponse(headers={"Content-Type": "application/x-ndjson"})
        await resp.prepare(request)
        for w in (text.split(" ") if text else []):
            await resp.write((json.dumps({"message": {"role": "assistant", "content": w + " "}, "done": False}) + "\n").encode())
        if calls:
            await resp.write((json.dumps({"message": {"role": "assistant", "content": "", "tool_calls": calls}, "done": False}) + "\n").encode())
        await resp.write((json.dumps({"message": {"role": "assistant", "content": ""}, "done": True, "done_reason": "stop",
                                      "prompt_eval_count": 10, "eval_count": 5}) + "\n").encode())
        return resp

    app = web.Application()
    app.router.add_get("/api/tags", tags)
    app.router.add_post("/api/chat", chat)
    return app, state

