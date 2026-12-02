#!/usr/bin/env python3
"""Fake OpenCode Go gateway for header verification.

Never contacts the real gateway. It enforces the same traffic-identification
contract the real one documents, so a missing header fails here exactly as it
would upstream (403), without risking a ban on a real key.

Run:
    python fake_go_endpoint.py [--port 32128]

Endpoints (all under the base path /inference/go):
    GET  /inference/go/v1/models
    GET  /inference/go/v1/usage
    POST /inference/go/openai/v1/chat/completions   (SSE)

Every request is appended to fake_go_endpoint.log as one JSON line.
"""
from __future__ import annotations

import argparse
import json
import threading
import time
import uuid
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

BASE = "/inference/go"
LOG_PATH = "fake_go_endpoint.log"
_lock = threading.Lock()

MODELS = {
    "object": "list",
    "data": [
        {
            "id": "hy3",
            "object": "model",
            "owned_by": "opencode",
            "type": "chat",
            "modalities": {"input": ["text"], "output": ["text"]},
            "limit": {"context": 1000000, "output": 8192},
        },
        {
            "id": "deepseek-v4.1-flash",
            "object": "model",
            "owned_by": "opencode",
            "type": "chat",
            "modalities": {
                "input": ["text", "image/jpeg", "image/png", "image/gif", "image/webp"],
                "output": ["text"],
            },
            "limit": {"context": 1000000, "output": 384000},
        },
    ],
}

USAGE = {
    "usage": {
        "rolling": {"status": "ok", "percent": 3, "resetsAt": "2026-12-02T20:00:00.000Z"},
        "weekly": {"status": "ok", "percent": 1, "resetsAt": "2026-12-07T00:00:00.000Z"},
        "monthly": {"status": "ok", "percent": 1, "resetsAt": "2027-01-02T00:00:00.000Z"},
    }
}


def now_iso() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt: str, *args) -> None:  # silence default stderr spam
        pass

    def _read_body(self) -> bytes:
        length = int(self.headers.get("Content-Length") or 0)
        return self.rfile.read(length) if length else b""

    def _record(self, path: str, body: bytes, verdict: str, reason: str) -> None:
        entry = {
            "ts": now_iso(),
            "method": self.command,
            "path": path,
            "verdict": verdict,
            "reason": reason,
            "headers": {
                "x-opencode-session": self.headers.get("x-opencode-session"),
                "user-agent": self.headers.get("user-agent"),
                "authorization": _mask(self.headers.get("authorization")),
                "content-type": self.headers.get("content-type"),
            },
            "body_bytes": len(body),
        }
        with _lock:
            with open(LOG_PATH, "a", encoding="utf-8") as fh:
                fh.write(json.dumps(entry, ensure_ascii=False) + "\n")

    def _send_json(self, status: int, payload: dict) -> None:
        raw = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def _check_contract(self, require_session: bool = True) -> tuple[bool, str]:
        if require_session and not self.headers.get("x-opencode-session"):
            return False, "missing x-opencode-session"
        ua = (self.headers.get("user-agent") or "").strip().lower()
        if not ua:
            return False, "missing user-agent"
        if _looks_generic_ua(ua):
            return False, f"generic user-agent rejected: {ua}"
        if require_session:
            auth = self.headers.get("authorization") or ""
            if not auth.startswith("Bearer ") or len(auth) <= len("Bearer "):
                return False, "missing bearer token"
        return True, "ok"

    def do_GET(self) -> None:
        path = self.path.split("?", 1)[0]
        body = b""
        # The real gateway serves the model directory publicly and does not
        # require a session on it; only chat carries the full contract.
        if path == f"{BASE}/v1/models":
            ok, reason = self._check_contract(require_session=False)
            self._record(path, body, "allow" if ok else "deny", reason)
            if not ok:
                self._send_json(403, _err("forbidden", reason))
                return
            self._send_json(200, MODELS)
            return
        if path == f"{BASE}/v1/usage":
            ok, reason = self._check_contract(require_session=True)
            self._record(path, body, "allow" if ok else "deny", reason)
            if not ok:
                self._send_json(403, _err("forbidden", reason))
                return
            self._send_json(200, USAGE)
            return
        self._record(path, body, "deny", "unknown route")
        self._send_json(404, _err("not_found", f"unsupported route {path}"))

    def do_POST(self) -> None:
        path = self.path.split("?", 1)[0]
        body = self._read_body()
        if path != f"{BASE}/openai/v1/chat/completions":
            self._record(path, body, "deny", "unknown route")
            self._send_json(404, _err("not_found", f"unsupported route {path}"))
            return

        ok, reason = self._check_contract()
        self._record(path, body, "allow" if ok else "deny", reason)
        if not ok:
            self._send_json(403, _err("forbidden", reason))
            return

        try:
            req = json.loads(body or b"{}")
        except json.JSONDecodeError:
            self._send_json(400, _err("invalid_request", "body is not JSON"))
            return

        model = req.get("model", "hy3")
        wants_image = "image_url" in (body.decode("utf-8", "ignore"))
        echo = f"[fake-go] model={model} image={'yes' if wants_image else 'no'} ua={self.headers.get('user-agent')}"

        if req.get("stream"):
            self._stream_chat(model, echo)
        else:
            self._send_json(200, _completion(model, echo))

    def _stream_chat(self, model: str, echo: str) -> None:
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Connection", "keep-alive")
        self.end_headers()
        chunk_id = "chatcmpl-" + uuid.uuid4().hex[:12]
        created = int(time.time())

        def frame(delta: dict, finish: str | None = None, usage: dict | None = None) -> None:
            payload = {
                "id": chunk_id,
                "object": "chat.completion.chunk",
                "created": created,
                "model": model,
                "choices": [{"index": 0, "delta": delta, "finish_reason": finish}],
            }
            if usage is not None:
                payload["usage"] = usage
            self.wfile.write(b"data: " + json.dumps(payload).encode() + b"\n\n")
            self.wfile.flush()

        for token in _tokens(echo):
            frame({"content": token})
            time.sleep(0.02)
        frame({}, "stop")
        frame(
            {},
            None,
            {"prompt_tokens": 12, "completion_tokens": 20, "total_tokens": 32},
        )
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()


def _tokens(text: str):
    # split into small pieces so the client sees multiple deltas
    step = 8
    for i in range(0, len(text), step):
        yield text[i : i + step]


def _completion(model: str, echo: str) -> dict:
    return {
        "id": "chatcmpl-" + uuid.uuid4().hex[:12],
        "object": "chat.completion",
        "created": int(time.time()),
        "model": model,
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": echo},
                "finish_reason": "stop",
            }
        ],
        "usage": {"prompt_tokens": 12, "completion_tokens": 20, "total_tokens": 32},
    }


def _err(typ: str, message: str) -> dict:
    return {"error": {"type": typ, "message": message}}


def _mask(value: str | None) -> str | None:
    if not value:
        return None
    if len(value) <= 12:
        return value[:4] + "***"
    return value[:10] + "***" + value[-4:]


def _looks_generic_ua(ua: str) -> bool:
    generic = ("python-requests", "python-urllib", "node-fetch", "axios", "okhttp", "go-http-client", "curl/")
    return any(ua.startswith(prefix) or prefix in ua for prefix in generic)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=32128)
    parser.add_argument("--host", default="127.0.0.1")
    args = parser.parse_args()
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    print(f"fake opencode-go gateway on http://{args.host}:{args.port}{BASE}")
    print(f"log: {LOG_PATH}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nbye")


if __name__ == "__main__":
    main()
