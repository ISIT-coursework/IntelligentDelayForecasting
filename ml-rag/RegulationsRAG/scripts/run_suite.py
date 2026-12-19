"""Sequential, CPU-friendly B0-B6 retrieval evaluation with per-run resume."""
from pathlib import Path
import json
import subprocess
import sys

from rag.config import load
from rag.evaluation import run
from rag.storage import atomic

state = Path("results/active_suite.json")
runs = json.loads(state.read_text("utf-8")) if state.exists() else {}
for i in range(7):
    name = f"B{i}"
    cfg = load(f"configs/experiments/{name}.yaml")
    folder = Path(runs[name]) if name in runs else None

    def remember(path):
        runs[name] = str(path)
        atomic(state, json.dumps(runs, indent=2))

    path = run(cfg, Path("data/evaluation"), "retrieval", resume=folder, on_start=remember)
    report = json.loads((path / "metrics.json").read_text("utf-8"))
    if report["processed"] != report["planned"] or report["stopped"]:
        raise SystemExit(f"Incomplete run {path}")
subprocess.run([sys.executable, "scripts/compare.py"], check=True)
subprocess.run([sys.executable, "scripts/plot_suite.py", *runs.values()], check=True)
state.replace(state.with_name("last_suite.json"))
