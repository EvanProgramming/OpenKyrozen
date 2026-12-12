"""Verify a relocated, zipped desktop distribution in an isolated user environment."""

import argparse
import json
import plistlib
import subprocess
import tempfile
from pathlib import Path


IMPORT_CHECK = """
import importlib, importlib.metadata, json, platform, sys
from pathlib import Path
from chromadb import EphemeralClient
from playwright.sync_api import sync_playwright
for name in ('chromadb', 'onnxruntime', 'graphify', 'openai', 'anthropic', 'boto3',
             'azure.identity', 'google.genai', 'perplexity', 'fastapi', 'uvicorn', 'httpx'):
    importlib.import_module(name)
assert (Path(sys.prefix) / 'share/openkyrozen/agent.yaml').is_file()
assert all(Path(p).is_relative_to(sys.prefix) for p in sys.path), sys.path
collection = EphemeralClient().create_collection('desktop-smoke', embedding_function=None)
collection.add(ids=['test'], embeddings=[[1.0, 0.0]])
assert collection.query(query_embeddings=[[1.0, 0.0]], n_results=1)['ids'] == [['test']]
with sync_playwright() as driver:
    assert driver.chromium.name == 'chromium'
print(json.dumps([platform.machine(), importlib.metadata.version('openkyrozen')]))
"""


BROWSER_CHECK = '''
from playwright.sync_api import sync_playwright
with sync_playwright() as driver:
    browser = driver.chromium.launch()
    try:
        page = browser.new_page()
        page.set_content('<title>OpenKyrozen desktop</title>')
        assert page.title() == 'OpenKyrozen desktop'
    finally:
        browser.close()
'''


def verify(archive, architecture, browser=False):
    with tempfile.TemporaryDirectory(prefix='OpenKyrozen package smoke ') as folder:
        dest = Path(folder)
        subprocess.run(['/usr/bin/ditto', '-x', '-k', archive, dest], check=True)
        app = dest / 'OpenKyrozen.app'
        contents = app / 'Contents'
        with (contents / 'Info.plist').open('rb') as stream:
            info = plistlib.load(stream)
        subprocess.run(['/usr/bin/codesign', '--verify', '--deep', '--strict', app], check=True)
        subprocess.run(['/usr/bin/lipo', contents / 'MacOS' / info['CFBundleExecutable'],
                        '-verify_arch', architecture], check=True)
        home = dest / 'Empty Home'
        home.mkdir()
        env = {'HOME': str(home), 'PATH': '/usr/bin:/bin', 'LANG': 'en_US.UTF-8',
               'TMPDIR': tempfile.gettempdir(), 'KYROZEN_DISABLE_VECTOR_INDEX': '1',
               'PYTHONDONTWRITEBYTECODE': '1', 'HF_HUB_OFFLINE': '1',
               'ANONYMIZED_TELEMETRY': 'False'}
        python = contents / 'Resources/runtime/bin/python3.12'
        def run(args, timeout=90, **kwargs):
            return subprocess.run([python, '-I', '-B', *args], cwd=home, env=env, text=True,
                                  capture_output=True, timeout=timeout, **kwargs)
        probe = run(['-c', IMPORT_CHECK], timeout=180)
        if probe.returncode or json.loads(probe.stdout) != [architecture, info['CFBundleShortVersionString']]:
            raise RuntimeError(f'Bundled dependencies or version check failed (exit {probe.returncode}): {probe.stderr} {probe.stdout}')
        if browser:
            install = run(['-m', 'playwright', 'install', '--only-shell', 'chromium'], timeout=300)
            if install.returncode:
                raise RuntimeError(f'Browser provisioning failed: {install.stderr} {install.stdout}')
            page = run(['-c', BROWSER_CHECK])
            if page.returncode:
                raise RuntimeError(f'Installed browser failed: {page.stderr}')
            print(f'{architecture}: installed the matching Chromium and rendered a local page.')
        commands = ({'command': 'start', 'request_id': 'smoke'}, {'command': 'shutdown'})
        bridge = run(['-m', 'openkyrozen.interfaces.desktop'],
                     input=''.join(json.dumps(command) + '\n' for command in commands))
        events = [json.loads(line) for line in bridge.stdout.splitlines()]
        if bridge.returncode or not {'ready', 'exit'} <= {e.get('event') for e in events}:
            raise RuntimeError(f'Desktop bridge failed: {bridge.stderr} {events}')
        subprocess.run(['/usr/bin/codesign', '--verify', '--deep', '--strict', app], check=True)
        print(f'{architecture}: relocated ZIP, signatures, packaged dependencies, browser driver and desktop bridge passed.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    parser.add_argument('architecture', choices=['arm64', 'x86_64'])
    parser.add_argument('--browser', action='store_true', help='Provision the matching Chromium in the empty home and render a local page.')
    options = parser.parse_args()
    verify(options.archive.resolve(), options.architecture, options.browser)
