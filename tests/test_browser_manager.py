import builtins
import http.server
import os
import re
import threading
import tempfile
import unittest
from unittest.mock import patch

from openkyrozen.tools.browser_manager import BrowserManager, validate_browser_url


class BrowserManagerTests(unittest.TestCase):
    def test_browser_url_boundary(self):
        with patch("openkyrozen.tools.browser_manager.socket.gethostbyname", return_value="93.184.216.34"):
            self.assertTrue(validate_browser_url("https://example.com")[0])
        self.assertFalse(validate_browser_url("file:///tmp/a")[0])
        with patch.dict("os.environ", {"KYROZEN_BROWSER_ALLOW_PRIVATE": ""}):
            self.assertFalse(validate_browser_url("http://127.0.0.1:8000")[0])

    def test_click_propagates_snapshot_failure_as_typed_error(self):
        from openkyrozen.tools.models import invoke_tool_result
        class Page:
            url = "https://example.com"
            def title(self):
                return "Example"
            def locator(self, _selector):
                return Locator()
        class Locator:
            def click(self, **_kwargs):
                return None
            def inner_text(self, **_kwargs):
                raise RuntimeError("snapshot failed")
        manager = BrowserManager()
        manager._sessions["session"] = (None, None, Page())
        result = invoke_tool_result(manager.click, "session|button")
        self.assertFalse(result.success)
        self.assertEqual(result.error.code, "execution_error")
        self.assertIn("snapshot failed", result.text)

    def test_missing_playwright_is_actionable(self):
        with tempfile.TemporaryDirectory() as directory:
            manager = BrowserManager(root=directory)
            real_import = builtins.__import__

            def import_without_playwright(name, *args, **kwargs):
                if name == "playwright.sync_api":
                    raise ImportError("simulated missing playwright")
                return real_import(name, *args, **kwargs)

            with patch("openkyrozen.tools.browser_manager.socket.gethostbyname", return_value="93.184.216.34"), \
                    patch("builtins.__import__", side_effect=import_without_playwright):
                result = manager.open("https://example.com")
            self.assertIn("playwright", result.lower())

    def test_missing_chromium_is_dependency_unavailable(self):
        import builtins
        from types import SimpleNamespace
        from openkyrozen.tools.models import invoke_tool_result
        with tempfile.TemporaryDirectory() as directory:
            manager = BrowserManager(root=directory)
            playwright = SimpleNamespace(stop=lambda: None, chromium=SimpleNamespace(
                launch_persistent_context=lambda **_kwargs: (_ for _ in ()).throw(
                    RuntimeError("Executable doesn't exist at /missing/chromium"))))
            real_import = builtins.__import__
            def fake_import(name, *args, **kwargs):
                if name == "playwright.sync_api":
                    return SimpleNamespace(sync_playwright=lambda: SimpleNamespace(start=lambda: playwright))
                return real_import(name, *args, **kwargs)
            with patch("openkyrozen.tools.browser_manager.socket.gethostbyname", return_value="93.184.216.34"), \
                    patch("builtins.__import__", side_effect=fake_import):
                result = invoke_tool_result(manager.open, "https://example.com")
            self.assertEqual(result.error.code, "dependency_unavailable")

    @unittest.skipUnless(
        os.environ.get("KYROZEN_BROWSER_TESTS") == "1",
        "browser integration requires `make install` (Playwright and Chromium)",
    )
    def test_real_open_snapshot_click_and_close_flow(self):
        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):  # noqa: N802 - required by BaseHTTPRequestHandler
                body = b"""<!doctype html>
<html><head><title>Browser smoke</title>
<script>
window.addEventListener('DOMContentLoaded', () => {
  const original = document.body;
  original.remove();
  window.setTimeout(() => {
    const body = document.createElement('body');
    body.innerHTML = '<button id="advance">Advance</button><p id="status">initial</p>';
    document.documentElement.append(body);
    document.getElementById('advance').addEventListener('click', () => {
      document.getElementById('status').textContent = 'updated';
    });
  }, 100);
});
</script></head><body></body></html>"""
                self.send_response(200)
                self.send_header("Content-Type", "text/html; charset=utf-8")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *_args):
                return

        httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        manager = None
        try:
            with tempfile.TemporaryDirectory() as directory, patch.dict(
                os.environ, {"KYROZEN_BROWSER_ALLOW_PRIVATE": "1"}
            ):
                manager = BrowserManager(root=directory)
                opened = manager.open(f"http://127.0.0.1:{httpd.server_port}/")
                self.assertNotIn("Error", opened)
                match = re.search(r"Browser session (browser_[0-9a-f]+) opened", opened)
                self.assertIsNotNone(match, opened)
                session_id = match.group(1)

                immediate = manager.snapshot(session_id)
                self.assertIn("initial", immediate)
                clicked = manager.click(f"{session_id}|#advance")
                self.assertIn("updated", clicked)
                closed = manager.close(session_id)
                self.assertIn("closed", closed)
        finally:
            if manager is not None:
                manager.close_all()
            httpd.shutdown()
            thread.join(timeout=5)
            httpd.server_close()


if __name__ == "__main__":
    unittest.main()
