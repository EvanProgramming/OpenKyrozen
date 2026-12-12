"""Native desktop adapter. The interactive agent and tool executor remain in Python."""
from __future__ import annotations

import asyncio
import base64
import json
import re
import threading
import uuid
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import unquote

from openkyrozen.interfaces.tui.backend import Backend
from openkyrozen.workspace.context import source_scope_id
from openkyrozen.interfaces.tui.protocol import (
    MAX_LINE_BYTES, MAX_REQUEST_ID_CHARS, PROTOCOL_VERSION, _OUTPUT_LOCK,
    _SENSITIVE_KEY_RE, _redact,
)
from .gateway import LocalListener, WorkspaceGateway, valid_api_path
from .maintenance import run_maintenance


def _redacted_data(value):
    if isinstance(value, str):
        return _redact(value, limit=len(value))
    if isinstance(value, dict):
        return {k: "<redacted>" if _SENSITIVE_KEY_RE.search(k) else _redacted_data(v)
                for k, v in value.items()}
    if isinstance(value, (list, tuple)):
        return [_redacted_data(v) for v in value]
    if value is None or isinstance(value, (bool, int, float)):
        return value
    return _redact(value)


class DesktopBackend(Backend):
    def __init__(self, application=None):
        super().__init__(application)
        self._gateways = {}
        self._gateway_lock = threading.RLock()
        self._listener = LocalListener()
        self._pool = ThreadPoolExecutor(max_workers=4, thread_name_prefix="desktop-admin")
        self._writes = ThreadPoolExecutor(max_workers=1, thread_name_prefix="desktop-write")
        self._slots = threading.BoundedSemaphore(8)
        self._mutations = 0
        self._poller = None
        self._history_refresh = threading.local()
        self._rollback_preview = None

    def _check_for_update(self):
        # The Mac app checks for whole-bundle releases from its application menu.
        return

    def _startup_chat_id(self, payload):
        session_id = payload.get("resume_session_id")
        scope = self.agent.interaction_workspace_id()
        if (payload.get("resume_scope_id") == scope and isinstance(session_id, str)
                and re.fullmatch(r"(?:chat-[a-zA-Z0-9_.:-]{1,123}|surface:tui)", session_id)):
            memory = self.agent.memory_bank
            identity = {"user_id": memory.user_id, "workspace_id": scope, "session_id": session_id}
            if (memory.store.history_head(**identity) or memory.store.conversation_head(**identity)
                    or memory.store.list_events(limit=1, **identity)):
                return session_id
        return self._new_chat_id()

    def _command(self, name, args, request_id):
        name = self._canonical_command(name)
        words = name.split(maxsplit=1)
        command = words[0].lower().lstrip("/") if words else ""
        if command == "update":
            self.emit("response", request_id, text="Choose Check for Updates from the OpenKyrozen menu.")
            return
        if command == "rollback":
            arguments = words[1] if len(words) == 2 else args if isinstance(args, str) else ""
            if self._handle_rollback(arguments, request_id):
                return
        result = super()._command(name, args, request_id)
        if command.replace("-", "_") in {"api_key", "provider", "model", "self_learning", "custom_provider"}:
            if self._active_session_id and self.agent.llm_provider is not None:
                self._start_background_learning()
        return result

    def _handle_rollback(self, arguments, request_id):
        words = arguments.split()
        if not words or words[0].lower() in {"help", "cancel"}:
            self._rollback_preview = None
            return False
        runtime = self.agent
        manager = runtime.history_manager()
        try:
            session = runtime.current_session
            identity = (runtime.interaction_workspace_id(), session.session_id)
            if len(words) == 1:
                target = manager.resolve_selector(words[0])
                head = manager.current()
                self._rollback_preview = (identity, words[0], target["id"], head["id"]) if head else None
                return False
            if len(words) != 2 or words[1].lower() != "confirm":
                return False
            preview, self._rollback_preview = self._rollback_preview, None
            if not preview or preview[:2] != (identity, words[0]) or self._busy:
                raise runtime.HistoryError("Preview the current history before restoring it.")
            runtime.restore_history(preview[2], confirm="rollback", expected_head=preview[3])
            self._refresh_history(request_id)
            self.status("ready", "History restored. Recovery point saved.", request_id)
        except runtime.HistoryError as exc:
            self.emit("error", request_id, code="rollback_failed", error=str(exc))
        return True

    def _refresh_history(self, request_id):
        session = self.agent.current_session
        session.messages = self.agent.conversation_history.display_messages()
        session.history_loaded = True
        session.messages_compacted = False
        self._history_refresh.replace = True
        try:
            self._emit_bound_state(request_id)
        finally:
            self._history_refresh.replace = False

    @staticmethod
    def _canonical_command(name):
        words = name.strip().split(maxsplit=1)
        if not words:
            return name
        aliases = {"gh": "github", "permission": "permissions", "assist": "decision-assist",
                   "p": "provider", "key": "api_key", "index": "learn", "task": "tasks",
                   "learning-settings": "self-learning", "exit": "quit"}
        head = words[0]
        alias = aliases.get(head.lower().lstrip("/"))
        if alias:
            words[0] = ("/" if head.startswith("/") else "") + alias
        return " ".join(words)

    def _approval(self, action, args=None):
        request = self.agent._approval_request.get()
        return super()._approval(request if request is not None else action, args)

    def _approval_closed(self, approval_id, *, approved, expired):
        self.emit("approval_closed", approval_id, approved=approved, expired=expired)

    def _finish_turn_attachments(self):
        self._staged_attachments.clear()

    def _start_background_learning(self):
        # The native app drives configured learning through its persisted scheduler.
        self._gateway().ensure_learning_job()

    def _attach(self, args, request_id):
        with self._state_lock:
            if self._busy:
                self.emit("error", request_id, code="busy", error="Finish the active turn before attaching files.")
                return
            super()._attach(args, request_id)

    def _emit_bound_state(self, request_id):
        self._gateway()
        super()._emit_bound_state(request_id)

    def _completed_turn(self, reply):
        gateway = self._gateway()
        if gateway._webhooks and not self._stopping.is_set():
            session = self.agent.current_session
            metadata = {"session_id": session.session_id, "user_id": session.memory.user_id,
                        "profile": self.agent._agent_profile_mode}
            self._pool.submit(gateway._emit_chat_completed, metadata, reply, streamed=True)

    def _quiet_call(self, function, *args, **kwargs):
        # The desktop entry point reserves a dedicated output FD at startup.
        # Redirecting sys.stdout per thread would race with other active requests.
        return function(*args, **kwargs)

    def _gateway(self):
        session = self.agent.current_session
        key = (session.memory.user_id, self.agent.interaction_workspace_id(), session.workspace.root)
        with self._gateway_lock:
            if key not in self._gateways:
                self._gateways[key] = WorkspaceGateway(self.application, session)
            return self._gateways[key]

    def _poll(self):
        while not self._stopping.wait(2):
            with self._gateway_lock:
                gateways = tuple(self._gateways.values())
            for gateway in gateways:
                if self._stopping.is_set():
                    return
                try:
                    if Path(gateway.session.workspace.root).is_dir():
                        gateway.tick()
                except Exception as exc:
                    self.emit("error", code="scheduler_failed", error=_redact(exc))

    def _restore_scheduled_workspaces(self):
        runtime = self.agent
        memory = runtime.memory_bank
        registered = {memory.workspace_id: None}
        for row in memory.store.list_events("tui.project_opened", limit=None,
                                            workspace_id=memory.workspace_id, user_id=memory.user_id):
            record = row["payload"]
            path = record.get("path")
            if path and Path(path).is_dir() and source_scope_id(path) == record.get("source_scope_id"):
                registered[record["source_scope_id"]] = path
        for scope_id, path in registered.items():
            if scope_id == runtime.interaction_workspace_id() or not memory.store.list_schedules(
                    workspace_id=scope_id, user_id=memory.user_id, enabled=True, limit=1):
                continue
            # Launch-context setup normally changes the foreground session. Use a
            # disposable session to construct a separate, workspace-bound worker.
            worker_id = "surface:desktop-scheduler"
            temporary = runtime._create_session(worker_id, memory.user_id, runtime.current_session.workspace,
                                                runtime.interaction_workspace_id())
            try:
                with runtime.use_session(temporary):
                    runtime.configure_launch_context(project_path=path, global_mode=path is None)
                    with runtime.use_session(runtime.open_session(worker_id, user_id=memory.user_id)):
                        self._gateway()
            finally:
                temporary.process_manager.close()

    def start(self, payload, request_id):
        super().start(payload, request_id)
        if self._active_session_id:
            self._gateway()
            if self._poller is None:
                self._restore_scheduled_workspaces()
                self._poller = threading.Thread(target=self._poll, name="desktop-scheduler", daemon=True)
                self._poller.start()

    def emit(self, event, request_id=None, **payload):
        if event == "agents":
            return super().emit(event, request_id, **payload)
        if event == "navigation" and self._active_session_id:
            journal = self.agent.conversation_history
            replace = getattr(self._history_refresh, "replace", False)
            if replace:
                payload["replace_transcript"] = True
            if journal.head or replace:
                payload["messages"] = [{"role": m["role"], "text": m["content"]}
                                       for m in journal.display_messages()]
        message = {"v": PROTOCOL_VERSION, "event": event, "request_id": request_id,
                   **_redacted_data(payload)}
        raw = json.dumps(message, ensure_ascii=False, separators=(",", ":")).encode()
        if len(raw) < MAX_LINE_BYTES:
            with _OUTPUT_LOCK:
                self._output.write(raw.decode() + "\n")
                self._output.flush()
            return
        size = 32 * 1024
        transfer = uuid.uuid4().hex
        total = (len(raw) + size - 1) // size
        for index in range(total):
            piece = raw[index * size:(index + 1) * size]
            # Write already-redacted bytes. Base64 must never pass through the text redactor.
            frame = {"v": PROTOCOL_VERSION, "event": "desktop_chunk", "request_id": request_id,
                     "transfer_id": transfer, "index": index, "total": total,
                     "base64": base64.b64encode(piece).decode("ascii")}
            with _OUTPUT_LOCK:
                self._output.write(json.dumps(frame, separators=(",", ":")) + "\n")
                self._output.flush()

    @staticmethod
    def validate(payload):
        extra = ("desktop_api", "desktop_server", "desktop_maintenance")
        if not isinstance(payload, dict) or payload.get("command") not in extra:
            return Backend.validate(payload)
        request_id = payload.get("request_id", "")
        if not isinstance(request_id, str) or len(request_id) > MAX_REQUEST_ID_CHARS:
            return None, "Invalid request_id."
        if len(json.dumps(payload, ensure_ascii=False).encode()) > MAX_LINE_BYTES:
            return None, "Message is too large."
        if payload["command"] == "desktop_api":
            if not valid_api_path(payload.get("path")) or payload.get("method") not in ("GET", "POST", "DELETE"):
                return None, "Use an administrative API path and a supported HTTP method."
            if not all(isinstance(payload.get(k, {}), dict) for k in ("query", "body")):
                return None, "Query and body must be objects."
        return payload, None

    def api(self, payload):
        if not self._active_session_id:
            return 409, {"detail": "Start a desktop session first."}
        session = self.agent.current_session
        scope = self.agent.interaction_workspace_id()
        active_id = session.session_id
        if payload.get("scope_id", scope) != scope or payload.get("session_id", active_id) != active_id:
            return 409, {"detail": "The active workspace or conversation changed."}
        method, path = payload["method"], payload["path"]
        query, body = dict(payload.get("query", {})), dict(payload.get("body", {}))
        if not valid_api_path(path):
            return 400, {"detail": "Invalid API path."}
        parts = [unquote(part) for part in path.strip("/").split("/")]
        requested = [value["session_id"] for value in (query, body) if "session_id" in value]
        if parts[:3] == ["api", "v2", "sessions"] and len(parts) > 3:
            requested.append(parts[3])
        schedule = body.get("payload")
        if path == "/api/v2/schedules" and isinstance(schedule, dict) and schedule.get("type") == "chat":
            if "session_id" in schedule:
                requested.append(schedule["session_id"])
            body["payload"] = {**schedule, "session_id": active_id}
        if any(value != active_id for value in requested):
            return 403, {"detail": "Select that conversation before accessing it."}
        if parts[:3] == ["api", "v2", "sessions"] and parts[-1] == "rollback":
            if self._busy:
                return 409, {"detail": "Finish the active turn before restoring history."}
            if not body.get("expected_head_id"):
                return 400, {"detail": "Review the current history before restoring it."}
        if path == "/api/v2/tasks" or path == "/api/v2/agents/run":
            (query if method == "GET" else body)["session_id"] = active_id
        if path in {"/api/v2/events", "/api/v2/system-one/diagnostics", "/api/v2/fast/diagnostics"} or path.startswith("/api/v2/agents/runs"):
            query["session_id"] = active_id
        if parts[:3] == ["api", "v2", "tasks"] and parts[-1] == "resume" and len(parts) == 5:
            tasks = session.memory.store.list_tasks(workspace_id=scope, session_id=active_id,
                                                    user_id=session.memory.user_id)
            if not any(task["id"] == parts[3] for task in tasks):
                return 404, {"detail": "Task not found in this conversation."}
        gateway = self._gateway()
        status, data = asyncio.run(gateway.request(session, method, path, query, body or None, approve=self._approval))
        if method == "POST" and path == "/api/v2/learning/provider" and status == 200 and self.agent.llm_provider:
            gateway.ensure_learning_job()
        if status == 200 and parts[:3] == ["api", "v2", "sessions"] and parts[-1] == "rollback":
            self._refresh_history(payload.get("request_id"))
        return status, data

    def server_control(self, payload):
        action = payload.get("action")
        with self._gateway_lock:
            if action == "status":
                return 200, self._listener.state()
            if action == "stop":
                return self._listener.stop()
            if action == "start" and self._active_session_id:
                return self._listener.start(self._gateway(), payload.get("port", 8000), payload.get("token"))
        return 400, {"detail": "Start a session and choose a supported server action."}

    def _run_operation(self, payload, operation, *, mutation=False, cancellation=False):
        request_id = payload.get("request_id") or uuid.uuid4().hex
        if not self._slots.acquire(blocking=False):
            self.emit("desktop_result", request_id, status=429, data={"detail": "Too many pending requests."})
            return
        session = self.agent.current_session
        if mutation:
            self._mutations += 1

        def work():
            try:
                with self.agent.use_session(session):
                    status, data = operation(payload)
                self.emit("desktop_result", request_id, status=status, data=data)
            except (ValueError, OSError, RuntimeError) as exc:
                self.emit("desktop_result", request_id, status=400, data={"detail": _redact(exc)})
            except Exception as exc:
                self.emit("desktop_result", request_id, status=500,
                          data={"detail": f"{type(exc).__name__}: {_redact(exc)}"})
            finally:
                with self._gateway_lock:
                    if mutation:
                        self._mutations -= 1
                self._slots.release()
        executor = self._writes if mutation and not cancellation else self._pool
        executor.submit(work)

    def dispatch(self, payload):
        cmd = payload["command"]
        request_id = payload.get("request_id")
        command_name = self._canonical_command(str(payload.get("name", ""))).split(maxsplit=1)
        name = command_name[0].lower().lstrip("/") if command_name else ""
        with self._gateway_lock:
            if cmd in ("desktop_api", "desktop_server", "desktop_maintenance"):
                if (payload.get("session_id", self._active_session_id) != self._active_session_id or
                        payload.get("scope_id", self.agent.interaction_workspace_id()) != self.agent.interaction_workspace_id()):
                    self.emit("desktop_result", request_id, status=409,
                              data={"detail": "The workspace or conversation changed."})
                    return
            switch = cmd in ("navigate", "submit", "plan_action", "question_response") or name in (
                "project", "new", "session", "rollback",
            )
            if self._mutations and switch:
                self.emit("error", request_id, code="busy", error="Wait for the current operation to finish.")
                return
            if cmd == "navigate" and payload.get("action") == "global":
                with self._state_lock:
                    if self._busy:
                        self.emit("error", request_id, code="busy", error="Finish the active turn first.")
                        return
                    self._bind_chat(self._new_chat_id(), global_mode=True, create=True)
                self._emit_bound_state(request_id)
                return
            if (cmd == "navigate" and payload.get("action") == "delete_project" and self._listener.gateway
                    and payload.get("scope_id") == self._listener.gateway.scope_id):
                self.emit("error", request_id, code="busy", error="Stop sharing this workspace before moving it to Trash.")
                return
            if cmd == "desktop_api":
                cancellation = (payload["path"].startswith("/api/v2/agents/runs/") and payload["path"].endswith("/cancel"))
                self._run_operation(payload, self.api, mutation=payload.get("method") != "GET", cancellation=cancellation)
                return
            if cmd == "desktop_maintenance":
                self._run_operation(payload, lambda p: run_maintenance(p, self.agent.current_session, self._stopping),
                                    mutation=True)
                return
            if cmd == "desktop_server":
                status, data = self.server_control(payload)
                self.emit("desktop_result", request_id, status=status, data=data)
                return
            if cmd == "command" and name == "github" and (
                str(payload.get("args", "")).startswith("run ") or
                len(command_name) == 2 and command_name[1].startswith("run ")
            ):
                def github(_):
                    self._command(payload["name"], payload.get("args", ""), request_id)
                    return 200, {"completed": True}
                self._run_operation(payload, github, mutation=True)
                return
        super().dispatch(payload)

    def _drain_workers(self):
        self._listener.stop()
        for session in tuple(self.agent._sessions.values()):
            self.agent.cancel_turn(session.session_id, user_id=session.memory.user_id)
            coordinator = getattr(session.subagents, "coordinator", None)
            if coordinator:
                coordinator.close()
        self._writes.shutdown(wait=True, cancel_futures=True)
        self._pool.shutdown(wait=True, cancel_futures=True)
        if self._poller and self._poller is not threading.current_thread():
            self._poller.join()
        for worker in tuple(self._workers):
            if worker is not threading.current_thread():
                worker.join()
