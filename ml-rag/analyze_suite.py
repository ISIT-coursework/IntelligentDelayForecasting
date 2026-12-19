"""Audit the fixed coursework benchmark and replay B6 prompt packing offline."""
import argparse
import csv
import json
import math
import re
import random
import shutil
from collections import defaultdict
from pathlib import Path
from statistics import mean

import yaml
from jinja2 import Environment, FileSystemLoader, StrictUndefined


def check(condition, message):
    if not condition:
        raise ValueError(message)


def rows(path):
    with path.open(encoding="utf-8-sig") as file:
        for line in file:
            yield json.loads(line)


def indexed(path, expected):
    entries = list(rows(path))
    records = {row["query_id"]: row for row in entries}
    check(len(records) == 300 and (expected is None or records.keys() == expected.keys())
          and len(entries) == 300, path)
    return records


def sections(raw):
    sources = {}
    for doc in rows(raw / "metadata.jsonl"):
        text = (raw / doc["path"]).read_text("utf-8")
        title = text.splitlines()[0][2:]
        meta = {k: doc[k] for k in ("document_id", "version", "receiver_name", "synthetic_policy", "status")}
        meta.update(title=title, recipient_id=doc["receiver_id"], document_type=doc["category"],
                    source_path=doc["path"])
        parts = re.split(r"^## (.+)\n", text, flags=re.M)[1:]
        check(len(parts) == 2 * len(doc["rule_ids"]), doc["path"])
        for n, rule in enumerate(doc["rule_ids"], 1):
            heading, body = parts[2*n-2:2*n]
            check(f"Код положения — `{rule}`." in body, rule)
            sid = f"{doc['document_id']}:{doc['version']}:section-{n}"
            sources[sid] = dict(**meta, metadata=meta, section_path=[heading], text=body.strip(), rule=rule)
    return sources


def replay(root, sources, queries, data, cfg):
    env = Environment(loader=FileSystemLoader(root / "prompts"), undefined=StrictUndefined)
    overhead = 128 + len(env.get_template("system.jinja2").render().encode())
    template = env.get_template("user.jinja2")
    reserve = cfg["generation"]["max_tokens"]
    limit = cfg["context"]["max_context_tokens"]
    sizes = []
    for key, row in data.items():
        ctx = queries[key]["context"]
        request = dict(query=row["query"], filters={},
                       shipment_context=dict(recipient_id=ctx["receiver_id"], version=ctx["version"]))
        ids = []
        for hit in row["rankings"]["reranking"]:
            sid = hit["chunk_id"].removesuffix(":parent-1:chunk-1")
            check(sources[sid]["recipient_id"] == ctx["receiver_id"]
                  and sources[sid]["version"] == ctx["version"], key)
            ids.append(sid)
        check(not row["relevant"] or [sources[s]["rule"] for s in ids] == row["retrieved"]["reranking"]["rule"], key)

        def size(selected):
            items = [dict(sources[s], citation_id=f"S{i}") for i, s in enumerate(selected, 1)]
            return overhead + len(template.render(request=request, sources=items).encode())

        selected = []
        for sid in ids[:5]:
            if size(selected + [sid]) + reserve <= limit:
                selected.append(sid)
        check(selected == row["context_ids"] and size(selected) == row["context_tokens_estimate"],
              (key, selected, row["context_ids"], size(selected), row["context_tokens_estimate"]))
        sizes.append(size(ids[:5]) + reserve)
    return max(sizes)


def pilot_preview(out, queries, data, sources, answers, seed):
    # Match rag.evaluation.sample in the original queries.jsonl order.
    rng = random.Random(seed)
    buckets = defaultdict(list)
    for key, query in queries.items():
        buckets[query["query_type"]].append(key)
    for items in buckets.values():
        rng.shuffle(items)
    selected = []
    while len(selected) < 20:
        groups = [items for items in buckets.values() if items]
        rng.shuffle(groups)
        selected.extend(items.pop() for items in groups)
    with (out / "pilot_preview.csv").open("w", encoding="utf-8-sig", newline="") as file:
        writer = csv.writer(file)
        writer.writerow(["query_id", "category", "receiver", "question", "expected", "required",
                         "missing_top5", "top5_sources"])
        for key in selected[:20]:
            query, gold = queries[key], answers[key]
            hits = data[key]["rankings"]["reranking"][:5]
            items = [sources[h["chunk_id"].removesuffix(":parent-1:chunk-1")] for h in hits]
            required = gold["relevant_rule_ids"]
            missing = set(required) - {s["rule"] for s in items}
            evidence = "\n".join(f"[S{i}] {s['document_id']} v{s['version']} {s['text']}"
                                 for i, s in enumerate(items, 1))
            writer.writerow([key, query["query_type"], query["context"]["receiver_id"],
                             query["query"], gold["answer"], " ".join(required),
                             " ".join(sorted(missing)), evidence])


