#!/usr/bin/env python3
"""Exercise local CA installation and client TLS configuration in isolated homes."""
import importlib.util
import json
import os
from pathlib import Path
import ssl
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("setup_client", Path(__file__).with_name("setup-client.py"))
setup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(setup)


class ClientSetupTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.fixture = tempfile.TemporaryDirectory(prefix="lemongate-client-certs-")
        cls.roots = []
        for index in range(3):
            cert = Path(cls.fixture.name) / f"ca{index}.crt"
            subprocess.run([
                "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                "-keyout", str(cert.with_suffix(".key")), "-out", str(cert),
                "-days", "1", "-subj", f"/CN=LemonGate fixture {index}",
                "-addext", "basicConstraints=critical,CA:" + ("FALSE" if index == 2 else "TRUE"),
            ], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            cls.roots.append(cert)

    @classmethod
    def tearDownClass(cls):
        cls.fixture.cleanup()

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="lemongate-client-home-")
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name)

    def install(self, client="pi", index=0, source=None):
        return setup.install(self.home, client, source if source is not None else self.roots[index])

    def test_multiple_roots_and_repeat_runs_preserve_user_files(self):
        profile = self.home / ".profile"
        profile.write_text("# user settings\nexport KEEP_ME=yes\n")
        profile.chmod(0o640)
        self.install()
        _, bundle, _ = self.install(index=1)
        self.assertEqual(bundle.read_bytes().count(b"BEGIN CERTIFICATE"), 2)
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        context.load_verify_locations(cafile=str(bundle))
        self.assertEqual(len(context.get_ca_certs()), 2)
        before = {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in (bundle, profile, self.home / ".bashrc")}
        _, _, changed = self.install(index=1)
        self.assertEqual(changed, [])
        self.assertEqual(before, {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in before})
        self.assertEqual(profile.stat().st_mode & 0o777, 0o640)
        self.assertEqual(profile.read_text().count(setup.BEGIN), 1)
        self.assertIn("export KEEP_ME=yes", profile.read_text())
        self.assertEqual(profile.with_name(".profile.lemongate-backup").read_text(), "# user settings\nexport KEEP_ME=yes\n")
        result = subprocess.run(["bash", "-c", '. "$HOME/.profile"; printf %s "$NODE_EXTRA_CA_CERTS"'], env={**os.environ, "HOME": str(self.home)}, text=True, capture_output=True, check=True)
        self.assertEqual(result.stdout, str(bundle))

    def test_same_filename_never_overwrites_a_different_ca(self):
        sources = []
        for index in range(2):
            path = self.home / f"download{index}" / "lemongate.crt"
            path.parent.mkdir()
            path.write_bytes(self.roots[index].read_bytes())
            sources.append(path)
        first, _, _ = self.install(source=sources[0])
        second, bundle, _ = self.install(source=sources[1])
        self.assertNotEqual(first, second)
        self.assertEqual(first.read_bytes(), self.roots[0].read_bytes())
        self.assertEqual(second.read_bytes(), self.roots[1].read_bytes())
        again, _, changed = self.install(source=sources[1])
        self.assertEqual(again, second)
        self.assertEqual(changed, [])
        self.assertEqual(bundle.read_bytes().count(b"BEGIN CERTIFICATE"), 2)

    def test_already_installed_certificate_is_reused_without_copying(self):
        existing = self.home / ".config/certs/existing.pem"
        existing.parent.mkdir(parents=True)
        existing.write_bytes(self.roots[0].read_bytes())
        stamp = existing.stat().st_mtime_ns
        root, bundle, changed = self.install(source=existing)
        self.assertEqual(root, existing)
        self.assertNotIn(existing, changed)
        self.assertEqual(existing.stat().st_mtime_ns, stamp)
        self.assertEqual(set(existing.parent.glob("*.pem")), {bundle, existing})
        self.assertEqual(bundle.read_bytes(), existing.read_bytes())

    def test_paperclip_keeps_existing_settings_and_upserts_once(self):
        file = self.home / "paperclip.env"
        file.write_text("PAPERCLIP_EXISTING_SETTING=keep\n")
        self.install("paperclip")
        self.install("paperclip", 1)
        self.assertEqual(file.read_text().count("NODE_EXTRA_CA_CERTS="), 1)
        self.assertIn("PAPERCLIP_EXISTING_SETTING=keep", file.read_text())
        result = subprocess.run(["bash", "-c", 'set -a; . "$HOME/paperclip.env"; set +a; printf %s "$NODE_EXTRA_CA_CERTS"'], env={**os.environ, "HOME": str(self.home)}, text=True, capture_output=True, check=True)
        self.assertEqual(result.stdout, str(self.home / ".config/certs/ca-bundle.pem"))

    def test_bad_input_does_not_install_or_change_trust(self):
        invalid = self.home / "bad.crt"
        invalid.write_text("not a certificate")
        for path in [invalid, self.roots[2], self.home / "missing.crt"]:
            with self.assertRaises(ValueError):
                self.install(source=path)
        self.assertFalse((self.home / ".config").exists())
        _, bundle, _ = self.install()
        before = bundle.read_bytes()
        (bundle.parent / "invalid.crt").write_text("not a certificate")
        with self.assertRaises(ValueError):
            self.install(index=1)
        self.assertEqual(bundle.read_bytes(), before)

    def test_symlink_and_malformed_startup_files_are_not_replaced(self):
        outside = self.home / "other"
        outside.write_text("keep me")
        (self.home / ".bashrc").symlink_to(outside)
        with self.assertRaises(ValueError):
            self.install()
        self.assertEqual(outside.read_text(), "keep me")
        self.assertFalse((self.home / ".profile").exists())
        (self.home / ".bashrc").unlink()
        (self.home / ".bashrc").write_text(setup.BEGIN + "\nunfinished\n")
        with self.assertRaises(ValueError):
            self.install()
        self.assertFalse((self.home / ".profile").exists())

    def test_piped_cli_only_needs_client_and_local_file(self):
        script = Path(setup.__file__).read_text()
        command = [sys.executable, "-", "--client", "paperclip", "--ca-file", str(self.roots[0])]
        env = {**os.environ, "HOME": str(self.home)}
        good = subprocess.run(command, input=script, env=env, capture_output=True, text=True, timeout=10)
        self.assertEqual(good.returncode, 0, good.stderr)
        self.assertTrue((self.home / "paperclip.env").exists())
        before = (self.home / ".profile").read_bytes()
        bad = subprocess.run(command[:-1] + [str(self.home / "missing.crt")], input=script, env=env, capture_output=True, text=True, timeout=10)
        self.assertNotEqual(bad.returncode, 0)
        self.assertEqual((self.home / ".profile").read_bytes(), before)

    def test_failed_write_rolls_back_earlier_writes(self):
        original = setup.atomic_write
        def write(path, data, mode):
            if path.name == ".profile":
                raise OSError("synthetic write failure")
            original(path, data, mode)
        with patch.object(setup, "atomic_write", side_effect=write):
            with self.assertRaises(OSError):
                self.install()
        self.assertEqual(list((self.home / ".config/certs").glob("*.crt")), [])
        self.assertFalse((self.home / ".config/certs/ca-bundle.pem").exists())

    def test_hermes_native_writer_preserves_keys_and_other_providers(self):
        for collection in ["custom_providers", "providers"]:
            path = self.home / f"{collection}.yaml"
            entry = {"name": "lemonade", "api_key": "${HERMES_MANAGED_KEY}", "base_url": "https://lemonade.test/v1"}
            other = {"name": "other", "api_key": "keep this reference"}
            values = [entry, other] if collection == "custom_providers" else {"lemonade": entry, "other": other}
            document = {collection: values, "other_setting": "keep"}
            path.write_text(json.dumps(document))
            calls = []
            def native(executable, *args):
                calls.append(args)
                if args == ("path",):
                    return str(path)
                parts = args[1].split(".")
                document = json.loads(path.read_text())
                current = document
                try:
                    for part in parts[:-1]:
                        current = current[int(part)] if isinstance(current, list) else current[part]
                    key = int(parts[-1]) if isinstance(current, list) else parts[-1]
                    if args[0] == "get":
                        return json.dumps(current[key])
                    current[key] = True if args[2] == "true" else args[2]
                except KeyError:
                    raise ValueError("Unset fixture key")
                path.write_text(json.dumps(document))
                return ""
            bundle = self.home / ".config/certs/ca-bundle.pem"
            with patch.object(setup, "hermes_command", side_effect=native):
                setup.configure_hermes("hermes", bundle)
                first = path.read_bytes()
                setup.configure_hermes("hermes", bundle)
                self.assertEqual(path.read_bytes(), first)
            actual = json.loads(path.read_text())
            selected = actual[collection][0] if collection == "custom_providers" else actual[collection]["lemonade"]
            self.assertEqual(selected["api_key"], "${HERMES_MANAGED_KEY}")
            self.assertEqual(selected["ssl_ca_cert"], str(bundle))
            self.assertIs(selected["ssl_verify"], True)
            self.assertEqual(actual["other_setting"], "keep")
            actual_other = actual[collection][1] if collection == "custom_providers" else actual[collection]["other"]
            self.assertEqual(actual_other, other)
            self.assertEqual(sum(args[0] == "set" for args in calls), 2)

    def test_failed_hermes_update_restores_original_config(self):
        path = self.home / "hermes.yaml"
        original = b"original user config"
        for failure in ("command", "unexpected-settings"):
            with self.subTest(failure=failure):
                path.write_bytes(original)
                written = []
                def native(executable, *args):
                    if args == ("path",):
                        return str(path)
                    if args[0] == "get":
                        if args[1] == "custom_providers.0.name":
                            return '"lemonade"'
                        return '[{"name":"lemonade","api_key":"changed"}]' if written else '[{"name":"lemonade","api_key":"keep"}]'
                    written.append(args)
                    path.write_text("partial write")
                    if failure == "command":
                        raise ValueError("simulated CLI failure")
                    return ""
                with patch.object(setup, "hermes_command", side_effect=native):
                    with self.assertRaises(ValueError):
                        setup.configure_hermes("hermes", self.home / "bundle.pem")
                self.assertEqual(path.read_bytes(), original)

    def test_unsupported_hermes_indexing_does_not_write(self):
        def native(executable, *args):
            if args[:2] == ("get", "custom_providers"):
                return '[{"name":"lemonade"}]'
            if args[:2] == ("get", "custom_providers.0.name"):
                raise ValueError("unsupported indexed access")
            self.fail("Unsupported Hermes CLI reached a write")
        with patch.object(setup, "hermes_command", side_effect=native):
            with self.assertRaises(ValueError):
                setup.configure_hermes("hermes", self.home / "bundle.pem")


if __name__ == "__main__":
    unittest.main()
