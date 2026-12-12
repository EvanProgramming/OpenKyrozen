"""Bounded adapters to OpenKyrozen's existing one-shot commands."""
from __future__ import annotations

import json
import math
import os
import signal
import subprocess
import sys
import tempfile
from pathlib import Path


def run_maintenance(payload, session, stopping=None):
    if payload.get("confirmed") is not True:
        return 400, {"detail": "Confirm this maintenance operation first."}
    action = payload.get("action")
    if action == "migrate":
        from openkyrozen.persistence.migration import migrate_v1_chroma

        source = Path(payload.get("source") or "").expanduser()
        if not source.is_absolute() or not source.is_dir():
            return 400, {"detail": "Choose an existing legacy Chroma directory."}
        return 200, migrate_v1_chroma(source, session.memory.store.path,
                                      workspace_id=session.memory.workspace_id, user_id=session.memory.user_id)
    if action == "benchmark":
        if not all(isinstance(payload.get(k), str) and payload[k].strip()
                   for k in ("cases", "clean_runner", "evolved_runner")):
            return 400, {"detail": "Select cases and provide both benchmark runners."}
        cases = Path(payload["cases"]).expanduser()
        if not cases.is_absolute() or not cases.is_file():
            return 400, {"detail": "Choose an existing JSONL cases file."}
        timeout = payload.get("timeout", 300.0)
        if type(timeout) not in (int, float) or not math.isfinite(timeout) or timeout <= 0:
            return 400, {"detail": "Timeout must be a positive number of seconds."}
        ablations = payload.get("ablation", [])
        if not isinstance(ablations, list) or not all(isinstance(a, str) and "=" in a for a in ablations):
            return 400, {"detail": "Ablations use NAME=COMMAND."}
        with tempfile.TemporaryDirectory(prefix="openkyrozen-desktop-benchmark-") as folder:
            output = Path(folder) / "report.json"
            args = [f"--cases={cases}", "--clean-runner=" + payload["clean_runner"],
                    "--evolved-runner=" + payload["evolved_runner"], f"--timeout={timeout}",
                    f"--output={output}", *["--ablation=" + a for a in ablations]]
            with tempfile.TemporaryFile() as errors, subprocess.Popen(
                [sys.executable, "-I", "-B", "-m", "openkyrozen.learning.benchmark", *args],
                cwd=session.workspace.root, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                stderr=errors, start_new_session=True,
            ) as worker:
                while worker.poll() is None:
                    if stopping is not None and stopping.is_set():
                        # The existing benchmark launches each runner in the same process group.
                        try:
                            os.killpg(worker.pid, signal.SIGKILL)
                        except ProcessLookupError:
                            pass
                        return 409, {"detail": "Benchmark cancelled on shutdown."}
                    try:
                        worker.wait(timeout=.2)
                    except subprocess.TimeoutExpired:
                        continue
                if worker.returncode:
                    errors.seek(0, os.SEEK_END)
                    errors.seek(max(0, errors.tell() - 2048))
                    return 400, {"detail": errors.read().decode(errors="replace").strip() or "Benchmark failed."}

            return 200, json.loads(output.read_text(encoding="utf-8"))
    return 400, {"detail": "Unknown maintenance operation."}
