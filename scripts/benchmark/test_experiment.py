import json
import pathlib
import subprocess
import sys
import tempfile
import unittest


class ExperimentTests(unittest.TestCase):
    def test_repeats_include_failures_in_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            conditions = root / "conditions.json"
            conditions.write_text(json.dumps({"baseline": [sys.executable, "-c", "raise SystemExit(2)"], "candidate": [sys.executable, "-c", "pass"]}), encoding="utf-8")
            result = subprocess.run([sys.executable, str(pathlib.Path(__file__).with_name("experiment.py")), "--conditions", str(conditions), "--repeats", "3", "--output-dir", str(root / "results"), "--seed", "42"], capture_output=True, text=True)
            self.assertEqual(result.returncode, 2, result.stderr)
            manifest = json.loads((root / "results" / "experiment.json").read_text(encoding="utf-8"))
            self.assertEqual(len(manifest["runs"]), 6)
            self.assertEqual(sum(r["exit_code"] == 2 for r in manifest["runs"]), 3)
            self.assertTrue(manifest["source_commit"])


if __name__ == "__main__":
    unittest.main()
