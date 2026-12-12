import json
import os
import sys

from openkyrozen.interfaces.tui.protocol import MAX_LINE_BYTES


def main():
    # Isolate native extensions, subprocesses, and libraries that print to stdout.
    protocol = os.fdopen(os.dup(sys.stdout.fileno()), "w", encoding="utf-8")
    os.dup2(sys.stderr.fileno(), sys.stdout.fileno())
    os.environ["KYROZEN_EXECUTION_SURFACE"] = "tui"
    os.environ.setdefault("KYROZEN_TUI_CAPABILITIES", "full")
    from .backend import DesktopBackend

    backend = DesktopBackend()
    backend._output = protocol
    stream = sys.stdin.buffer
    try:
        while not backend._stopping.is_set():
            raw = stream.readline(MAX_LINE_BYTES + 1)
            if not raw:
                break
            if len(raw) > MAX_LINE_BYTES:
                while raw and not raw.endswith(b"\n"):
                    raw = stream.readline(MAX_LINE_BYTES + 1)
                backend.emit("error", code="message_too_large", error="Message exceeds the size limit.")
                continue
            request_id = None
            try:
                payload = json.loads(raw.decode("utf-8"))
                if isinstance(payload, dict) and isinstance(payload.get("request_id"), str):
                    request_id = payload["request_id"][:100]
                valid, error = backend.validate(payload)
                if error:
                    backend.emit("error", request_id, code="invalid_message", error=error)
                else:
                    backend.dispatch(valid)
            except (ValueError, RecursionError, TypeError) as exc:
                backend.emit("error", request_id, code="invalid_message", error=str(exc))
    finally:
        backend.stop()


if __name__ == "__main__":
    main()
