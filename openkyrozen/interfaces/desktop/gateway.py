"""Bind the ordinary authenticated FastAPI service to one desktop workspace."""
from __future__ import annotations

import hashlib
import re
import secrets
import socket
import threading
import time
from urllib.parse import unquote

import httpx
import uvicorn

from openkyrozen.learning.worker import worker_is_running
from openkyrozen.interfaces.web.service import WebService
from openkyrozen.tasks.scheduler import JobScheduler


def valid_api_path(path):
    if not isinstance(path, str) or not re.fullmatch(
        r"/api/(?:v2/|health\b|cost\b|memory\b|webhooks\b|voice\b)[\w.%:~/+-]*", path
    ) or re.search(r"%(?![0-9a-fA-F]{2})", path):
        return False
    try:
        parts = [unquote(part, errors="strict") for part in path.split("/")[1:]]
    except UnicodeError:
        return False
    return all(part not in {"", ".", ".."} and not re.search(r"[/\\\x00-\x1f\x7f]|%[0-9a-fA-F]{2}", part)
               for part in parts)


class DesktopScheduler(JobScheduler):
    def schedule_every(self, name, interval_seconds, *, job_id=None, **kwargs):
        # The legacy worker ID is a database-wide primary key.
        if job_id in {"job_durable_task_worker", "job_learning_cycle"} and (self.workspace_id, self.user_id) != ("default", "local"):
            suffix = hashlib.sha256(f"{self.workspace_id}\0{self.user_id}".encode()).hexdigest()[:20]
            job_id += "_" + suffix
        return super().schedule_every(name, interval_seconds, job_id=job_id, **kwargs)


class WorkspaceGateway(WebService):
    def __init__(self, application, session):
        super().__init__(application)
        self.session = session
        self._SERVER_ACTOR_ID = session.memory.user_id
        self._SERVER_TOKEN = secrets.token_urlsafe(32)
        with self._agent.use_session(session):
            self.scope_id = self._agent.interaction_workspace_id()
            self._scheduler_instance = DesktopScheduler(
                session.memory.store, workspace_id=self.scope_id, user_id=self._SERVER_ACTOR_ID,
            )
            for job_type in ("chat", "learning_cycle", "task_worker"):
                self._scheduler.register_callback(job_type, self._run_scheduled_job)

    def ensure_learning_job(self):
        if (self._agent.learning_runtime()["status"] == "ready"
                and not any(job["payload"].get("type") == "learning_cycle" for job in self._scheduler.list_jobs())):
            self._scheduler.schedule_every("learning-cycle", 30, job_id="job_learning_cycle",
                                           payload={"type": "learning_cycle"})

    def _run_scheduled_job(self, job):
        # A separately running CLI can own idle learning for the same folder.
        # Explicit user-created learning schedules retain their requested cadence.
        if job["id"].startswith("job_learning_cycle") and job["name"] == "learning-cycle":
            if not self._agent.llm_provider or worker_is_running(self.session.workspace.root):
                return
        return super()._run_scheduled_job(job)

    def _legacy_session_workspace_id(self):
        # Unscoped conversation records from another project cannot identify this chat.
        return self.scope_id

    async def api_v2_sessions(self, limit: int = 100):
        return {"sessions": self.session.memory.store.list_sessions(
            workspace_id=self.scope_id, user_id=self._SERVER_ACTOR_ID, limit=max(1, min(limit, 500)),
        )}

    async def serve(self, scope, receive, send):
        # HTTP clients stay in the folder the user shared, including after a sidebar switch.
        with self._agent.use_session(self.session):
            await self.app(scope, receive, send)

    def _run_session_chat(self, session, message, **kwargs):
        # SSE and scheduled turns can run in their own threads. Bind the original
        # workspace and the web capability ceiling before opening their session.
        runtime = self._agent
        with runtime.use_session(self.session):
            token = runtime._surface_capability_override.set(self._server_capabilities("web"))
            try:
                return super()._run_session_chat(session, message, **kwargs)
            finally:
                runtime._surface_capability_override.reset(token)

    def tick(self):
        with self._agent.use_session(self.session):
            self._scheduler.tick()

    async def request(self, session, method, path, query, body, *, approve=None):
        async def native_request(scope, receive, send):
            # This private ASGI request state cannot be set with an HTTP header or body.
            scope.setdefault("state", {})["native_approval"] = approve
            await self.app(scope, receive, send)
        transport = httpx.ASGITransport(app=native_request, raise_app_exceptions=False)
        headers = {"Authorization": "Bearer " + self._SERVER_TOKEN}
        with self._agent.use_session(session):
            async with httpx.AsyncClient(transport=transport, base_url="http://desktop.local",
                                         headers=headers, trust_env=False) as client:
                response = await client.request(method, path, params=query, json=body)
        try:
            data = response.json()
        except ValueError:
            data = {"detail": response.reason_phrase}
        return response.status_code, data


class LocalListener:
    """One optional authenticated loopback listener. The desktop owns the app lifecycle."""
    def __init__(self):
        self.server = self.thread = self.gateway = None
        self.port = None

    def state(self):
        return {"running": bool(self.thread and self.thread.is_alive() and self.server.started),
                "host": "127.0.0.1", "port": self.port}

    def start(self, gateway, port, token):
        if self.thread and self.thread.is_alive():
            return 409, {"detail": "A local server is already running."}
        if not isinstance(token, str) or not token.strip() or not token.strip().isascii():
            return 400, {"detail": "Enter an ASCII access token for the local server."}
        if type(port) is not int or not 0 <= port <= 65535:
            return 400, {"detail": "Choose a TCP port between 0 and 65535."}
        sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        try:
            sock.bind(("127.0.0.1", port))
            sock.listen()
            self.port = sock.getsockname()[1]
        except OSError as exc:
            sock.close()
            return 409, {"detail": str(exc)}
        self.gateway = gateway
        self.gateway._SERVER_TOKEN = token.strip()
        config = uvicorn.Config(gateway.serve, interface="asgi3", lifespan="off", ws="none",
                                http="h11", loop="asyncio", access_log=False, log_config=None,
                                proxy_headers=False, timeout_graceful_shutdown=2)
        self.server = uvicorn.Server(config)
        def run():
            try:
                self.server.run(sockets=[sock])
            finally:
                sock.close()
        self.thread = threading.Thread(target=run, name="desktop-local-api", daemon=True)
        self.thread.start()
        deadline = time.monotonic() + 10
        while self.thread.is_alive() and not self.server.started and time.monotonic() < deadline:
            time.sleep(.01)
        if not self.state()["running"]:
            self.stop()
            return 503, {"detail": "The local server could not start."}
        return 200, self.state()

    def stop(self):
        if self.server:
            self.server.should_exit = True
            self.thread.join(timeout=4)
            if self.thread.is_alive():
                return 503, {"detail": "Waiting for local requests to finish."}
            self.gateway._SERVER_TOKEN = secrets.token_urlsafe(32)
            with self.gateway._browser_auth_lock:
                self.gateway._browser_auth_sessions.clear()
        self.server = self.thread = self.gateway = self.port = None
        return 200, self.state()
