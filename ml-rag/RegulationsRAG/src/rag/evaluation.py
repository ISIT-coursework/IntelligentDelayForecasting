import csv
import hashlib
import json
import math
import platform
import random
import statistics
import subprocess
from collections import defaultdict
from datetime import datetime, timezone
from importlib.metadata import distributions
from pathlib import Path
from time import perf_counter
from uuid import uuid4

import yaml

from .domain import Request
from .generation import Budget, Failure, InvalidAnswer, InvalidCitation
from .ingestion import rows
from .pipeline import Pipeline
from .storage import atomic

LEVELS = ("document", "section", "chunk", "rule")


def metrics(ranking, labels):
    gold = {i: grade for i, grade in labels.items() if grade > 0}
    if not gold:
        return {}
    order = list(dict.fromkeys(ranking))
    out = {}
    for k in (1, 5, 10, 20, 50):
        hits = sum(i in gold for i in order[:k])
        out[f"recall@{k}"] = hits / len(gold)
        out[f"hit_rate@{k}"] = float(hits > 0)
        if k in (5, 10):
            out[f"precision@{k}"] = hits / k
            gains = [gold.get(i, 0) for i in order[:k]]
            ideal = sorted(gold.values(), reverse=True)[:k]
            out[f"ndcg@{k}"] = dcg(gains) / dcg(ideal)
    out["mrr@10"] = next((1/i for i, cid in enumerate(order[:10], 1) if cid in gold), 0)
    return out


def dcg(grades):
    return sum((2**v - 1) / math.log2(pos + 2) for pos, v in enumerate(grades))


def unique(path):
    records = {}
    for row in rows(path):
        key = row["query_id"]
        if not key or key in records:
            raise ValueError(f"Дубликат или пустой ID — {key}")
        records[key] = row
    return records


def dataset(path, data):
    if path.is_file():
        records = unique(path)
    else:
        records = unique(path / "queries.jsonl")
        answers = unique(path / "answers.jsonl")
        if records.keys() != answers.keys():
            raise ValueError("ID вопросов и ответов не совпадают")
        links = defaultdict(dict)
        for link in rows(path / "qrels.jsonl"):
            key = link["query_id"]
            if key not in records:
                raise ValueError(key)
            ctx = records[key]["context"]
            if ctx["version"] != link["version"]:
                raise ValueError(key)
            links[key][link["rule_id"]] = (link["document_id"], link["relevance"])
        for key, row in records.items():
            a = answers[key]
            if (set(a["relevant_rule_ids"]) != links[key].keys()
                    or set(a["relevant_document_ids"]) != {d for d, _ in links[key].values()}):
                raise ValueError(key)
            ctx = row["context"]
            if ctx["scope"] != data.settings["scope"]:
                raise ValueError("Область поиска отличается от датасета")
            row.update(shipment_context=dict(recipient_id=ctx["receiver_id"], version=ctx["version"]),
                       reference_answer=a["answer"], category=row["query_type"], answerable=a["answerable"],
                       relevant_document_ids=a["relevant_document_ids"],
                       relevant_rule_ids={k: v for k, (_, v) in links[key].items()})
        mapping = {rule: (c.metadata.document_id, c.metadata.version, c.metadata.recipient_id)
                   for c in data.chunks.values() for rule in c.rule_ids}
        for key, group in links.items():
            context = records[key]["context"]
            for rule, (doc, _) in group.items():
                if mapping.get(rule) != (doc, context["version"], context["receiver_id"]):
                    raise ValueError(f"Источник из другого документа или версии — {key}")
    known = defaultdict(set)
    for c in data.chunks.values():
        for level, ids in identifiers(c).items():
            known[level].update(ids)
    if not records:
        raise ValueError("Пустой датасет")
    for key, row in records.items():
        labels = {}
        for level in LEVELS:
            ids = row.get(f"relevant_{level}_ids", [])
            grades = dict.fromkeys(ids, 1) if isinstance(ids, list) else ids
            if (not isinstance(grades, dict) or grades.keys() - known[level]
                    or any(type(g) not in (int, float) or not 0 <= g <= 100 for g in grades.values())):
                raise ValueError(f"Неверная разметка — {key}, {level}")
            if any(grades.values()):
                labels[level] = grades
        if row.get("answerable", bool(labels)) != bool(labels):
            raise ValueError(f"Проверьте answerable — {key}")
        hard = set(row.get("hard_negative_document_ids", []))
        if hard - known["document"] or hard.intersection(labels.get("document", {})):
            raise ValueError(f"Проверьте отрицательные примеры — {key}")
        row["labels"] = labels
        request(row)
    return list(records.values())


def request(row):
    # This whitelist is the only bridge between annotations and the pipeline.
    return Request(query=row["query"], shipment_context=row.get("shipment_context") or {},
                   filters=row.get("filters") or {})


