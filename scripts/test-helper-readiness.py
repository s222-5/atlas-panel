"""Run the shipped helper's start checks with disposable Linux resources."""
import os
from pathlib import Path
import shlex
import socket
import subprocess
import tempfile
import unittest


class HelperReadiness(unittest.TestCase):
    def setUp(self):
        unit = Path(__file__).resolve().parents[1] / "systemd/atlas-panel-helper.service"
        self.settings = dict(line.split("=", 1) for line in unit.read_text().splitlines()
                             if line.startswith(("ExecStart", "TimeoutStartSec=")))
        self.assertEqual(self.settings["TimeoutStartSec"], "30s")
        tmp = tempfile.TemporaryDirectory(dir="/tmp")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.path = self.root / "ipc.sock"

    def start_check(self, directive):
        # The ':' prefix disables systemd variable expansion. %% is a literal %.
        value = self.settings[directive]
        self.assertTrue(value.startswith(":"))
        args = shlex.split(value[1:].replace("%%", "%"))
        proc = subprocess.Popen(args, env=dict(os.environ, ATLAS_DATA_DIR=str(self.root),
                                               ATLAS_SOCKET_PATH=str(self.path)))
        self.addCleanup(proc.wait, timeout=3)
        self.addCleanup(proc.terminate)
        return proc

    def assert_waiting(self, proc):
        with self.assertRaises(subprocess.TimeoutExpired):
            proc.wait(timeout=0.25)

    def test_panel_owns_helper_lifetime(self):
        units = Path(__file__).resolve().parents[1] / "systemd"
        helper = (units / "atlas-panel-helper.service").read_text().splitlines()
        panel = (units / "atlas-panel.service").read_text().splitlines()
        self.assertIn("Wants=atlas-panel-helper.service", panel)
        self.assertIn("After=atlas-panel.service", helper)
        self.assertIn("StopWhenUnneeded=yes", helper)
        self.assertNotIn("Requires=atlas-panel.service", helper)
        self.assertIn("WantedBy=atlas-panel.service", helper)
        self.assertNotIn("WantedBy=multi-user.target", helper)
        for unit in (panel, helper):
            self.assertIn("Type=notify", unit)
            self.assertIn("StartLimitBurst=10", unit)
            self.assertIn("StartLimitIntervalSec=30s", unit)

    def test_wait_for_panel_key(self):
        proc = self.start_check("ExecStartPre")
        self.assert_waiting(proc)
        key = self.root / "ipc.key"
        key.touch()
        self.assert_waiting(proc)
        key.write_bytes(b"a" * 64)
        self.assertEqual(proc.wait(timeout=3), 0)

    def test_wait_for_socket_and_permissions(self):
        proc = self.start_check("ExecStartPost")
        self.assert_waiting(proc)
        self.path.touch(mode=0o660)
        self.assert_waiting(proc)
        self.path.unlink()
        with socket.socket(socket.AF_UNIX) as listener:
            listener.bind(str(self.path))
            self.path.chmod(0o600)
            listener.listen()
            self.assert_waiting(proc)
            self.path.chmod(0o660)
            self.assertEqual(proc.wait(timeout=3), 0)


if __name__ == "__main__":
    unittest.main()
