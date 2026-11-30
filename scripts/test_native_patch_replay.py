import hashlib
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from verify_native_patches import git, tree_digest, verify_series


class NativePatchReplayTests(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory(prefix="native-patch-test-")
        self.addCleanup(scratch.cleanup)
        root = Path(scratch.name).resolve()
        self.repo = root / "source"
        self.repo.mkdir()
        self.patch_dir = root / "patches"
        self.patch_dir.mkdir()
        git(self.repo, "init", "--quiet")
        (self.repo / "core.go").write_bytes(b"package core\n")
        self.base = self.commit("baseline")
        (self.repo / "core.go").write_bytes(b"package core\n\nconst Bridge = 1\n")
        self.source = self.commit("bridge")
        self.scope = ["core.go"]
        self.series = {"name": "fixture", "base": self.base, "paths": self.scope, "track_head": True,
                       "patches": [self.mail_patch(self.source)]}

    def commit(self, message):
        git(self.repo, "add", "--all")
        git(self.repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@localhost",
            "commit", "--quiet", "--no-gpg-sign", "-m", message)
        return git(self.repo, "rev-parse", "HEAD").decode().strip()

    def mail_patch(self, source):
        patch = self.patch_dir / "bridge.patch"
        data = git(self.repo, "format-patch", "--stdout", "--no-signature", "-1", source)
        patch.write_bytes(data)
        return {"id": "FIXTURE", "file": patch.name, "sha256": hashlib.sha256(data).hexdigest(),
                "tree_sha256": tree_digest(self.repo, source, self.scope)}

    def test_replay_leaves_source_untouched(self):
        with patch.dict(os.environ, {"GIT_DIR": str(self.repo / ".git"), "GIT_WORK_TREE": str(self.repo)}):
            verify_series(self.repo, self.patch_dir, self.series, self.source)
        self.assertEqual(git(self.repo, "rev-parse", "HEAD").decode().strip(), self.source)
        self.assertEqual(git(self.repo, "status", "--porcelain"), b"")

    def test_rejects_unrecorded_head_change(self):
        (self.repo / "core.go").write_bytes(b"package core\n\nconst Bridge = 2\n")
        with self.assertRaisesRegex(ValueError, "current native patch series is stale"):
            verify_series(self.repo, self.patch_dir, self.series, self.commit("uncaptured change"))

    def test_replay_preserves_crlf_inside_patch(self):
        (self.repo / "core.go").write_bytes(b"package core\r\n")
        self.series["base"] = self.commit("CRLF baseline")
        (self.repo / "core.go").write_bytes(b"package core\r\n\r\nconst Bridge = 1\r\n")
        source = self.commit("CRLF bridge")
        self.series["patches"] = [self.mail_patch(source)]
        verify_series(self.repo, self.patch_dir, self.series, source)

    def test_rejects_damaged_patch(self):
        patch = self.patch_dir / "bridge.patch"
        patch.write_bytes(patch.read_bytes() + b"changed\n")
        with self.assertRaisesRegex(ValueError, "SHA256 mismatch"):
            verify_series(self.repo, self.patch_dir, self.series, self.source)

    def test_rejects_out_of_scope_change(self):
        (self.repo / "unmanaged.txt").write_bytes(b"unmanaged\n")
        git(self.repo, "add", "--all")
        git(self.repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@localhost",
            "commit", "--amend", "--no-edit", "--quiet", "--no-gpg-sign")
        source = git(self.repo, "rev-parse", "HEAD").decode().strip()
        self.series["patches"] = [self.mail_patch(source)]
        with self.assertRaisesRegex(ValueError, "outside its managed scope"):
            verify_series(self.repo, self.patch_dir, self.series, source)


if __name__ == "__main__":
    unittest.main()
