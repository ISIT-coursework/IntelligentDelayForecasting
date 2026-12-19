"""Generate comparable rule-level plots, resampling whole receivers for paired CIs."""
import argparse
import csv
import json
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np
import yaml

from rag.ingestion import rows

parser = argparse.ArgumentParser()
parser.add_argument("folders", type=Path, nargs="+")
parser.add_argument("--out", type=Path, default=Path("results"))
args = parser.parse_args()
args.out.mkdir(parents=True, exist_ok=True)
queries = {r["query_id"]: r["context"]["receiver_id"] for r in rows("data/evaluation/queries.jsonl")}
fields = ["recall@5", "mrr@10", "ndcg@10"]
records, reference, labels = [], None, []
for folder in args.folders:
    cfg = yaml.safe_load((folder/"config.yaml").read_text("utf-8"))
    report = json.loads((folder/"metrics.json").read_text("utf-8"))
    data = {r["query_id"]: r for r in rows(folder/"predictions.jsonl") if r["relevant"]}
    snapshot = (cfg["dataset_sha256"], cfg["corpus_sha256"], sorted(data))
    if (reference and snapshot != reference) or report["stopped"] or cfg["mode"] != "retrieval":
        raise ValueError(f"Incompatible run {folder}")
    reference = snapshot
    stages = next(iter(data.values()))["rankings"]
    stage = next(s for s in ("reranking","fusion","dense","sparse") if s in stages)
    metrics = np.array([[data[q]["metrics"][f"{stage}.rule.{f}"] for f in fields] for q in sorted(data)])
    records.append(metrics)
    t = report["latency_ms"]["total"]
    labels.append(dict(name=report["experiment_id"], stage=stage, **dict(zip(fields, metrics.mean(axis=0))),
                       median_ms=t["median"], p95_ms=t["p95"], run=folder.name))
with (args.out/"quality.csv").open("w", newline="", encoding="utf-8-sig") as file:
    writer = csv.DictWriter(file, fieldnames=labels[0])
    writer.writeheader()
    writer.writerows(labels)

groups = np.array([queries[q] for q in reference[2]])
clusters = np.unique(groups)
rng = np.random.default_rng(42)
weights = rng.multinomial(len(clusters), np.ones(len(clusters))/len(clusters), size=5000)
counts = np.array([(groups == g).sum() for g in clusters])
with (args.out/"intervals.csv").open("w", newline="", encoding="utf-8-sig") as file:
    writer = csv.writer(file)
    writer.writerow(["baseline","variant","metric","delta","low95","high95"])
    for i in range(len(labels)):
        for j in range(i+1, len(labels)):
            diff = records[j]-records[i]
            sums = np.array([diff[groups == g].sum(axis=0) for g in clusters])
            lo, hi = np.quantile((weights @ sums)/(weights @ counts)[:, None], [.025, .975], axis=0)
            for k, field in enumerate(fields):
                writer.writerow([labels[i]["name"], labels[j]["name"], field, diff[:, k].mean(), lo[k], hi[k]])

fig, axes = plt.subplots(1, 2, figsize=(12, 4.7), layout="constrained")
names = [dict(BM25_global_bytes="Без фильтра", BM25_bytes="С фильтром").get(r["name"], r["name"])
         for r in labels]
x = np.arange(len(names))
for ax in axes:
    ax.spines[["top","right"]].set_visible(False)
    ax.grid(axis="y", alpha=.15)
    ax.set_xticks(x, names)
for ax, cols, title in zip(axes, (fields, ["median_ms", "p95_ms"]),
                           ("Качество поиска по положениям", "Задержка поиска и сборки контекста, мс")):
    ax.set_title(title, loc="left", pad=36, weight="bold")
    for n, col in enumerate(cols):
        bars = ax.bar(x+.24*(n-(len(cols)-1)/2), [r[col] for r in labels], width=.22,
                      color=["#143b5b","#018578","#d18b34"][n], label=col)
        if len(labels)<=3:
            ax.bar_label(bars, fmt="%.3f" if cols==fields else "%.1f", padding=3)
    ax.legend(loc="lower left", bbox_to_anchor=(0,1), frameon=False, ncol=3)
axes[0].set_ylim(0,1)
axes[1].set_ylim(0,max(r["p95_ms"] for r in labels)*1.18)
fig.savefig(args.out/"retrieval.png", dpi=150)
