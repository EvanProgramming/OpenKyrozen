"""Build an ad-hoc signed, standalone OpenKyrozen.app and its distributable ZIP."""

import argparse
import hashlib
import json
import os
import platform
import plistlib
import shutil
import subprocess
import tarfile
import tempfile
import tomllib
from pathlib import Path

from lock import HERE, PYTHON_VERSION, ROOT, TARGETS

PYTHON_RELEASE = '20261211'
PYTHON_SHA256 = {
    'arm64': '3bd0bed8be496ce15ab7cd4e6d0426a43d72c238c3e101a618f078b8204ce937',
    'x86_64': 'd09ad35535460dab4e0138ff7773c6d28694efa012898b5ae82d278e9d6f157d',
}
PRODUCT = 'OpenKyrozenDesktop'


def run(*command, **kwargs):
    return subprocess.run(command, check=True, **kwargs)


def digest(path):
    with path.open('rb') as source:
        return hashlib.file_digest(source, 'sha256').hexdigest()


def interpreter(architecture, cache):
    filename = (f'cpython-{PYTHON_VERSION}+{PYTHON_RELEASE}-{TARGETS[architecture]}'
                '-apple-darwin-install_only_stripped.tar.gz')
    archive = cache / filename
    expected = PYTHON_SHA256[architecture]
    if archive.is_file() and digest(archive) == expected:
        return archive
    cache.mkdir(parents=True, exist_ok=True)
    url = f'https://github.com/astral-sh/python-build-standalone/releases/download/{PYTHON_RELEASE}/{filename}'
    with tempfile.NamedTemporaryFile(dir=cache, delete=False) as download:
        temporary = Path(download.name)
    try:
        run('/usr/bin/curl', '--fail', '--silent', '--show-error', '--location', '--retry', '2',
            '--max-time', '300', '--output', temporary, url)
        if digest(temporary) != expected:
            raise RuntimeError(f'Python checksum mismatch for {architecture}')
        temporary.replace(archive)
    finally:
        temporary.unlink(missing_ok=True)
    return archive


def prepare_runtime(contents, stage, architecture, cache, wheel):
    runtime = stage / 'python'
    with tarfile.open(interpreter(architecture, cache)) as archive:
        archive.extractall(stage, filter='data')
    python = runtime / 'bin/python3.12'
    env = {**os.environ, 'MACOSX_DEPLOYMENT_TARGET': '15.0', 'UV_LINK_MODE': 'clone'}
    base = ['uv', 'pip', 'install', '--no-config', '--python', python, '--no-deps']
    run(*base, '--python-platform', f'{TARGETS[architecture]}-apple-darwin', '--no-build',
        '--default-index', 'https://pypi.org/simple', '--require-hashes',
        '-r', HERE / f'{architecture}.txt', env=env)
    run(*base, '--no-index', wheel, env=env)
    run('uv', 'pip', 'check', '--python', python, env=env)
    site = runtime / 'lib/python3.12/site-packages'
    # The signed bundle can move after installation. Generated console scripts must
    # select their sibling interpreter even when a Finder path contains spaces.
    shim = '#!/bin/sh\n\'\'\'exec\' "$(dirname "$0")/python3.12" -B "$0" "$@"\n\' \'\'\'\n'
    for script in (runtime / 'bin').iterdir():
        if script.is_symlink() or not script.is_file():
            continue
        with script.open('rb') as source:
            first = source.readline(256)
        if first.startswith(b'#!'):
            lines = script.read_text().splitlines(keepends=True)
            if 'python' in lines[0]:
                script.write_text(shim + ''.join(lines[1:]))
            elif len(lines) > 2 and lines[1].startswith("'''exec'") and 'python' in lines[1]:
                script.write_text(shim + ''.join(lines[3:]))
    # Local wheel installation records the absolute build directory by default.
    revision = run('git', '-C', ROOT, 'rev-parse', 'HEAD', capture_output=True, text=True).stdout.strip()
    metadata = next(site.glob('openkyrozen-*.dist-info'))
    (metadata / 'direct_url.json').write_text(json.dumps({
        'url': 'https://github.com/EvanProgramming/OpenKyrozen.git',
        'vcs_info': {'vcs': 'git', 'commit_id': revision},
    }) + '\n')
    for record in site.glob('*.dist-info/uv_cache.json'):
        record.unlink()
    for directory in runtime.rglob('__pycache__'):
        shutil.rmtree(directory)
    destination = contents / 'Resources/runtime'
    runtime.rename(destination)
    return destination


