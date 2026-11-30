import unittest
from atlas_agent_hook import denied

class HookTests(unittest.TestCase):
    def test_block(self):
        for command in ("git reset --hard HEAD", "git clean -fd", "git push --force origin work", "git push origin main", "sudo systemctl restart atlas-panel", "git push origin --delete work"):
            with self.subTest(command=command):
                self.assertTrue(denied(command))
    def test_allow(self):
        for command in ("git status", "go test ./...", "git push origin feature/ui", "systemctl status atlas-panel", "git diff"):
            with self.subTest(command=command):
                self.assertFalse(denied(command))

if __name__ == "__main__":
    unittest.main()
