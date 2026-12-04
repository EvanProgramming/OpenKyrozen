from __future__ import annotations

import os
import time
import hmac
import ipaddress
from pathlib import Path

from fastapi import HTTPException, Request


def _is_loopback_client(self, request: Request) -> bool:
    service = self
    """Return True only for a direct loopback/test client connection."""
    host = request.client.host if request.client else ""
    if host in service._LOCAL_CLIENT_NAMES:
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


def require_api_access(self, request: Request) -> None:
    service = self
    """Protect API/MCP routes with a bearer token or direct loopback access."""
    if service._SERVER_TOKEN:
        supplied = request.headers.get("authorization", "")
        if supplied.lower().startswith("bearer "):
            supplied = supplied[7:].strip()
        else:
            supplied = request.headers.get("x-kyrozen-token", "").strip()
        if hmac.compare_digest(supplied, service._SERVER_TOKEN):
            return
        raise HTTPException(
            status_code=401,
            detail="Authentication required",
            headers={"WWW-Authenticate": "Bearer"},
        )
    if service._is_loopback_client(request):
        return
    raise HTTPException(
        status_code=503,
        detail="Set KYROZEN_SERVER_TOKEN before exposing the server beyond localhost",
    )


def _sanitize_api_message(self, message: str) -> str:
    service = self
    """Apply the same prompt-injection filter to headless API requests."""
    sanitized, flagged = service._agent._sanitize_input(message)
    if flagged:
        service._audit("PROMPT_INJECTION_FILTERED", "API message contained a known pattern")
    return sanitized


def _audit_log_path(self) -> Path:
    service = self
    explicit = os.environ.get("KYROZEN_AUDIT_LOG", "").strip()
    if explicit:
        return Path(explicit).expanduser()
    return service._agent._state_root() / "kyrozen_audit.log"


def _audit(self, event: str, detail: str = "", user: str = "anonymous") -> None:
    service = self
    """Append an audit entry to the log file."""
    ts = time.strftime("%Y-%m-%dT%H:%M:%S")
    try:
        audit_path = service._audit_log_path()
        audit_path.parent.mkdir(parents=True, exist_ok=True)
        with open(audit_path, "a") as f:
            f.write(f"[{ts}] [{user}] {event} | {detail}\n")
    except Exception:
        pass
