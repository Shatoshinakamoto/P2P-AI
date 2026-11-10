"""Tests for GATEWAY_<NAME>_FILE secrets (CWE-526)."""
import os
import tempfile
import unittest

from p2p_gateway.config import Config, ConfigError, MAX_SECRET_FILE_BYTES, with_secret_files


class SecretFiles(unittest.TestCase):
    def setUp(self):
        self.d = tempfile.TemporaryDirectory()
        self.addCleanup(self.d.cleanup)

    def w(self, name, body):
        p = os.path.join(self.d.name, name)
        with open(p, "w", encoding="utf-8") as fh:
            fh.write(body)
        return p

    def test_file_supplies_value_and_validates(self):
        env = {"GATEWAY_ADMIN_KEY_FILE": self.w("a", "admin-key-0123456789abc\n")}
        self.assertEqual(with_secret_files(env)["GATEWAY_ADMIN_KEY"], "admin-key-0123456789abc")
        self.assertEqual(Config.from_env(env).admin_key, "admin-key-0123456789abc")

    def test_rejects_bad_inputs_without_leaking(self):
        good = self.w("g", "admin-key-0123456789abc")
        bad = {
            "both": {"GATEWAY_ADMIN_KEY_FILE": good, "GATEWAY_ADMIN_KEY": "x"},
            "missing": {"GATEWAY_ADMIN_KEY_FILE": os.path.join(self.d.name, "nope")},
            "dir": {"GATEWAY_ADMIN_KEY_FILE": self.d.name},
            "empty": {"GATEWAY_ADMIN_KEY_FILE": self.w("e", "\n")},
            "big": {"GATEWAY_ADMIN_KEY_FILE": self.w("b", "a" * (MAX_SECRET_FILE_BYTES + 1))},
        }
        for name, env in bad.items():
            with self.subTest(name):
                with self.assertRaises(ConfigError) as cm:
                    with_secret_files(env)
                self.assertNotIn("admin-key-0123", str(cm.exception))


if __name__ == "__main__":
    unittest.main()
