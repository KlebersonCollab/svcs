import json
import sys
from typing import Any, Callable, Dict, Optional


class SVCSPlugin:
    """Minimal JSON-RPC 2.0 stdio plugin host SDK for SVCS."""

    def __init__(self, name: str) -> None:
        self.name = name
        self._handlers: Dict[str, Callable[[Dict[str, Any]], Any]] = {}

    def method(self, name: str) -> Callable[[Callable[[Dict[str, Any]], Any]], Callable[[Dict[str, Any]], Any]]:
        def decorator(fn: Callable[[Dict[str, Any]], Any]) -> Callable[[Dict[str, Any]], Any]:
            self._handlers[name] = fn
            return fn
        return decorator

    def handle_line(self, line: str) -> Optional[str]:
        raw = line.strip()
        if not raw:
            return None

        try:
            req = json.loads(raw)
        except json.JSONDecodeError:
            return json.dumps({
                "jsonrpc": "2.0",
                "id": None,
                "error": {"code": -32700, "message": "parse error"},
            })

        req_id = req.get("id")
        if req.get("jsonrpc") != "2.0" or not req.get("method"):
            if req_id is None:
                return None
            return json.dumps({
                "jsonrpc": "2.0",
                "id": req_id,
                "error": {"code": -32600, "message": "invalid request"},
            })

        if req_id is None:
            return None

        method_name = req["method"]
        handler = self._handlers.get(method_name)
        if handler is None:
            return json.dumps({
                "jsonrpc": "2.0",
                "id": req_id,
                "error": {"code": -32601, "message": f"method not found: {method_name}"},
            })

        params = req.get("params") or {}
        try:
            result = handler(params)
            return json.dumps({
                "jsonrpc": "2.0",
                "id": req_id,
                "result": result,
            })
        except Exception as exc:
            return json.dumps({
                "jsonrpc": "2.0",
                "id": req_id,
                "error": {"code": -32603, "message": str(exc)},
            })

    def serve_stdio(self) -> None:
        for line in sys.stdin:
            resp = self.handle_line(line)
            if resp is not None:
                sys.stdout.write(resp + "\n")
                sys.stdout.flush()
