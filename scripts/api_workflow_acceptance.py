#!/usr/bin/env python3
"""Exercise the HTTP API and restart recovery with an offline provider fixture.

Run with the checkout's interpreter, or run an installed candidate's interpreter
with --installed to require package imports outside the source tree.
"""
import argparse
from contextlib import closing, contextmanager
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
TOKEN = "acceptance-token"


def serve(workdir, installed):
    if not installed:
        sys.path.insert(0, str(ROOT))
    import uvicorn
    from openkyrozen.app import bootstrap
    from openkyrozen.interfaces.web.app import create_app
    from openkyrozen.providers.base import LLMProvider
    from openkyrozen.providers.config import ProviderConfig
    from openkyrozen.tools import ToolAdapters

    if installed:
        source = Path(bootstrap.__file__).resolve()
        if source.is_relative_to(ROOT) or "site-packages" not in source.parts:
            raise AssertionError(f"Expected an installed package, imported {source}")

    class Fixture(LLMProvider):
        def chat(self, messages, model=None):
            prompt = next(str(msg["content"]) for msg in reversed(messages) if msg["role"] == "user")
            reply = "bravo reply" if "BRAVO" in prompt else "alpha reply"
            return reply, {"prompt_tokens": 1, "completion_tokens": 1}

    with closing(bootstrap.build_application(surface="web", tools=ToolAdapters(workdir))) as app:
        runtime = app.runtime
        config = ProviderConfig(provider="ollama", model_main="fixture", model_simple="fixture",
                                model_complex="fixture", base_url="http://127.0.0.1:9/v1")
        runtime._provider_config = config
        runtime.llm_provider = Fixture(config)
        runtime.configure_launch_context(project_path=workdir)
        runtime.get_provider = lambda _: runtime.llm_provider
        runtime._prompt_and_init_deepseek = lambda **_: None
        runtime._SELF_LEARNING_FLAGS = dict.fromkeys(runtime._SELF_LEARNING_FLAGS, False)
        runtime._touch_detached_learning_heartbeat = lambda: None
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            (workdir.parent / "port").write_text(str(sock.getsockname()[1]))
            uvicorn.Server(uvicorn.Config(create_app(app))).run(sockets=[sock])


def request(url, path, body=None, *, token=TOKEN, expected=200):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    req = urllib.request.Request(url + path, data=json.dumps(body).encode() if body is not None else None,
                                 headers=headers)
    try:
        response = urllib.request.urlopen(req, timeout=30)
    except urllib.error.HTTPError as exc:
        response = exc
    with response:
        payload = response.read()
        assert response.status == expected, (path, response.status, payload)
        if response.headers.get_content_type() == "text/event-stream":
            return [line[6:] for line in payload.decode().splitlines() if line.startswith("data: ")]
        return json.loads(payload)


@contextmanager
def server(workdir, env, installed):
    port_file = workdir.parent / "port"
    port_file.unlink(missing_ok=True)
    cmd = [sys.executable, "-I", str(Path(__file__).resolve()), "--serve", str(workdir)]
    if installed:
        cmd.append("--installed")
    with tempfile.TemporaryFile(mode="w+") as log:
        process = subprocess.Popen(cmd, env=env, cwd=workdir, stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 60
            while process.poll() is None and time.monotonic() < deadline:
                if port_file.is_file() and (port := port_file.read_text()):
                    url = f"http://127.0.0.1:{port}"
                    try:
                        health = request(url, "/api/health")
                        assert health["status"] == "ok", health
                        break
                    except urllib.error.URLError:
                        pass
                time.sleep(0.1)
            else:
                log.seek(0)
                raise AssertionError("API startup failed:\n" + log.read())
            yield url
        finally:
            process.terminate()
            try:
                process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


def acceptance(installed):
    with tempfile.TemporaryDirectory(prefix="openkyrozen-api-") as directory:
        root = Path(directory)
        home = root / "home"
        project = root / "project"
        home.mkdir()
        project.mkdir()
        env = {key: value for key, value in os.environ.items()
               if not key.startswith("KYROZEN_") and not key.endswith("_API_KEY")}
        env.update(HOME=str(home), USERPROFILE=str(home), KYROZEN_DB_PATH=str(root / "state.sqlite3"),
                   KYROZEN_DISABLE_VECTOR_INDEX="1", KYROZEN_WORKSPACE_ROOT=str(project),
                   KYROZEN_SERVER_TOKEN=TOKEN, ANONYMIZED_TELEMETRY="False")
        with server(project, env, installed) as url:
            request(url, "/api/health", token=None, expected=401)
            request(url, "/api/health", token="wrong", expected=401)
            request(url, "/", expected=404)
            schema = request(url, "/openapi.json")
            assert "/mcp" in schema["paths"] and "/" not in schema["paths"]
            # Register for the test event only. No webhook traffic leaves the host.
            hook = {"url": "https://example.invalid/acceptance", "events": ["test"]}
            registered = request(url, "/api/webhooks/register", hook)
            assert registered["status"] == "registered", registered
            hooks = request(url, "/api/webhooks")["webhooks"]
            assert len(hooks) == 1 and hooks[0]["url"] == hook["url"], hooks
            mcp = request(url, "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "initialize",
                                        "params": {"protocolVersion": "2025-06-18"}})
            assert mcp["result"]["serverInfo"]["name"] == "openkyrozen", mcp
            alpha = request(url, "/api/chat", {"session_id": "alpha", "message": "Hello ALPHA"})
            assert alpha["reply"] == "alpha reply", alpha
            frames = request(url, "/api/chat/stream", {"session_id": "bravo", "message": "Hello BRAVO"})
            assert frames[-1] == "[DONE]", frames
            events = [json.loads(frame) for frame in frames[:-1]]
            assert events[-1]["event"] == "completion" and events[-1]["reply"] == "bravo reply", events
            assert "".join(e["chunk"] for e in events if e["event"] == "content") == "bravo reply", events

        with server(project, env, installed) as url:
            for name in ("alpha", "bravo"):
                session = request(url, "/api/v2/sessions/" + name)
                replies = [m["content"] for m in session["messages"] if m["role"] == "assistant"]
                assert replies == [name + " reply"], session

    print("API workflow acceptance passed (HTTP auth, OpenAPI, REST, SSE, webhooks, MCP, restart recovery).")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--installed", action="store_true")
    parser.add_argument("--serve", type=Path, help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.serve:
        serve(args.serve, args.installed)
    else:
        acceptance(args.installed)
