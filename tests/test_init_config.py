"""Check first-install configuration against the compiled Linux release."""
import json
from pathlib import Path
import shlex
import stat
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]


class FirstInstall(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.output = Path(directory.name) / "private"

    def generate(self, *options, origin="https://social.example.com"):
        return subprocess.run(
            [sys.executable, ROOT / "scripts/init-config.py", "--origin", origin,
             "--output", self.output, *options], text=True, capture_output=True,
        )

    def check_config(self, accounts):
        result = subprocess.run(
            ["bash", "-c", 'set -ea; source "$1"; exec "$2" check-config', "_",
             self.output / "env", ROOT / "bin/social-mcp"],
            text=True, capture_output=True, check=True,
        )
        self.assertIn(f"{accounts} accounts, 2 principals", result.stdout)

    def settings(self, filename):
        path = self.output / filename
        self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
        settings = {}
        for line in path.read_text().splitlines():
            if line and not line.startswith("#"):
                key, value = line.split("=", 1)
                settings[key] = shlex.split(value)[0] if value else ""
        return settings

    def test_combined_accounts(self):
        args = ("--whatsapp", "--instagram-id", "123", "--x-id", "321",
                "--linkedin-author", "urn:li:organization:456")
        result = self.generate(*args)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(stat.S_IMODE(self.output.stat().st_mode), 0o700)
        app, gateway = self.settings("env"), self.settings("waha.env")
        self.assertTrue(app["WAHA_API_KEY"] == gateway["WAHA_API_KEY"])
        self.assertEqual(gateway["WAHA_PHOTO_PROFILE"], "phone")
        secrets = [app["WAHA_API_KEY"], app["SOCIAL_AGENT_TOKEN"], app["SOCIAL_OPERATOR_TOKEN"],
                   app["CREDENTIAL_ENCRYPTION_KEY"], gateway["WAHA_DASHBOARD_PASSWORD"]]
        self.assertEqual(len(set(secrets)), 5)
        self.assertTrue(all(len(value) >= 32 and value not in result.stdout for value in secrets))
        for principal in json.loads(app["SOCIAL_CLIENTS"]):
            self.assertFalse(principal["publish"])
            self.assertEqual(principal["accounts"], {"wa": [], "instagram": [], "x": [], "linkedin": []})
        self.check_config(4)
        before = (self.output / "env").read_bytes()
        self.assertNotEqual(self.generate(*args).returncode, 0)
        self.assertTrue(before == (self.output / "env").read_bytes())

    def test_individual_oauth_account(self):
        self.assertEqual(self.generate("--instagram-id", "123").returncode, 0)
        self.assertFalse((self.output / "waha.env").exists())
        self.check_config(1)

    def test_guided_example_and_chat_scope(self):
        chat = "1234-5678@g.us"
        result = self.generate("--include-sample", "--whatsapp", "--whatsapp-chat", chat)
        self.assertEqual(result.returncode, 0, result.stderr)
        operator, agent = json.loads(self.settings("env")["SOCIAL_CLIENTS"])
        self.assertNotIn("sample-linkedin", operator["accounts"])
        self.assertFalse(agent["publish"])
        self.assertEqual(agent["accounts"], {"sample-linkedin": [], "wa": [chat]})
        self.check_config(2)

    def test_invalid_inputs_leave_no_files(self):
        for args, origin in [((), "https://social.example.com"),
                             (("--x-id", "wrong"), "https://social.example.com"),
                             (("--whatsapp",), "https://bad..host/path")]:
            self.assertNotEqual(self.generate(*args, origin=origin).returncode, 0)
            self.assertFalse(self.output.exists())


if __name__ == "__main__":
    unittest.main()
