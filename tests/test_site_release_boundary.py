"""Staged download commands must match the version shipped by the installers."""
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('release_site', ROOT / 'website/build_site.py')
site = importlib.util.module_from_spec(spec)
spec.loader.exec_module(site)


class SiteReleaseBoundaryTests(unittest.TestCase):
    def test_rendered_downloads_use_published_stable_release(self):
        for lang in ('en', 'zh-cn'):
            for slug in ('home', 'install'):
                with self.subTest(lang=lang, slug=slug):
                    rendered = site.document(lang, slug, site.PAGES[lang][slug])
                    self.assertIn('/v3.0.0/install.', rendered)
                    self.assertNotIn('/v2.0.8/', rendered)
                    self.assertNotIn('openkyrozen-2.0.8-py3', rendered)

    def test_platform_switcher_preserves_published_download(self):
        script = (ROOT/'website/assets/install-platform.js').read_text()
        self.assertIn('/v3.0.0/install.sh', script)
        self.assertIn('/v3.0.0/install.ps1', script)
        self.assertNotIn('/v2.0.8/', script)

    def test_install_page_has_versioned_wheel_in_both_languages(self):
        for lang in ('en', 'zh-cn'):
            rendered = site.document(lang,'install',site.PAGES[lang]['install'])
            self.assertIn("/v3.0.0/openkyrozen-3.0.0-py3-none-any.whl", rendered)

    def test_readme_downloads_also_use_the_published_release(self):
        for readme in ROOT.glob('README*.md'):
            text=readme.read_text()
            with self.subTest(readme=readme.name):
                self.assertTrue('/v3.0.0/install.' in text)
                self.assertFalse('/v2.0.8/' in text)
