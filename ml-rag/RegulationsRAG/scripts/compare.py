import csv
import json
from pathlib import Path

import yaml

results = []
for path in sorted(Path("results").glob("*/*/metrics.json")):
    metrics = json.loads(path.read_text("utf-8"))
    cfg = yaml.safe_load((path.parent / "config.yaml").read_text("utf-8"))
    results.append(dict(experiment=metrics["experiment_id"], run=path.parent.name, mode=cfg["mode"],
                        dataset=cfg["dataset_sha256"], corpus=cfg["corpus_sha256"],
                        n=metrics["processed"], stopped=metrics["stopped"],
                        **metrics["metrics"], **{"total_ms_" + k: v for k, v in metrics["latency_ms"].get("total", {}).items()}))
if results:
    with Path("results/comparison.csv").open("w", newline="", encoding="utf-8-sig") as f:
        writer = csv.DictWriter(f, fieldnames=list(dict.fromkeys(k for row in results for k in row)))
        writer.writeheader()
        writer.writerows(results)
