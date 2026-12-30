"""Offline integration tests for the CI adapter and patch verifier."""
import importlib.util
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

SCRIPT = pathlib.Path(__file__).with_name("artex_ci.py")


class WorkflowTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.repo = pathlib.Path(self.tmp.name) / "repo"
        self.repo.mkdir()
        self.git("init", "-q")
        self.git("config", "user.email", "ci@example.test")
        self.git("config", "user.name", "CI Test")
        (self.repo / "app.py").write_text("print('vulnerable')\n", encoding="utf-8")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        self.base = self.git("rev-parse", "HEAD").strip()

    def git(self, *args):
        return subprocess.check_output(["git", "-C", str(self.repo), *args], text=True)

    def cli(self, *args):
        return subprocess.run([sys.executable, str(SCRIPT), *args], capture_output=True, text=True)

    def test_prepare_pins_revision_and_records_deleted_and_added_files(self):
        (self.repo / "app.py").unlink()
        (self.repo / "new.py").write_text("print('safe')\n", encoding="utf-8")
        self.git("add", "-A")
        self.git("commit", "-qm", "change")
        out = pathlib.Path(self.tmp.name) / "scope.json"
        result = self.cli("prepare", "--repo", str(self.repo), "--base", self.base, "--output", str(out))
        self.assertEqual(result.returncode, 0, result.stderr)
        data = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual(data["base_sha"], self.base)
        self.assertEqual(data["head_sha"], self.git("rev-parse", "HEAD").strip())
        self.assertEqual({x["path"] for x in data["changes"]}, {"app.py", "new.py"})
        self.assertIn("diff --git", data["diff"])

    def test_missing_base_fails_without_writing_scope(self):
        out = pathlib.Path(self.tmp.name) / "scope.json"
        result = self.cli("prepare", "--repo", str(self.repo), "--base", "missing", "--output", str(out))
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(out.exists())

    def test_export_does_not_turn_incomplete_run_into_clean_success(self):
        source = pathlib.Path(self.tmp.name) / "input.json"
        out = pathlib.Path(self.tmp.name) / "out.sarif"
        source.write_text(json.dumps({"task": {"status": "timeout"}, "findings": []}), encoding="utf-8")
        result = self.cli("export", "--input", str(source), "--output", str(out))
        self.assertEqual(result.returncode, 2, result.stderr)
        data = json.loads(out.read_text(encoding="utf-8"))
        self.assertFalse(data["runs"][0]["invocations"][0]["executionSuccessful"])

    def test_export_gates_only_verified_open_findings(self):
        source = pathlib.Path(self.tmp.name) / "input.json"
        out = pathlib.Path(self.tmp.name) / "out.sarif"
        finding = {"id": "1", "name": "Owner check", "vulnclass": "idor", "severity": "high", "status": "confirmed", "verification_status": "verified", "evidence_version": 2, "report_evidence_version": 2}
        source.write_text(json.dumps({"task": {"status": "done"}, "findings": [finding]}), encoding="utf-8")
        result = self.cli("export", "--input", str(source), "--output", str(out), "--fail-on", "high")
        self.assertEqual(result.returncode, 1, result.stderr)
        finding["verification_status"] = "unverified"
        source.write_text(json.dumps({"task": {"status": "done"}, "findings": [finding]}), encoding="utf-8")
        result = self.cli("export", "--input", str(source), "--output", str(out), "--fail-on", "high")
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_verify_fix_checks_before_after_and_normal_behavior(self):
        (self.repo / "app.py").write_text("print('safe')\n", encoding="utf-8")
        patch = pathlib.Path(self.tmp.name) / "fix.patch"
        patch.write_text(self.git("diff", "--no-ext-diff"), encoding="utf-8")
        self.git("checkout", "--", "app.py")
        out = pathlib.Path(self.tmp.name) / "verification.json"
        reproduce = [sys.executable, "-c", "import pathlib,sys; sys.exit(0 if 'vulnerable' in pathlib.Path('app.py').read_text() else 1)"]
        regression = [sys.executable, "app.py"]
        result = self.cli("verify-fix", "--repo", str(self.repo), "--base", self.base, "--patch", str(patch), "--reproduce-command", json.dumps(reproduce), "--regression-command", json.dumps(regression), "--output", str(out))
        self.assertEqual(result.returncode, 0, result.stderr)
        data = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual(data["verdict"], "verified_fixed")
        self.assertEqual(data["base_sha"], self.base)
        self.assertEqual((self.repo / "app.py").read_text(), "print('vulnerable')\n")
        self.assertEqual(len(self.git("worktree", "list", "--porcelain").split("worktree ")) - 1, 1)

    def test_normal_behavior_regression_prevents_verified_fix(self):
        (self.repo / "app.py").write_text("raise SystemExit(9)\n", encoding="utf-8")
        patch = pathlib.Path(self.tmp.name) / "bad.patch"
        patch.write_text(self.git("diff", "--no-ext-diff"), encoding="utf-8")
        self.git("checkout", "--", "app.py")
        out = pathlib.Path(self.tmp.name) / "verification.json"
        reproduce = [sys.executable, "-c", "import pathlib,sys; sys.exit(0 if 'vulnerable' in pathlib.Path('app.py').read_text() else 1)"]
        result = self.cli("verify-fix", "--repo", str(self.repo), "--base", self.base, "--patch", str(patch), "--reproduce-command", json.dumps(reproduce), "--regression-command", json.dumps([sys.executable, "app.py"]), "--output", str(out))
        self.assertEqual(result.returncode, 2, result.stderr)
        self.assertEqual(json.loads(out.read_text())["verdict"], "inconclusive")

    def test_live_adapter_uses_real_api_routes_and_keeps_budget_run_incomplete(self):
        spec = importlib.util.spec_from_file_location("artex_ci_under_test", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        requests = []

        class FakeApi:
            def __init__(self, *_):
                pass

            def request(self, method, path, body=None):
                requests.append((method, path))
                if path == "/api/tasks":
                    return {"id": "7"}
                if path == "/api/tasks/7":
                    return {"status": "done"}
                if path == "/api/tasks/7/coverage":
                    return {"coverage_ledger": {"completeness": {"complete": False, "state": "budget"}, "gaps": []}}
                if path.startswith("/api/exploration/findings?"):
                    return {"items": [], "total": 0}
                raise AssertionError(path)

        with mock.patch.object(module, "Api", FakeApi), mock.patch.dict("os.environ", {"ARTEX_TOKEN": "fixture"}):
            code = module.main(["scan", "--repo", str(self.repo), "--base", self.base, "--source-path", "/workspace/source", "--company-id", "1", "--output-dir", str(pathlib.Path(self.tmp.name) / "scan")])
        self.assertEqual(code, 2)
        self.assertIn(("GET", "/api/tasks/7/coverage"), requests)


if __name__ == "__main__":
    unittest.main()