def identifiers(chunk):
    return dict(document=[chunk.metadata.document_id], section=[chunk.section_id],
                rule=chunk.rule_ids, chunk=[chunk.chunk_id])


def evaluate_one(service, row, generate):
    start = perf_counter()
    try:
        prediction = service.run(request(row), answer=generate, diagnostic=True)
    except InvalidAnswer as exc:
        stats = {"generation.invalid_output": 1.0}
        if isinstance(exc, InvalidCitation):
            stats["generation.citation_validity"] = 0.0
        return dict(query_id=row["query_id"], query=row["query"], status="generation_error",
                    error=str(exc), relevant=row["labels"], model=getattr(exc, "model", None),
                    finish_reason=getattr(exc, "finish_reason", None),
                    usage=getattr(exc, "usage", {}), metrics=stats,
                    timings_ms={"total": (perf_counter()-start)*1000})
    rankings = prediction.pop("rankings")
    scores, ids = {}, {}
    labels = row["labels"]
    for stage, ranking in rankings.items():
        found = [identifiers(service.data.chunks[h["chunk_id"]]) for h in ranking]
        ids[stage] = {}
        hard = set(row.get("hard_negative_document_ids", []))
        if hard:
            scores[f"{stage}.hard_negative_hit@5"] = float(
                any(hard.intersection(hit["document"]) for hit in found[:5]))
        for level, gold in labels.items():
            order = list(dict.fromkeys(x for c in found for x in c[level]))
            ids[stage][level] = order
            for metric, value in metrics(order, gold).items():
                scores[f"{stage}.{level}.{metric}"] = value
    if generate:
        scores["generation.invalid_output"] = 0.0
        sources = prediction["sources"]
        if not labels:
            scores["generation.correct_abstention"] = float(prediction["status"] == "insufficient_context")
        if sources:
            scores["generation.citation_validity"] = 1.0
        for level, gold in labels.items():
            cited = {v for s in sources for v in (s[level + "_ids"] if level in ("rule", "chunk")
                                                  else [s[level + "_id"]])}
            relevant = {k for k, grade in gold.items() if grade > 0}
            count = len(cited & relevant)
            scores[f"generation.{level}.citation_recall"] = count / len(relevant)
            scores[f"generation.{level}.citation_precision"] = count / max(len(cited), 1)
    else:
        prediction.pop("hits")
        prediction.pop("sources")
        for name in ("prompt_tokens", "completion_tokens"):
            n = prediction.get("usage", {}).get(name)
            if isinstance(n, int):
                scores["generation." + name] = n
        scores["generation.cache_hit"] = float(prediction.get("cache_hit", False))
    scores["context.tokens_estimate"] = prediction["context_tokens_estimate"]
    scores["context.bytes"] = prediction["context_bytes"]
    return dict(query_id=row["query_id"], query=row["query"], category=row.get("category"),
                hard_negative_document_ids=row.get("hard_negative_document_ids", []),
                reference_answer=row.get("reference_answer"), relevant=labels, rankings=rankings,
                retrieved=ids, metrics=scores, **prediction)


def summary(predictions):
    stats, times = defaultdict(list), defaultdict(list)
    for p in predictions:
        for key, value in p["metrics"].items():
            stats[key].append(value)
        for key, value in p["timings_ms"].items():
            times[key].append(value)
    return dict(processed=len(predictions), errors=sum("error" in p for p in predictions),
                metrics={k: statistics.mean(v) for k, v in stats.items()},
                counts={k: len(v) for k, v in stats.items()},
                latency_ms={k: dict(n=len(v), mean=statistics.mean(v), median=statistics.median(v),
                                    p95=sorted(v)[math.ceil(.95 * len(v))-1]) for k, v in times.items()})


def dump(obj):
    return json.dumps(obj, ensure_ascii=False, sort_keys=True, allow_nan=False)


def environment(service, cold, first):
    try:
        commit = subprocess.run(["git", "rev-parse", "HEAD"], capture_output=True,
                                text=True, check=True).stdout.strip()
    except (OSError, subprocess.CalledProcessError):
        commit = None
    return dict(date=datetime.now(timezone.utc).isoformat(), system=platform.platform(),
                python=platform.python_version(), git=commit,
                packages={d.name: d.version for d in distributions() if d.name},
                load_ms=cold, first_query_ms=first,
                encoder_revision=getattr(service.embedder, "revision", None),
                reranker_revision=getattr(service.reranker, "revision", None))


def sample(records, limit, seed):
    if not limit:
        return records
    rng = random.Random(seed)
    buckets = defaultdict(list)
    for r in records:
        buckets[r.get("category")].append(r)
    for items in buckets.values():
        rng.shuffle(items)
    result = []
    while len(result) < min(limit, len(records)):
        groups = [items for items in buckets.values() if items]
        rng.shuffle(groups)
        result.extend(items.pop() for items in groups)
    return result[:limit]


