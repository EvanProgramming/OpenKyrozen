#!/usr/bin/env python3
"""Exercise a rebuilt Bubble Tea binary against the real backend in a PTY.

Only provider responses are deterministic. Onboarding, JSONL, sessions, tool
approvals, Git effects and terminal resize handling use production code.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import select
import signal
import struct
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]


def read_events(path):
    try:
        contents = path.read_bytes()
    except FileNotFoundError:
        return []
    # The last bytes can be written concurrently. A newline commits the record.
    return [json.loads(line) for line in contents.split(b"\n")[:-1] if line.strip()]


def backend_fixture():
    sys.path.insert(0, str(ROOT))
    from openkyrozen.app.bootstrap import build_application
    from openkyrozen.interfaces.tui.backend import Backend
    from openkyrozen.providers import LLMProvider, ProviderConfig

    class Provider(LLMProvider):
        def chat(self, messages, model=None):
            from scripts.subagent_workflow_acceptance import assignment
            delegated_task = next((str(item.get('content', '')) for item in messages
                if 'sub-agent.' in str(item.get('content', '')).lower()), None)
            if delegated_task is not None:
                task_message = next((str(item.get('content', '')) for item in messages
                    if item.get('role') == 'user' and '"objective"' in str(item.get('content', ''))
                    and '"scope"' in str(item.get('content', ''))), delegated_task)
                if 'wait-for-cancellation' in task_message:
                    time.sleep(8)
                value, _ = json.JSONDecoder().raw_decode(task_message[task_message.find('{'):])
                review = 'Independently verify' in task_message
                brief = value['assignment'] if review else value
                path = brief['scope'][0]
                inspected = any(f"read_file('{path}')" in str(item.get('content', ''))
                                and ' returned:' in str(item.get('content', '')) for item in messages)
                if not inspected:
                    text = 'Action: ' + json.dumps({'action': 'read_file', 'args': path})
                elif review:
                    text = json.dumps({'verdict': 'verified', 'summary': 'Implementation independently inspected',
                        'findings': [], 'evidence': ['Actual read_file receipt and invariant inspection']})
                else:
                    text = json.dumps({'status': 'completed', 'summary': 'Function preserves its invariant',
                        'findings': ['Implementation matches specification'],
                        'evidence': ['Actual read_file receipt and invariant inspection'], 'artifacts': [],
                        'checks': ['Inspected actual implementation'], 'uncertainties': [], 'suggested_followups': []})
                return text, None
            latest = next(item['content'] for item in reversed(messages) if item['role'] == 'user')
            if messages[0]['content'].startswith('Synthesize'):
                text = 'Both delegated investigations have independent verification.'
            elif 'The tools returned:' in latest:
                text = 'Approval workflow finished.'
            elif 'delegate audit' in latest or 'cancel audit' in latest:
                assignments = [assignment('tracked.txt'), assignment('second.txt')]
                if 'cancel audit' in latest:
                    assignments = [{**assignment('tracked.txt'), 'objective': 'wait-for-cancellation'}]
                text = 'Action: ' + json.dumps({'action': 'spawn_agents', 'args': json.dumps({'assignments': assignments})})
            elif 'approval request' in latest:
                text = 'Action: {"action":"git_reset","args":"--hard HEAD"}'
            elif 'long transcript fixture' in latest:
                # Distinct endpoints survive a terminal renderer that writes
                # only differing cells when scrollback lines share a prefix.
                text = '\n\n'.join(['松竹梅冬青', *(f'History marker {i:03}' for i in range(1, 79)), '江海河溪流'])
            elif 'hold for follow-ups' in latest:
                release = Path(os.environ['KYROZEN_TUI_ACCEPTANCE_EVENTS']).with_suffix('.release')
                deadline = time.monotonic() + 20
                while not release.exists() and time.monotonic() < deadline:
                    time.sleep(0.05)
                text = 'Completed held turn.'
            else:
                text = 'Fixture reply: ' + latest
            return text, None

    application = build_application(surface='tui')
    runtime = application.runtime
    config = ProviderConfig(provider='deepseek', api_key='fixture-only')
    runtime.detect_provider = lambda: config
    runtime.get_fallback_provider = lambda _config: Provider(_config)
    runtime.get_provider = lambda _config: Provider(_config)
    runtime._classify_complexity = lambda _text: 'simple'
    runtime._ensure_detached_learning_worker = lambda: True
    runtime._touch_detached_learning_heartbeat = lambda: None
    runtime.dispatch_learning_cycle = lambda **kwargs: []
    runtime._available_update = lambda: '2.0.5'
    from openkyrozen.updates.models import UpdateResult
    runtime._self_update = lambda: UpdateResult('success', 'Updated OpenKyrozen from source revision fixture: done', restart_ready=True)
    backend = Backend(application)
    original_emit = backend.emit
    log = Path(os.environ['KYROZEN_TUI_ACCEPTANCE_EVENTS'])
    lock = __import__('threading').Lock()

    def record(item):
        with lock, log.open('a') as stream:
            stream.write(json.dumps(item) + '\n')

    def emit(event, request_id=None, **payload):
        record({'event': event, 'request_id': request_id, **payload})
        original_emit(event, request_id, **payload)

    backend.emit = emit
    try:
        for raw in sys.stdin.buffer:
            payload, error = backend.validate(json.loads(raw))
            if error:
                raise AssertionError(error)
            record({'input': payload})
            try:
                backend.dispatch(payload)
            except Exception:
                import traceback
                record({"fixture_error": traceback.format_exc()})
                raise
            if backend._stopping.is_set():
                break
    finally:
        backend.stop()
        application.close()


def acceptance(binary: Path):
    import fcntl
    import pty
    import termios

    with tempfile.TemporaryDirectory(prefix='openkyrozen-tui-acceptance-') as directory:
        root = Path(directory)
        project, home = root / 'project', root / 'home'
        project.mkdir()
        home.mkdir()
        tracked = project / 'tracked.txt'
        tracked.write_text('committed\n')
        (project / 'second.txt').write_text('independent subsystem\n')
        for args in (['init', '-q'], ['add', 'tracked.txt'],
                     ['-c', 'user.name=Acceptance', '-c', 'user.email=fixture@example.invalid',
                      '-c', 'commit.gpgsign=false', 'commit', '-qm', 'fixture']):
            subprocess.run(['git', '-C', str(project), *args], check=True, capture_output=True)
        events_file = root / 'events.jsonl'
        command = root / 'backend'
        command.write_text('#!/bin/sh\nexec ' + __import__('shlex').quote(sys.executable) + ' ' +
                           __import__('shlex').quote(str(Path(__file__).resolve())) + ' --backend\n')
        command.chmod(0o700)
        env = os.environ.copy()
        env.update(HOME=str(home), KYROZEN_DB_PATH=str(root / 'state.sqlite3'),
                   KYROZEN_DISABLE_VECTOR_INDEX='1', KYROZEN_REDUCED_MOTION='1',
                   KYROZEN_TUI_CAPABILITIES='full', KYROZEN_APPROVAL_MODE='dangerous',
                   KYROZEN_BACKEND_COMMAND=str(command), KYROZEN_TUI_ACCEPTANCE_EVENTS=str(events_file),
                   TERM='xterm-256color')
        master, slave = pty.openpty()
        initial_terminal_state = termios.tcgetattr(slave)
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 35, 120, 0, 0))
        process = subprocess.Popen([str(binary), 'onboarding', '--project', str(project)],
                                   stdin=slave, stdout=slave, stderr=slave, env=env, cwd=ROOT,
                                   start_new_session=True)
        terminal = bytearray()

        def drain(timeout=0.1):
            if select.select([master], [], [], timeout)[0]:
                try:
                    data = os.read(master, 65536)
                except OSError:
                    return
                terminal.extend(data)
                if b'\x1b[6n' in data:
                    os.write(master, b'\x1b[1;1R')
                if b'\x1b]10;?' in data:
                    os.write(master, b'\x1b]10;rgb:ffff/ffff/ffff\x1b\\')
                if b'\x1b]11;?' in data:
                    os.write(master, b'\x1b]11;rgb:0000/0000/0000\x1b\\')

        def events():
            return read_events(events_file)

        def wait(predicate, label, timeout=30):
            deadline = time.monotonic() + timeout
            while time.monotonic() < deadline:
                drain()
                if predicate(events()):
                    # Let Bubble Tea consume the event before the next key.
                    until = time.monotonic() + 0.3
                    while time.monotonic() < until:
                        drain()
                    print("PASS: " + label, flush=True)
                    return
                if process.poll() is not None:
                    break
            raise AssertionError(label + '\n' + terminal.decode(errors='replace')[-3000:] + '\n' + str(events()[-5:]))

        def send(data):
            os.write(master, data)

        def prompt(kind):
            return lambda rows: any(r.get('event') == 'prompt' and r.get('kind') == kind for r in rows)

        def response_count(rows):
            return sum(r.get('event') == 'response' for r in rows)

        def submit(text):
            rows = events()
            count = response_count(rows)
            ready_count = sum(r.get('event') == 'status' and r.get('state') == 'ready' for r in rows)
            send(text.encode() + b'\r')
            wait(lambda rows: response_count(rows) > count, 'chat response')
            if not text.startswith('/'):
                wait(lambda rows: sum(r.get('event') == 'status' and r.get('state') == 'ready'
                                      for r in rows) > ready_count, 'turn completion')

        def exercise_terminal_input():
            assert not termios.tcgetattr(slave)[3] & (termios.ECHO | termios.ICANON)
            ready_count = sum(r.get('event') == 'status' and r.get('state') == 'ready' for r in events())
            draft = 'draft 你好 [<65;60;20M'
            send(b'draft ')
            # Split both the escape introducer and its coordinates across PTY
            # reads, with gaps longer than Bubble Tea's default escape timeout.
            send(b'\x1b')
            time.sleep(0.18)
            send(b'[<65;')
            time.sleep(0.45)
            send(b'60;20M')
            send(b'\x1b[<64;60;20M\x1b[<65;60;20M' * 32)
            send(b'\x1b[200~')
            for fragment in ('你'.encode()[:1], '你'.encode()[1:], '好 [<65;60;20M'.encode()):
                send(fragment)
                time.sleep(0.18)
            send(b'\x1b[201~\r')
            wait(lambda rows: any(r.get('input', {}).get('command') == 'submit' for r in rows),
                 'PTY input received by backend')
            received = next(r['input']['text'] for r in events() if r.get('input', {}).get('command') == 'submit')
            assert received == draft, f'expected {draft!r}, backend received {received!r}'
            wait(lambda rows: sum(r.get('event') == 'status' and r.get('state') == 'ready'
                                  for r in rows) > ready_count, 'fragmented mouse and literal UTF-8 paste preserve draft')

        def rendered_since(mark, text):
            data = re.sub(rb'\x1b\[[0-?]*[ -/]*[@-~]', b'', terminal[mark:])
            return text.encode() in data

        def exercise_history_and_queue():
            submit('long transcript fixture')
            mark = len(terminal)
            send(b'\x1b')
            time.sleep(0.18)
            send(b'[<64;60;20M' + b'\x1b[<64;60;20M' * 79)
            wait(lambda _: rendered_since(mark, '松竹梅冬青') and rendered_since(mark, 'Latest'),
                 'fragmented wheel burst scrolls to earlier history')
            mark = len(terminal)
            send(b'\x1b[F')
            wait(lambda _: rendered_since(mark, '江海河溪流'), 'End returns to latest reply')

            mark = len(terminal)
            send(b'\x10')  # Ctrl+P
            wait(lambda _: rendered_since(mark, 'Commands'), 'command palette')
            send(b'usage\r')
            wait(lambda _: rendered_since(mark, 'Session usage'), 'filtered command selection')
            mark = len(terminal)
            send(b'\x1b')
            wait(lambda _: rendered_since(mark, '江海河溪流'), 'standalone Escape returns to conversation')

            ready_count = sum(r.get('event') == 'status' and r.get('state') == 'ready' for r in events())
            send(b'hold for follow-ups\r')
            wait(lambda rows: any(r.get('input', {}).get('text') == 'hold for follow-ups' for r in rows),
                 'held fixture turn')
            mark = len(terminal)
            send(b'first follow-up\rsecond follow-up\r/queue\r')
            wait(lambda _: all(rendered_since(mark, label) for label in
                               ('Queued follow-ups', 'first follow-up', 'second follow-up')),
                 'queue lists both follow-ups during active turn')
            assert not any(r.get('input', {}).get('text') in ('first follow-up', 'second follow-up') for r in events())
            send(b'\x1b')
            events_file.with_suffix('.release').touch()
            wait(lambda rows: sum(r.get('event') == 'status' and r.get('state') == 'ready'
                                  for r in rows) >= ready_count + 3, 'queued turns complete')
            submissions = [r['input']['text'] for r in events() if r.get('input', {}).get('command') == 'submit']
            assert submissions[-3:] == ['hold for follow-ups', 'first follow-up', 'second follow-up'], submissions[-3:]

        try:
            wait(prompt('provider'), 'provider selection')
            send(b'\r')
            wait(prompt('model'), 'model selection')
            send(b'\r')
            wait(prompt('permissions'), 'permission selection')
            send(b'\r')
            wait(lambda rows: any(r.get('event') == 'onboarding_complete' for r in rows), 'setup completed')
            wait(lambda rows: any(r.get('event') == 'update_available' for r in rows), 'startup update notice')
            exercise_terminal_input()
            submit('first conversation')
            first_session = next(r['session_id'] for r in events() if r.get('event') == 'ready' and r.get('session_id'))
            ready_count = sum(r.get('event') == 'ready' for r in events())
            send(b'\x0e')  # Ctrl+N creates a chat through the UI.
            wait(lambda rows: sum(r.get('event') == 'ready' for r in rows) > ready_count, 'new chat')
            submit('second conversation')
            send(b'\x02')  # Ctrl+B focuses navigation.
            drain(0.3)
            send(b'\x1b[B\r')  # Select the older chat.
            wait(lambda rows: any(r.get('input', {}).get('command') == 'navigate' and
                                 r['input'].get('session_id') == first_session for r in rows), 'chat switching')
            exercise_history_and_queue()
            submit('/mode agent')
            submit('/permissions full')
            if not any(r.get('event') == 'interaction' and
                       r.get('interaction', {}).get('permission_mode') == 'full' for r in events()):
                raise AssertionError('full permission mode was not confirmed by backend state')
            tracked.write_text('uncommitted\n')
            prompt_count = sum(r.get('event') == 'prompt' and r.get('kind') == 'approval' for r in events())
            submit('approval request')
            assert sum(r.get('event') == 'prompt' and r.get('kind') == 'approval' for r in events()) == prompt_count
            assert tracked.read_text() == 'committed\n'
            submit('/permissions ask')
            for decision in (False, True):
                tracked.write_text('uncommitted\n')
                prompt_count = sum(r.get('event') == 'prompt' and r.get('kind') == 'approval' for r in events())
                count = response_count(events())
                send(b'approval request\r')
                wait(lambda rows: sum(r.get('event') == 'prompt' and r.get('kind') == 'approval' for r in rows) > prompt_count,
                     'approval prompt')
                send(b'y' if decision else b'n')
                wait(lambda rows: response_count(rows) > count, 'approval result')
                expected = 'committed\n' if decision else 'uncommitted\n'
                actual = tracked.read_text()
                assert actual == expected, f"approval decision={decision}, expected={expected!r}, actual={actual!r}, recent_events={events()[-12:]}"
            submit('delegate audit')
            wait(lambda rows: sum(r.get('event') == 'subagent' and r.get('agent', {}).get('status') == 'succeeded' for r in rows) >= 2,
                 'live delegated worker and review updates')
            send(b'\x05')  # Ctrl+E opens Agents, including while a turn is busy.
            wait(prompt('agents'), 'agent inspection')
            send(b'\r')
            wait(lambda rows: any(r.get('event') == 'agent_detail' for r in rows), 'structured results and receipts')
            send(b'\x1b[6~')
            drain(0.3)
            send(b'q')
            drain(0.5)
            rows = events()
            count = response_count(rows)
            ready_count = sum(r.get('event') == 'status' and r.get('state') == 'ready' for r in rows)
            send(b'cancel audit\r')
            wait(lambda rows: any(r.get('event') == 'subagent' and r.get('agent', {}).get('status') == 'running'
                                 and r.get('agent', {}).get('assignment', {}).get('objective') == 'wait-for-cancellation' for r in rows), 'cancellable running agent')
            send(b'\x05')
            wait(lambda rows: rows[-1].get('event') == 'prompt' and rows[-1].get('kind') == 'agents', 'busy-turn agent inspector')
            send(b'\x1b[C\x1b[Cc')  # Select the third worker and cancel it.
            wait(lambda rows: any(r.get('event') == 'subagent' and r.get('agent', {}).get('status') == 'cancelled' for r in rows), 'agent cancellation')
            send(b'q')
            wait(lambda rows: response_count(rows) > count, 'cancelled work retained in final report')
            wait(lambda rows: sum(r.get('event') == 'status' and r.get('state') == 'ready'
                                  for r in rows) > ready_count, 'cancelled turn completion')
            for width, height in ((60, 20), (160, 45), (80, 24)):
                previous = len(terminal)
                fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack('HHHH', height, width, 0, 0))
                os.kill(process.pid, signal.SIGWINCH)
                wait(lambda rows: len(terminal) > previous, f'resize {width}x{height}')
            plain = re.sub(rb'\x1b\[[0-?]*[ -/]*[@-~]', b'', terminal).decode(errors='replace')
            assert 'approval required' in plain.lower() and 'Choose a provider' in plain
            assert 'first conversation' in plain and 'second conversation' in plain
            assert 'Update available' in plain and '/update' in plain
            send(b'\x1b')  # Dismiss the expected error/agent dialog before the next command.
            drain(0.3)
            send(b'/update\r')
            wait(lambda rows: any(r.get('event') == 'restart' for r in rows), 'update command requests restart')
            process.wait(timeout=10)
            assert process.returncode == 75
            restored = termios.tcgetattr(slave)
            # macOS marks any pending input for reprocessing when canonical
            # mode is restored. PENDIN is a transient kernel status bit.
            for attributes in (restored, initial_terminal_state):
                attributes[3] &= ~getattr(termios, 'PENDIN', 0)
            assert restored == initial_terminal_state, 'TTY attributes changed after exit'
            while select.select([master], [], [], 0)[0]:
                drain(0)
            for mode in (1049, 2004, 1002, 1006):
                switches = [state for params, state in re.findall(rb'\x1b\[\?([0-9;]+)([hl])', terminal)
                            if str(mode).encode() in params.split(b';')]
                assert b'h' in switches and switches[-1] == b'l', f'terminal mode {mode} leaked: {switches}'
            assert 'Agents' in plain and 'reviewer' in plain.lower()
            print('TUI acceptance passed: onboarding, fragmented mouse and paste, history, queued follow-ups, '
                  'commands, sessions, approvals, agents, updates, resize, and terminal restoration.')
        finally:
            if process.poll() is None:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait()
            os.close(master)
            os.close(slave)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', nargs='?', type=Path)
    parser.add_argument('--backend', action='store_true', help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.backend:
        backend_fixture()
    elif args.binary:
        acceptance(args.binary.resolve())
    else:
        parser.error('provide the rebuilt TUI binary')