def make_icon(resources, stage):
    iconset = stage / 'AppIcon.iconset'
    iconset.mkdir()
    source = ROOT / 'website/assets/favicon.svg'
    for size in (16, 32, 128, 256, 512):
        for scale in (1, 2):
            pixels = str(size * scale)
            suffix = '@2x' if scale == 2 else ''
            run('/usr/bin/sips', '-s', 'format', 'png', '-z', pixels, pixels, source,
                '--out', iconset / f'icon_{size}x{size}{suffix}.png', stdout=subprocess.DEVNULL)
    run('/usr/bin/iconutil', '-c', 'icns', iconset, '-o', resources / 'AppIcon.icns')


def sign(runtime, app):
    # Sign Mach-O extensions and helper executables individually before sealing the app.
    signatures = {bytes.fromhex(h) for h in ('feedface', 'cefaedfe', 'feedfacf', 'cffaedfe',
                                             'cafebabe', 'bebafeca', 'cafebabf', 'bfbafeca')}
    for path in runtime.rglob('*'):
        if path.is_symlink() or not path.is_file():
            continue
        with path.open('rb') as stream:
            magic = stream.read(4)
        if magic in signatures:
            run('/usr/bin/codesign', '--force', '--sign', '-', path, stderr=subprocess.PIPE)
    run('/usr/bin/codesign', '--force', '--sign', '-', app)
    run('/usr/bin/codesign', '--verify', '--deep', '--strict', app)


def build_wheel(stage):
    # setuptools uses build/ and *.egg-info inside its source tree. Isolate the
    # inputs so simultaneous Mac builds and old checkout artifacts cannot mix.
    source = stage / 'source'
    config = tomllib.loads((ROOT / 'pyproject.toml').read_text())
    settings = config['tool']['setuptools']
    inputs = ['pyproject.toml', 'LICENSE', config['project']['readme']]
    inputs.extend(module + '.py' for module in settings['py-modules'])
    inputs.extend(name.rstrip('*') for name in settings['packages']['find']['include'])
    for files in settings['data-files'].values():
        inputs.extend(files)
    listing = run('git', '-C', ROOT, 'ls-files', '-z', '--cached', '--others', '--exclude-standard',
                  '--', *inputs, capture_output=True).stdout
    for name in os.fsdecode(listing).split('\0'):
        if name and (ROOT / name).is_file():
            target = source / name
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / name, target)
    run('uv', 'build', '--no-config', '--wheel', '--out-dir', stage / 'wheels', source)
    wheel, = (stage / 'wheels').glob('*.whl')
    return wheel


def build(architecture, cache):
    if platform.system() != 'Darwin':
        raise SystemExit('The desktop package requires macOS with Xcode 26 or later.')
    out = ROOT / 'build/desktop' / architecture
    out.mkdir(parents=True, exist_ok=True)
    version = tomllib.loads((ROOT / 'pyproject.toml').read_text())['project']['version']
    swift = ['swift', 'build', '-c', 'release', '--arch', architecture, '--package-path', ROOT / 'desktop',
             '--scratch-path', out / 'swift-build']
    swift_env = {**os.environ, 'GIT_CEILING_DIRECTORIES': str(ROOT)}
    run(*swift, '--product', PRODUCT, env=swift_env)
    binaries = Path(run(*swift, '--show-bin-path', env=swift_env, capture_output=True, text=True).stdout.strip())
    with tempfile.TemporaryDirectory(dir=out, prefix='.staging-') as temp:
        stage = Path(temp)
        app = stage / 'OpenKyrozen.app'
        contents = app / 'Contents'
        (contents / 'MacOS').mkdir(parents=True)
        resources = contents / 'Resources'
        resources.mkdir()
        shutil.copy2(binaries / PRODUCT, contents / 'MacOS' / PRODUCT)
        info = plistlib.loads((HERE / 'Info.plist').read_bytes())
        info.update(CFBundleShortVersionString=version, CFBundleVersion=version)
        (contents / 'Info.plist').write_bytes(plistlib.dumps(info))
        make_icon(resources, stage)
        wheel = build_wheel(stage)
        runtime = prepare_runtime(contents, stage, architecture, cache, wheel)
        sign(runtime, app)
        archive = stage / f'OpenKyrozen-{version}-{architecture}.zip'
        run('/usr/bin/ditto', '-c', '-k', '--norsrc', '--keepParent', app, archive)
        checksum = f'{digest(archive)}  {archive.name}\n'
        archive.replace(out / archive.name)
        (out / (archive.name + '.sha256')).write_text(checksum)
        old_app = out / app.name
        if old_app.exists():
            old_app.rename(stage / 'previous.app')
        app.rename(old_app)
        print(out / archive.name)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--arch', choices=TARGETS, default=platform.machine())
    parser.add_argument('--cache', type=Path,
                        default=Path.home() / 'Library/Caches/OpenKyrozen/packaging')
    args = parser.parse_args()
    build(args.arch, args.cache.resolve())