def run(cfg, path, mode, limit=None, resume=None, results=Path("results"), on_start=None):
    generate = mode == "generation"
    if generate and (not cfg.generation.enabled or not cfg.generation.model.endswith(":free")):
        raise ValueError("Для оценки нужна фиксированная модель :free")
    if limit is not None and limit <= 0:
        raise ValueError("Нужен положительный limit")
    start = perf_counter()
    service = Pipeline.open(cfg, generation=generate)
    cold = (perf_counter()-start)*1000
    records = dataset(path, service.data)
    selected = sample(records, limit or (20 if generate else None), cfg.seed)
    key = hashlib.sha256(dump(records).encode()).hexdigest()
    config = dict(config=cfg.model_dump(mode="json"), mode=mode, limit=limit, dataset_sha256=key,
                  corpus_sha256=service.data.fingerprint,
                  prompts_sha256=hashlib.sha256(b"".join(p.read_bytes() for p in
                    sorted(Path("prompts").glob("*.jinja2")))).hexdigest())
    folder = resume or results / cfg.experiment_id / uuid4().hex
    meta, output = folder / "config.yaml", folder / "predictions.jsonl"
    if resume:
        if yaml.safe_load(meta.read_text("utf-8")) != config:
            raise ValueError("Изменились параметры эксперимента")
    else:
        folder.mkdir(parents=True, exist_ok=False)
        atomic(meta, yaml.safe_dump(config, allow_unicode=True))
    if output.exists():
        # A forced stop can leave an unterminated JSONL row. Only discard that fragment.
        tail = output.read_bytes()
        if tail and not tail.endswith(b"\n"):
            output.with_suffix(".partial").write_bytes(tail[tail.rfind(b"\n")+1:])
            with output.open("r+b") as checkpoint:
                checkpoint.truncate(tail.rfind(b"\n")+1)
    done = unique(output) if output.exists() else {}
    if done.keys() - {row["query_id"] for row in selected}:
        raise ValueError("В checkpoint есть посторонние записи")
    first = None
    for i in range(cfg.warmup):
        warm = service.run(request(selected[i % len(selected)]))
        if i == 0:
            first = warm["timings_ms"]["total"]
    env = environment(service, cold, first)
    env_path = folder / "environment.json"
    if resume and env_path.exists():
        previous = json.loads(env_path.read_text("utf-8"))
        for k in ("encoder_revision", "reranker_revision", "git"):
            if previous[k] != env[k]:
                raise ValueError("Смена ревизии при возобновлении")
        previous.setdefault("resumes", []).append(env)
        env = previous
    atomic(env_path, dump(env))
    if on_start:
        on_start(folder)
    stopped = None
    consecutive_errors = 0
    with output.open("a", encoding="utf-8") as file:
        for row in selected:
            if row["query_id"] in done:
                continue
            start = perf_counter()
            try:
                result = evaluate_one(service, row, generate)
            except Budget as exc:
                stopped = str(exc)
                break
            except Failure as exc:
                stopped = str(exc)
                atomic(folder / "last_error.json", dump({"error": stopped, "query_id": row["query_id"]}))
                break
            result["timings_ms"]["evaluation"] = (perf_counter() - start) * 1000
            file.write(dump(result) + "\n")
            file.flush()
            done[row["query_id"]] = result
            if generate and cfg.experiment_id in ("B6_full", "B6_holdout"):
                if result.get("status") == "generation_error":
                    consecutive_errors += 1
                    print(row["query_id"], result["error"], flush=True)
                else:
                    consecutive_errors = 0
                if consecutive_errors >= 3 and len(done) < len(selected):
                    stopped = "Три ошибки генерации подряд. Проверьте predictions.jsonl перед продолжением."
                    break
    timings = "".join(dump(dict(query_id=k, **p["timings_ms"]))+"\n" for k, p in done.items())
    atomic(folder / "timings.jsonl", timings)
    report = summary(list(done.values()))
    report.update(stopped=stopped, planned=len(selected), experiment_id=cfg.experiment_id,
                  unanswerable_processed=sum(not p["relevant"] for p in done.values()))
    atomic(folder / "metrics.json", json.dumps(report, indent=2, ensure_ascii=False))
    with (folder / "report.csv").open("w", newline="", encoding="utf-8-sig") as file:
        writer = csv.writer(file)
        writer.writerow(["metric", "value", "n"])
        for name, value in report["metrics"].items():
            writer.writerow([name, value, report["counts"][name]])
        for name, timing in report["latency_ms"].items():
            for stat, value in timing.items():
                if stat != "n":
                    writer.writerow([name + "_ms." + stat, value, timing["n"]])
    print(folder, report["processed"], "/", len(selected))
    if stopped:
        print(stopped)
    return folder
