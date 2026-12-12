"""Build and run native UI acceptance against a packaged app and a loopback model."""
from __future__ import annotations

import argparse
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import plistlib
import shutil
from socketserver import TCPServer
import sqlite3
import subprocess
import tempfile
import threading
import time
import uuid

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


class LoopbackHTTPServer(ThreadingHTTPServer):
    def server_bind(self):
        # HTTPServer normally reverse-resolves its address, which can prompt macOS for LAN access.
        TCPServer.server_bind(self)
        self.server_name, self.server_port = self.server_address[:2]


class Provider(BaseHTTPRequestHandler):
    """Serve the Ollama model directory and the OpenAI chat wire formats it uses."""

    def log_message(self, *_args):
        pass

    def json(self, body):
        encoded = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def do_GET(self):
        if self.path == "/api/tags":
            self.json({"models": [{"name": "workspace-fixture", "model": "workspace-fixture"}]})
        elif self.path == "/v1/models":
            self.json({"object": "list", "data": [{"id": "workspace-fixture", "object": "model"}]})
        else:
            self.send_error(404)

    def do_POST(self):
        payload = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        if self.path == "/api/show":
            self.json({"capabilities": ["completion", "tools"], "model_info": {}})
            return
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        messages = payload.get("messages", [])
        request_index = next((index for index, message in reversed(list(enumerate(messages)))
                              if message.get("role") == "user" and "unstage the fixture file" in str(message.get("content", "")).lower()), None)
        action = request_index is not None
        second_request = action and "after review" in str(messages[request_index].get("content", "")).lower()
        answered = action and any(message.get("role") == "tool" or "denied" in str(message.get("content", "")).lower()
                                  for message in messages[request_index + 1:])
        tool = action and not answered and any(item.get("function", {}).get("name") == "run_cmd"
                                                for item in payload.get("tools", []))
        response = "The workspace is ready for review."
        if action:
            response = ('Action: {"action":"run_cmd","args":"git reset HEAD -- sample.txt"}' if not answered else
                        "The unstaging operation finished." if second_request else "The fixture index was left alone.")
        response_id = uuid.uuid4().hex
        call = {"id": "call_" + response_id, "type": "function",
                "function": {"name": "run_cmd", "arguments": json.dumps({"command": "git reset HEAD -- sample.txt"})}}
        base = {"id": "chatcmpl-" + response_id, "created": 1, "model": "workspace-fixture"}
        finish = "tool_calls" if tool else "stop"
        with self.server.count_lock:
            if action and not answered:
                self.server.counts["approval_requests"] += 1
            if payload.get("stream"):
                self.server.counts["stream_requests"] += 1
        if not payload.get("stream"):
            message = {"role": "assistant", "content": None if tool else response}
            if tool:
                message["tool_calls"] = [call]
            self.json(dict(base, object="chat.completion", choices=[
                {"index": 0, "finish_reason": finish, "message": message}]))
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()

        def emit(delta, reason=None):
            row = dict(base, object="chat.completion.chunk",
                       choices=[{"index": 0, "delta": delta, "finish_reason": reason}])
            self.wfile.write(b"data: " + json.dumps(row).encode() + b"\n\n")
            self.wfile.flush()

        emit({"role": "assistant"})
        if tool:
            emit({"tool_calls": [dict(call, index=0)]})
        else:
            split = response.find(" ", len(response) // 2)
            emit({"content": response[:split]})
            time.sleep(0.15)
            emit({"content": response[split:]})
        emit({}, finish)
        self.wfile.write(b"data: [DONE]\n\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path)
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--accessibility", action="store_true", help="Use the authorized macOS Accessibility API directly instead of XCTest automation")
    parser.add_argument("--evidence", type=Path, default=ROOT / "build/desktop/evidence")
    opts = parser.parse_args()
    app = opts.app.resolve()
    if not opts.build_only and not (app / "Contents/MacOS/OpenKyrozenDesktop").is_file():
        parser.error(f"Packaged app is missing at {app}")
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S%fZ")
    evidence = (opts.evidence / stamp).resolve()
    evidence.mkdir(parents=True)
    with tempfile.TemporaryDirectory(prefix="kyrozen-native-ui-") as directory:
        work = Path(directory).resolve()
        test_suite = "dev.openkyrozen.tests." + str(uuid.uuid4())
        home, project = work / "home", work / "Fixture Project"
        home.mkdir()
        project.mkdir()
        subprocess.run(["git", "-C", str(project), "init", "--quiet"], check=True)
        (project / "sample.txt").write_text("Baseline\n")
        subprocess.run(["git", "-C", str(project), "add", "sample.txt"], check=True)
        subprocess.run(["git", "-C", str(project), "-c", "user.name=UI Fixture",
                        "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false",
                        "commit", "--quiet", "-m", "Fixture baseline"], check=True)
        (project / "sample.txt").write_text("A staged fixture change\n")
        subprocess.run(["git", "-C", str(project), "add", "sample.txt"], check=True)
        server = LoopbackHTTPServer(("127.0.0.1", 0), Provider)
        server.counts = {"stream_requests": 0, "approval_requests": 0}
        server.count_lock = threading.Lock()
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            endpoint = f"http://127.0.0.1:{server.server_port}"
            rejected_proxy = "http://127.0.0.1:1"
            environment = {
                "HOME": str(home), "CFFIXED_USER_HOME": str(home),
                "OPENKYROZEN_UI_TEST_DEFAULTS": test_suite,
                "KYROZEN_DB_PATH": str(home / "store.sqlite3"),
                "KYROZEN_PROVIDER": "ollama", "KYROZEN_BASE_URL": endpoint + "/v1",
                "KYROZEN_MODEL_MAIN": "workspace-fixture", "KYROZEN_MODEL_SIMPLE": "workspace-fixture",
                "KYROZEN_MODEL_COMPLEX": "workspace-fixture", "KYROZEN_API_KEY": "local-fixture",
                "KYROZEN_DISABLE_VECTOR_INDEX": "1", "KYROZEN_LEARNING_WORKER": "1",
                "KYROZEN_LEARNING_OLLAMA_BASE_URL": endpoint, "KYROZEN_DECISION_ASSIST_BACKEND": "off",
                "HTTP_PROXY": rejected_proxy, "HTTPS_PROXY": rejected_proxy, "ALL_PROXY": rejected_proxy,
                "NO_PROXY": "localhost,127.0.0.1,::1",
            }
            config = dict(app=app.as_uri(), home=home.as_uri(), project=project.as_uri(),
                          evidence=evidence.as_uri(), environment=environment, hostedRunner=os.environ.get("GITHUB_ACTIONS") == "true")
            (work / "fixture.json").write_text(json.dumps(config))
            if opts.accessibility:
                driver = work / "accessibility-acceptance"
                subprocess.run(["xcrun", "swiftc", HERE / "AccessibilityAcceptance.swift", "-o", driver], check=True)
                result = subprocess.run([driver, work / "fixture.json"]) if not opts.build_only else None
            else:
                for source in ("project.yml", "WorkspaceAcceptance.swift"):
                    shutil.copyfile(HERE / source, work / source)
                subprocess.run(["xcodegen", "generate"], cwd=work, check=True)
                result = subprocess.run([
                    "xcodebuild", "build-for-testing" if opts.build_only else "test",
                    "-project", "OpenKyrozenAcceptance.xcodeproj", "-scheme", "WorkspaceAcceptance",
                    "-destination", "platform=macOS,arch=" + os.uname().machine,
                    "-parallel-testing-enabled", "NO", "-derivedDataPath", str(work / "derived"),
                    "-resultBundlePath", str(evidence / "Acceptance.xcresult"),
                ], cwd=work)
            if result and result.returncode:
                raise SystemExit(result.returncode)
            if not opts.build_only:
                staged = subprocess.run(["git", "-C", str(project), "diff", "--cached", "--name-only"],
                                        capture_output=True, text=True, check=True).stdout
                unstaged = subprocess.run(["git", "-C", str(project), "diff", "--name-only"],
                                          capture_output=True, text=True, check=True).stdout
                if staged.strip() or unstaged.strip() != "sample.txt":
                    raise RuntimeError("The allowed tool did not leave the edited file unstaged")
                preference_file = home / "Library/Preferences" / (test_suite + ".plist")
                if preference_file.exists():
                    selected = plistlib.loads(preference_file.read_bytes()).get("lastSession", "")
                else:
                    selected = subprocess.run(
                        ["/usr/bin/defaults", "read", test_suite, "lastSession"], check=True,
                        capture_output=True, text=True,
                    ).stdout.strip()
                with sqlite3.connect((home / "store.sqlite3").as_uri() + "?mode=ro", uri=True) as database:
                    row = database.execute("SELECT 1 FROM events WHERE session_id=? AND event_type='conversation.entry' LIMIT 1", (selected,)).fetchone()
                if row is None:
                    raise RuntimeError("Restored preferences were not bound to the isolated fixture conversation")
                (evidence / "provider.json").write_text(json.dumps(server.counts, indent=2) + "\n")
                if not server.counts["stream_requests"] or server.counts["approval_requests"] < 2:
                    raise RuntimeError(f"The UI did not exercise both provider paths: {server.counts}")
        finally:
            server.shutdown()
            server.server_close()
            thread.join()
            subprocess.run(["/usr/bin/defaults", "delete", test_suite], capture_output=True)
        print(f"Native UI evidence: {evidence}")


if __name__ == "__main__":
    main()
