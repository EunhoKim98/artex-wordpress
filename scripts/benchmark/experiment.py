#!/usr/bin/env python3
"""Repeat existing benchmark commands in seeded order, retaining every outcome.

Conditions are a JSON map of names to argv arrays. Commands may contain
{run_id} and {output_dir}. Pass credentials through environment variables.
"""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import platform
import random
import subprocess
import tempfile
import time


def save(path, value):
    with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=path.parent, delete=False) as f:
        tmp = Path(f.name)
        json.dump(value, f, indent=2, allow_nan=False)
        f.write("\n")
    try:
        tmp.replace(path)
    finally:
        tmp.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--conditions", required=True)
    parser.add_argument("--repeats", type=int, default=3)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--timeout", type=float, default=21600)
    parser.add_argument("--output-dir", required=True)
    args = parser.parse_args()
    if not 1 <= args.repeats <= 100 or not 0 < args.timeout <= 86400:
        parser.error("repeats must be 1..100 and timeout in (0,86400]")
    conditions = json.loads(Path(args.conditions).read_text(encoding="utf-8"))
    if not isinstance(conditions, dict) or not conditions:
        parser.error("conditions must be a nonempty object")
    for name, command in conditions.items():
        if not name or not name.replace("_", "").replace("-", "").isalnum() or len(name) > 64:
            parser.error("condition names must contain letters, digits, '_' or '-'")
        if not isinstance(command, list) or not command or not all(isinstance(v, str) and v for v in command):
            parser.error("each command must be a nonempty argv array")
        if any(v.lower().startswith(("--api-key", "--token", "--password")) for v in command):
            parser.error("pass credentials through the environment")
    output = Path(args.output_dir).resolve()
    output.mkdir(parents=True, exist_ok=True)
    manifest_path = output / "experiment.json"
    if manifest_path.exists():
        parser.error("output already contains an experiment; choose a new directory")
    repo = Path(__file__).resolve().parents[2]
    commit = subprocess.check_output(["git", "-C", str(repo), "rev-parse", "HEAD"], text=True).strip()
    dirty = bool(subprocess.check_output(["git", "-C", str(repo), "status", "--porcelain", "--untracked-files=no"]))
    jobs = [(name, trial) for name in conditions for trial in range(1, args.repeats + 1)]
    random.Random(args.seed).shuffle(jobs)
    manifest = {"schema": "artex.experiment.v1", "source_commit": commit, "tracked_tree_dirty": dirty,
                "conditions_sha256": hashlib.sha256(json.dumps(conditions, sort_keys=True).encode()).hexdigest(),
                "seed": args.seed, "repeats": args.repeats, "python": platform.python_version(),
                "platform": platform.platform(), "started_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
                "conditions": conditions, "runs": []}
    save(manifest_path, manifest)
    for name, trial in jobs:
        run_id = f"{name}-{trial:03d}"
        run_dir = output / run_id
        run_dir.mkdir()
        argv = [v.replace("{run_id}", run_id).replace("{output_dir}", str(run_dir)) for v in conditions[name]]
        started = time.monotonic()
        record = {"condition": name, "trial": trial, "run_id": run_id, "status": "running"}
        manifest["runs"].append(record)
        save(manifest_path, manifest)
        with (run_dir / "runner.log").open("wb") as log:
            try:
                proc = subprocess.Popen(argv, cwd=repo, stdout=log, stderr=subprocess.STDOUT)
                try:
                    code = proc.wait(timeout=args.timeout)
                    record.update(exit_code=code, status="completed" if code == 0 else "failed")
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
                    record.update(exit_code=None, status="timeout")
            except OSError as exc:
                record.update(exit_code=None, status="launch_failed", error=type(exc).__name__)
        record["duration_seconds"] = round(time.monotonic() - started, 3)
        save(manifest_path, manifest)
    manifest["finished_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    save(manifest_path, manifest)
    return 0 if all(run["status"] == "completed" for run in manifest["runs"]) else 2


if __name__ == "__main__":
    raise SystemExit(main())
