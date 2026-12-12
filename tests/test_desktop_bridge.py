import base64
import io
import json
import os
import tempfile
import threading
import unittest
from pathlib import Path
from unittest.mock import patch

from openkyrozen.interfaces.desktop.backend import DesktopBackend
from openkyrozen.interfaces.tui.protocol import MAX_LINE_BYTES


class DesktopBridgeTests(unittest.TestCase):
    def setUp(self):
        temporary = self.enterContext(tempfile.TemporaryDirectory())
        self.root = Path(temporary)
        self.enterContext(patch.dict(os.environ, {
            "HOME": temporary, "KYROZEN_DB_PATH": str(self.root / "state.sqlite3"),
            "KYROZEN_DISABLE_VECTOR_INDEX": "1", "KYROZEN_SERVER_ACTOR": "unrelated",
        }))
        self.backend = DesktopBackend()
        self.output = io.StringIO()
        self.backend._output = self.output
        self.addCleanup(self.backend.stop)
        self.backend.agent.configure_launch_context(global_mode=True)
        self.backend.agent.bind_interaction_scope("chat-one")
        self.backend._active_session_id = "chat-one"

    def api(self, method, path, **params):
        return self.backend.api({"method": method, "path": path, **params})

    def test_tui_protocol_and_typed_admin_validation(self):
        self.assertIsNone(self.backend.validate({"command": "submit", "text": "hello"})[1])
        for path in ("https://example.org/api/health", "//example.org", "/api/chat", "/api/foo/../health", "/mcp"):
            with self.subTest(path=path):
                self.assertIsNotNone(self.backend.validate({
                    "command": "desktop_api", "path": path, "method": "GET",
                })[1])

    def test_claims_roundtrip_with_real_rest_validation_and_actor_isolation(self):
        self.assertEqual(self.api("POST", "/api/v2/memory/claims", body={
            "claim_type": "private_fact", "speaker": "unrelated", "key": "color", "value": "blue",
        })[0], 403)
        status, _ = self.api("POST", "/api/v2/memory/claims", body={"key": "color", "value": "blue"})
        self.assertEqual(status, 200)
        status, data = self.api("GET", "/api/v2/memory/claims")
        self.assertEqual(status, 200)
        self.assertTrue(any("blue" in str(claim) for claim in data["claims"]))
        self.assertEqual(self.api("GET", "/api/v2/tasks", scope_id="wrong")[0], 409)

    def test_session_identity_and_rollback_require_reviewed_head(self):
        self.assertEqual(self.api("GET", "/api/v2/sessions/chat-other/history")[0], 403)
        self.assertEqual(self.api("POST", "/api/v2/sessions/chat-one/history/node/rollback",
                                  body={"confirm": "rollback"})[0], 400)
        self.assertEqual(self.api("GET", "/api/v2/tasks", query={"session_id": "chat-other"})[0], 403)

    def test_chunked_navigation_can_be_reconstructed(self):
        messages = [{"role": "assistant", "text": "生" * 4000} for _ in range(11)]
        self.backend.emit("navigation", "one", messages=messages)
        lines = self.output.getvalue().splitlines()
        self.assertTrue(all(len(line.encode()) < MAX_LINE_BYTES for line in lines))
        pieces = [json.loads(line) for line in lines]
        self.assertTrue(all(piece["event"] == "desktop_chunk" for piece in pieces))
        reconstructed = json.loads(b"".join(base64.b64decode(piece["base64"]) for piece in pieces))
        self.assertEqual(reconstructed["messages"], messages)

    def test_no_listener_until_explicitly_enabled(self):
        from urllib.error import HTTPError
        from urllib.request import Request, urlopen

        control = self.backend.server_control
        self.assertFalse(control({"action": "status"})[1]["running"])
        self.assertEqual(control({"action": "start", "port": 0})[0], 400)
        status, data = control({"action": "start", "port": 0, "token": "local-test-secret"})
        self.assertEqual(status, 200, data)
        url = f"http://127.0.0.1:{data['port']}/api/health"
        with self.assertRaises(HTTPError) as rejected:
            urlopen(url, timeout=5)
        self.assertEqual(rejected.exception.code, 401)
        request = Request(url, headers={"Authorization": "Bearer local-test-secret"})
        with urlopen(request, timeout=5) as response:
            self.assertIn("status", json.load(response))
        self.assertFalse(control({"action": "stop"})[1]["running"])

    def test_github_approval_can_be_answered_while_command_runs(self):
        decision = []
        prompt = threading.Event()
        finished = threading.Event()

        def run_command(backend, name, args, request_id):
            prompt.set()
            decision.append(backend._approval("github_cli", "test"))
            finished.set()

        with patch("openkyrozen.interfaces.tui.backend.Backend._command", run_command):
            self.backend.dispatch({"command": "command", "name": "/github run example",
                                   "request_id": "command"})
            self.assertTrue(prompt.wait(1))
            for _ in range(100):
                with self.backend._approval_lock:
                    ids = list(self.backend._pending_approvals)
                if ids:
                    break
                threading.Event().wait(.01)
            self.backend.dispatch({"command": "approval_response", "request_id": ids[0], "approved": False})
            self.assertTrue(finished.wait(1))
            self.assertEqual(decision, [False])
            closed = [e for e in map(json.loads, self.output.getvalue().splitlines()) if e["event"] == "approval_closed"]
            self.assertEqual([(e["request_id"], e["approved"], e["expired"]) for e in closed], [(ids[0], False, False)])

    def test_expired_approval_closes_original_request(self):
        with patch("openkyrozen.interfaces.tui.turns.APPROVAL_TIMEOUT_SECONDS", 0):
            self.assertFalse(self.backend._approval("github_cli", "test"))
        prompt, closed = map(json.loads, self.output.getvalue().splitlines())
        self.assertEqual((closed["event"], closed["request_id"], closed["expired"]),
                         ("approval_closed", prompt["request_id"], True))

    def test_schedule_ids_and_disable_are_workspace_scoped(self):
        payload = {"id": "fixed-schedule", "name": "Every day", "interval_seconds": 86400,
                   "payload": {"type": "chat", "message": "Status"}}
        status, data = self.api("POST", "/api/v2/schedules", body=payload)
        self.assertEqual(status, 200, data)
        self.assertEqual(data["schedule"]["payload"]["session_id"], "chat-one")
        project = self.root / "second"
        project.mkdir()
        self.backend.agent.configure_launch_context(project_path=project)
        self.backend.agent.bind_interaction_scope("chat-two")
        self.backend._active_session_id = "chat-two"
        self.assertEqual(self.api("GET", "/api/v2/schedules")[1]["schedules"], [])
        self.assertEqual(self.api("POST", "/api/v2/schedules", body=payload)[0], 400)
        self.assertEqual(self.api("POST", "/api/v2/schedules/fixed-schedule/disable")[0], 404)
        status, data = self.api("POST", "/api/v2/schedules", body={**payload, "id": "second-schedule"})
        self.assertEqual(status, 200, data)
        self.assertEqual(self.api("POST", "/api/v2/schedules/second-schedule/disable")[0], 200)
        self.assertFalse(self.api("GET", "/api/v2/schedules")[1]["schedules"][0]["enabled"])

    def test_admin_rejects_stale_scope_before_starting_server_or_migration(self):
        self.backend.dispatch({"command": "desktop_maintenance", "action": "migrate",
                               "scope_id": "stale", "confirmed": True, "source": str(self.root)})
        self.assertEqual(json.loads(self.output.getvalue().splitlines()[-1])["status"], 409)

    def test_desktop_turn_delivers_registered_webhook_with_redacted_reply(self):
        from unittest.mock import Mock
        status, _ = self.api("POST", "/api/webhooks/register", body={
            "url": "https://example.org/events", "events": ["chat.completed"],
        })
        self.assertEqual(status, 200)
        called = threading.Event()
        def deliver(url, **kwargs):
            self.assertEqual(kwargs["json"]["data"]["session_id"], "chat-one")
            self.assertNotIn("do-not-send", kwargs["json"]["data"]["reply_summary"])
            called.set()
            return Mock(status_code=200)
        with patch("requests.post", side_effect=deliver):
            self.backend._completed_turn("token=do-not-send")
            self.assertTrue(called.wait(2))

    def test_global_navigation_from_project_without_global_chats(self):
        project = self.root / "project"
        project.mkdir()
        self.backend.agent.configure_launch_context(project_path=project)
        self.backend.agent.bind_interaction_scope("chat-project")
        with patch("openkyrozen.workspace.graph.ProjectGraph.refresh_async", return_value=False), patch.object(self.backend, "_emit_bound_state"):
            self.backend.dispatch({"command": "navigate", "action": "global", "request_id": "global"})
        self.assertTrue(self.backend.agent.get_launch_context().is_global)
        self.assertNotEqual(self.backend.agent.current_session.session_id, "chat-project")

    def test_relaunch_binds_recorded_chat_without_creating_an_empty_conversation(self):
        rt = self.backend.agent
        self.backend._register_chat("chat-one", title="Previous")
        scope = rt.interaction_workspace_id()
        start = {"command": "start", "global": True, "resume_session_id": "chat-one", "resume_scope_id": scope}
        store = rt.memory_bank.store
        existing = {r["session_id"] for r in store.list_sessions(workspace_id=scope)}
        for _ in range(2):
            reopened = DesktopBackend()
            reopened._output = io.StringIO()
            try:
                with patch.object(reopened.agent, "_prompt_and_init_deepseek", return_value=False), \
                     patch.object(reopened.agent, "provider_is_configured", return_value=False), \
                     patch.object(reopened.agent.ProjectGraph, "refresh_async", return_value=False):
                    reopened.start(start, "start")
                self.assertEqual(reopened._active_session_id, "chat-one")
                self.assertIn('"event":"ready"', reopened._output.getvalue())
                self.assertNotIn("startup_failed", reopened._output.getvalue())
            finally:
                reopened.stop()
            self.assertEqual({r["session_id"] for r in store.list_sessions(workspace_id=scope)}, existing)
        store.append_event("tui.chat_metadata", {}, user_id="another", workspace_id=scope, session_id="chat-other")
        for request in ({**start, "resume_session_id": "chat-other"}, {**start, "resume_scope_id": "wrong"}):
            self.assertNotIn(self.backend._startup_chat_id(request), ("chat-one", "chat-other"))

    def test_learning_proposals_do_not_cross_actor_boundary(self):
        store = self.backend.agent.memory_bank.store
        private_id = store.create_proposal("skill", "A private observation",
                                           user_id="other", workspace_id=self.backend.agent.memory_bank.workspace_id)
        status, data = self.api("GET", "/api/v2/learning")
        self.assertEqual(status, 200)
        self.assertNotIn(private_id, str(data))
        self.assertEqual(self.api("GET", f"/api/v2/learning/{private_id}/evidence")[0], 404)
        self.assertNotEqual(self.api("POST", f"/api/v2/learning/{private_id}/rollback")[0], 200)

    def test_proposal_key_reuse_is_isolated_by_actor_and_memory_workspace(self):
        rt = self.backend.agent
        memory, engine = rt.memory_bank, rt.learning_engine
        text = "Use the deployment configuration from this workspace"
        for user, workspace in (("other", memory.workspace_id), (memory.user_id, "another")):
            memory.store.create_proposal("preference", text, user_id=user, workspace_id=workspace)
        result = engine.submit("preference", text, evidence_id="here")
        self.assertEqual(result["evidence_count"], 1)
        self.assertEqual([p["id"] for p in engine.status()], [result["proposal_id"]])

    def test_failed_submission_consumes_attached_files_before_ready(self):
        rt = self.backend.agent
        self.backend._staged_attachments.append({"path": "attachments/example.txt", "bytes": 4})
        self.backend._busy = True
        final_staging = []
        def status(state, *args, **kwargs):
            if not self.backend._busy:
                final_staging.append(list(self.backend._staged_attachments))
        with patch.object(rt, "llm_provider", None), patch.object(self.backend, "prompt_api_key"), \
             patch.object(self.backend, "status", side_effect=status):
            self.backend._run_submit("read the file", "one")
        self.assertEqual(final_staging, [[]])
        self.assertEqual(self.backend._attachment_prompt("unrelated"), "unrelated")

    def test_direct_and_inline_updates_leave_runtime_updater_unused(self):
        rt = self.backend.agent
        with patch.object(rt, "_self_update") as updater:
            self.backend._command("/update", "", "one")
            with patch.object(rt, "split_inline_command", return_value=("message", "/update")), \
                 patch.object(rt, "llm_provider", None), patch.object(self.backend, "prompt_api_key"):
                self.backend._run_submit("message /update", "two")
        updater.assert_not_called()
        results = [event for event in map(json.loads, self.output.getvalue().splitlines())
                   if event["event"] == "response"]
        self.assertEqual([event["request_id"] for event in results], ["one", "two"])

    def test_simultaneous_writes_are_ordered_and_read_requests_stay_live(self):
        entered, release, read_done, write_done = [threading.Event() for _ in range(4)]
        actions = []
        def operation(payload):
            key = payload["request_id"]
            actions.append(key)
            if key == "first":
                entered.set()
                release.wait(3)
            elif key == "second":
                write_done.set()
            else:
                read_done.set()
            return 200, {}
        with patch.object(self.backend, "api", side_effect=operation):
            def send(method, key):
                self.backend.dispatch({"command": "desktop_api", "method": method,
                                       "path": "/api/v2/tasks", "request_id": key})
            send("POST", "first")
            self.assertTrue(entered.wait(2))
            send("POST", "second")
            send("GET", "read")
            try:
                self.assertTrue(read_done.wait(2))
                self.assertFalse(write_done.is_set())
                self.backend.dispatch({"command": "navigate", "action": "global"})
                self.assertEqual(self.backend._active_session_id, "chat-one")
            finally:
                release.set()
            self.assertTrue(write_done.wait(2))
        self.assertEqual(actions, ["first", "read", "second"])

    def test_http_chat_is_pinned_and_limited_by_web_profile_in_its_thread(self):
        from openkyrozen.interfaces.web.service import WebService
        from concurrent.futures import ThreadPoolExecutor
        rt = self.backend.agent
        gateway = self.backend._gateway()
        original = rt.interaction_workspace_id()
        folder = self.root / "active"
        folder.mkdir()
        rt.configure_launch_context(project_path=folder)
        rt.bind_interaction_scope("other")
        def check(service, *args):
            return rt.interaction_workspace_id(), rt._surface_capability_override.get(), rt._approval_callback.get()
        with patch.dict(os.environ, {"KYROZEN_WEB_CAPABILITIES": "readonly"}), \
             patch.object(WebService, "_run_session_chat", check), ThreadPoolExecutor() as pool:
            scope, capabilities, approval = pool.submit(gateway._run_session_chat, {}, "hello").result()
            self.assertEqual(scope, original)
            self.assertEqual(capabilities, gateway._server_capabilities("web"))
            self.assertNotIn("write", capabilities)
            self.assertIsNone(approval)
            self.assertIsNone(rt._surface_capability_override.get())

    def test_network_clients_cannot_request_native_approval(self):
        import httpx
        from types import SimpleNamespace
        gateway = self.backend._gateway()
        rt = self.backend.agent
        approvals = []
        def observe(*args, approve=None, **kwargs):
            approvals.append(approve)
            return SimpleNamespace(success=False, result="declined")
        path = "/api/v2/agents/run"
        body = {"profile": "coder", "task": "test", "session_id": "chat-one", "assignment": {}}
        status, state = self.backend.server_control({"action": "start", "port": 0, "token": "temporary"})
        self.assertEqual(status, 200)
        with patch.object(rt, "execute", side_effect=observe):
            self.assertEqual(self.api("POST", path, body=body)[0], 400)
            with httpx.Client(base_url=f"http://127.0.0.1:{state['port']}", trust_env=False) as client:
                published = client.post(path, json={**body, "native_approval": True},
                                        headers={"Authorization": "Bearer temporary", "X-Native-Approval": "true"})
            self.assertEqual(published.status_code, 400)
        self.assertEqual(approvals, [self.backend._approval, None])
        self.assertIs(gateway, self.backend._listener.gateway)

    def test_project_with_same_session_id_cannot_read_legacy_global_messages(self):
        rt = self.backend.agent
        memory = rt.memory_bank
        memory.store.append_event("session.message", {"role": "user", "content": "global private message"},
                                  workspace_id=memory.workspace_id, session_id="chat-one", user_id=memory.user_id)
        self.assertIn("global private message", str(self.api("GET", "/api/v2/sessions/chat-one")[1]))
        project = self.root / "separate"
        project.mkdir()
        rt.configure_launch_context(project_path=project)
        rt.bind_interaction_scope("chat-one")
        self.assertNotIn("global private message", str(self.api("GET", "/api/v2/sessions/chat-one")[1]))

    def test_maintenance_requires_confirmation_and_real_benchmark_works(self):
        import shlex
        import sys
        from openkyrozen.interfaces.desktop.maintenance import run_maintenance

        session = self.backend.agent.current_session
        self.assertEqual(run_maintenance({"action": "migrate"}, session)[0], 400)
        cases = self.root / "cases.jsonl"
        cases.write_text(json.dumps({"id": "one", "profile": "coder", "task": "fixture"}))
        runner = self.root / "runner with spaces.py"
        runner.write_text("import json\nprint(json.dumps(dict(verified_success=True, corrections=0,"
                          "repeated_errors=0, tool_calls=0, tokens=0, latency=0)))\n")
        command = shlex.join([sys.executable, str(runner)])
        status, data = run_maintenance({"action": "benchmark", "confirmed": True, "cases": str(cases),
                                        "clean_runner": command, "evolved_runner": command}, session)
        self.assertEqual(status, 200, data)
        self.assertEqual(data["clean"]["summary"]["verified_successes"], 1)

    def test_scheduled_job_keeps_origin_after_switch(self):
        status, data = self.api("POST", "/api/v2/schedules", body={
            "name": "Run today", "run_at": "2000-01-01T00:00:00+00:00",
            "payload": {"type": "chat", "message": "Check status"},
        })
        self.assertEqual(status, 200, data)
        original = self.backend._gateway()
        project = self.root / "elsewhere"
        project.mkdir()
        self.backend.agent.configure_launch_context(project_path=project)
        self.backend.agent.bind_interaction_scope("chat-two")
        seen = []
        def chat(session, text):
            seen.append((self.backend.agent.interaction_workspace_id(), session["session_id"], text))
        with patch.object(original, "_run_session_chat", side_effect=chat):
            original.tick()
            original.tick()
        self.assertEqual(seen, [(original.scope_id, "chat-one", "Check status")])

    def test_relaunch_recovers_registered_project_schedule_without_switching_the_foreground(self):
        rt = self.backend.agent
        project = self.root / "registered"
        project.mkdir()
        rt.configure_launch_context(project_path=project)
        rt.bind_interaction_scope("chat-two")
        self.backend._active_session_id = "chat-two"
        self.backend._register_chat("chat-two")
        status, _ = self.api("POST", "/api/v2/schedules", body={
            "name": "Review", "interval_seconds": 5000, "payload": {"type": "chat", "message": "Status"},
        })
        self.assertEqual(status, 200)
        project_scope = rt.interaction_workspace_id()
        self.backend._gateways.clear()
        # Simulate a new foreground session starting in global mode.
        rt.configure_launch_context(global_mode=True)
        rt.bind_interaction_scope("chat-one")
        self.backend._active_session_id = "chat-one"
        before = rt.current_session
        self.backend._restore_scheduled_workspaces()
        self.assertIs(rt.current_session, before)
        self.assertTrue(any(g.scope_id == project_scope for g in self.backend._gateways.values()))

    def test_rest_ids_roundtrip_and_encoded_traversal_is_denied(self):
        from urllib.parse import quote
        key = "build + verify"
        status, _ = self.api("POST", "/api/v2/schedules", body={
            "id": key, "name": key, "interval_seconds": 8000, "payload": {"type": "task_worker"},
        })
        self.assertEqual(status, 200)
        self.assertEqual(self.api("POST", "/api/v2/schedules/" + quote(key, safe="") + "/disable")[0], 200)
        for bad in ("..", "%2e%2e", "%2F", "%5c", "%252f", "%00", "%GG"):
            self.assertEqual(self.api("GET", f"/api/v2/skills/{bad}")[0], 400, bad)

    def test_rollback_replaces_same_session_history_and_rejects_stale_preview(self):
        rt = self.backend.agent
        h = rt.conversation_history
        manager = rt.history_manager()
        first = manager.ensure_root(conversation=[])
        before = manager.begin_turn(conversation=[], interaction={}, tasks=[])
        h.append(h.entry("user.input", {"text": "later prompt"}))
        latest = manager.commit_turn(before, user_message="later prompt", assistant_message="answer",
                                     conversation=[], interaction={}, tasks=[], journal_head=h.head)
        rt.current_session.messages = h.display_messages()
        path = f"/api/v2/sessions/chat-one/history/{first['id']}/rollback"
        self.assertEqual(self.api("POST", path, body={"confirm": "rollback", "expected_head_id": first["id"]})[0], 409)
        self.assertEqual(self.api("POST", path, body={"confirm": "rollback", "expected_head_id": latest["id"]})[0], 200)
        navigation = next(e for e in map(json.loads, self.output.getvalue().splitlines()) if e["event"] == "navigation")
        self.assertTrue(navigation["replace_transcript"])
        self.assertEqual(navigation["messages"], [])
        self.assertEqual(rt.current_session.messages, h.display_messages())

    def test_only_one_cross_process_claim_wins_for_same_due_time(self):
        from concurrent.futures import ThreadPoolExecutor
        from contextlib import contextmanager
        from openkyrozen.persistence.store import EventStore
        from openkyrozen.persistence.models import utc_now

        first = self.backend.agent.memory_bank.store
        second = EventStore(first.path)
        self.addCleanup(second.close)
        first.upsert_schedule("repeat", "repeat", interval_seconds=3600,
                              next_run_at="2000-01-01T00:00:00+00:00", payload={"type": "chat"})
        barrier = threading.Barrier(2)

        def synchronized_connection(database):
            original = database.connection
            @contextmanager
            def connect():
                with original() as db:
                    class Wrapped:
                        def execute(self, sql, *args):
                            result = db.execute(sql, *args)
                            if not sql.startswith("SELECT * FROM scheduled_jobs"):
                                return result
                            class Rows:
                                def fetchall(self):
                                    rows = result.fetchall()
                                    barrier.wait(timeout=2)
                                    return rows
                            return Rows()
                    yield Wrapped()
            return connect

        for store in (first, second):
            self.enterContext(patch.object(store.database, "connection", synchronized_connection(store.database)))
        with ThreadPoolExecutor(2) as workers:
            result = list(workers.map(lambda s: s.claim_due_schedules(now=utc_now()), (first, second)))
        self.assertEqual(sum(len(rows) for rows in result), 1)