def analyze(root, out):
    results = root / "results"
    runs = json.loads((results / "last_suite.json").read_text())
    queries = indexed(root / "data/evaluation/queries.jsonl", None)
    sources = sections(root / "data/raw")
    gold = defaultdict(set)
    valid = {(s["document_id"], s["version"], s["rule"]) for s in sources.values()}
    for label in rows(root / "data/evaluation/qrels.jsonl"):
        check((label["document_id"], label["version"], label["rule_id"]) in valid, label)
        gold[label["query_id"]].add(label["rule_id"])
    check(len(gold) == 240 and gold.keys() <= queries.keys(), "qrels")
    with (results / "quality.csv").open(encoding="utf-8-sig") as file:
        quality = {r["name"]: r for r in csv.DictReader(file)}
    snapshots = set()
    for i in range(7):
        name = f"B{i}"
        folder = root / runs[name]
        report = json.loads((folder / "metrics.json").read_text())
        config = yaml.safe_load((folder / "config.yaml").read_text())
        snapshots.add((config["corpus_sha256"], config["dataset_sha256"], config["prompts_sha256"]))
        check(len(snapshots) == 1 and config["mode"] == "retrieval" and report["experiment_id"] == name
              and report["processed"] == report["planned"] == 300 and report["errors"] == 0
              and not report["stopped"] and quality[name]["run"] == folder.name, name)
        indexed(folder / "timings.jsonl", queries)
        data = indexed(folder / "predictions.jsonl", queries)
        stage = quality[name]["stage"]
        for key, row in data.items():
            check(row["query"] == queries[key]["query"] and
                  set(row["relevant"].get("rule", {})) == gold.get(key, set()), key)
        recall = mean(len(rules.intersection(data[k]["retrieved"][stage]["rule"][:5])) / len(rules)
                      for k, rules in gold.items())
        check(math.isclose(recall, float(quality[name]["recall@5"])), name)
        print(name, len(data), round(recall, 5))
    maximum = replay(root, sources, queries, data, config["config"])
    variant = Path(__file__).parent / "RegulationsRAG/configs/B6_full.yaml"
    full = yaml.safe_load(variant.read_text(encoding="utf-8"))
    limit = full["context"]["max_context_tokens"]
    extra = (variant.parents[1] / "prompts/answer_v2.jinja2").read_text(encoding="utf-8")
    maximum += len(("\n" + extra.rstrip("\n")).encode())
    maximum += full["generation"]["max_tokens"] - config["config"]["generation"]["max_tokens"]
    check(maximum <= limit, f"Need {maximum}, configured {limit}")
    print("B6_full v2 max with reserve", maximum, "B6_full limit", limit)
    out.mkdir(parents=True, exist_ok=True)
    answers = indexed(root / "data/evaluation/answers.jsonl", queries)
    pilot_preview(out, queries, data, sources, answers, config["config"]["seed"])
    for filename in ("last_suite.json", "quality.csv", "intervals.csv", "retrieval.png"):
        shutil.copyfile(results / filename, out / filename)
    with (out / "coverage.csv").open("w", encoding="utf-8-sig", newline="") as file:
        writer = csv.writer(file)
        writer.writerow(["query_id", "category", "required", "top5_found", "context_found",
                         "context_size", "missing_top5", "lost_in_assembly", "query"])
        for key, rules in gold.items():
            row = data[key]
            top = rules.intersection(row["retrieved"]["reranking"]["rule"][:5])
            actual = rules.intersection(sources[s]["rule"] for s in row["context_ids"])
            writer.writerow([key, row["category"], len(rules), len(top), len(actual),
                             len(row["context_ids"]), " ".join(sorted(rules-top)),
                             " ".join(sorted(top-actual)), row["query"]])
    for stage in next(iter(data.values()))["retrieved"]:
        print(stage, {m: mean(data[k]["metrics"][f"{stage}.rule.{m}"] for k in gold)
                      for m in ("recall@5", "mrr@10", "ndcg@10")})


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path("../RegulationsRAG"))
    parser.add_argument("--out", type=Path, default=Path("RegulationsRAG/research/b0-b6"))
    args = parser.parse_args()
    analyze(args.root, args.out)
