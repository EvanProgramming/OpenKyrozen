"""Desktop tools use the same catalog and authorizer as an interactive terminal."""
import os
from pathlib import Path
import re
import tempfile
import unittest
from unittest.mock import patch


class DesktopInventoryTests(unittest.TestCase):
    def test_packaged_agent_exposes_every_documented_tool(self):
        from openkyrozen.interfaces.desktop.backend import DesktopBackend
        with tempfile.TemporaryDirectory() as home, patch.dict(os.environ, {
            "HOME": home, "KYROZEN_DB_PATH": str(Path(home) / "store.sqlite3"),
            "KYROZEN_DISABLE_VECTOR_INDEX": "1",
        }):
            import io
            backend = DesktopBackend()
            backend._output = io.StringIO()
            try:
                inventory = (Path(__file__).resolve().parents[1] / "docs/tool-inventory.md").read_text()
                tools = set(re.findall(r"^\| `([a-z][a-z0-9_]+)` \|", inventory, re.MULTILINE))
                self.assertEqual(set(backend.agent.AVAILABLE_TOOLS), tools)
            finally:
                backend.stop()
