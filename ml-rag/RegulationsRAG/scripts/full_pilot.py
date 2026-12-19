"""One fixed free model per B6_full pilot, including resumed attempts."""
import argparse
import csv
import json
from pathlib import Path

import yaml


def select_model(catalog, limit, requested, eligible):
    candidates = [m for m in catalog if eligible(m) and m["id"].endswith(":free")
                  and m["context_length"] >= limit
                  and (not requested or requested == m["id"])]
    if not candidates:
        raise ValueError("Нет подтверждённой бесплатной модели с нужным размером контекста")
    return min(candidates, key=lambda m: (
        "structured_outputs" not in (m.get("supported_parameters") or []),
        not any(name in m["id"].lower() for name in ("glm", "nemotron")),
        m["id"]))["id"]


def read_rows(path):
    with path.open(encoding="utf-8-sig") as file:
        return {r["query_id"]: r for r in map(json.loads, file)}


def review(folder, dataset):
    queries = read_rows(dataset / "queries.jsonl")
    answers = read_rows(dataset / "answers.jsonl")
    predictions = read_rows(folder / "predictions.jsonl")
    totals = dict(processed=len(predictions), errors=0, answerable=0, answered=0,
                  full_citations=0, ambiguous=0, clarification_signal=0,
                  unanswerable=0, abstained=0, prompt_tokens=0, completion_tokens=0)
    rows = []
    for key, row in predictions.items():
        query, gold = queries[key], answers[key]
        ctx = query["context"]
        category = query["query_type"]
        status = row["status"]
        sources = row.get("sources", [])
        cited = {rule for s in sources if s["version"] == ctx["version"]
                 and s["document_id"] in gold["relevant_document_ids"]
                 for rule in s["rule_ids"]}
        missing = set(gold["relevant_rule_ids"]) - cited
        totals["errors"] += int(status == "generation_error")
        for field in ("prompt_tokens", "completion_tokens"):
            totals[field] += row.get("usage", {}).get(field, 0) or 0
        if gold["answerable"]:
            totals["answerable"] += 1
            totals["answered"] += int(status == "answered")
            totals["full_citations"] += int(status == "answered" and not missing)
        elif category == "ambiguous":
            totals["ambiguous"] += 1
            totals["clarification_signal"] += int(status == "insufficient_context"
                                                  and bool(row.get("missing_information")))
        else:
            totals["unanswerable"] += 1
            totals["abstained"] += int(status == "insufficient_context")
        evidence = "\n".join(f"[{s['citation_id']}] {s['document_id']} v{s['version']} {s['text']}"
                             for s in sources)
        values = [key, category, ctx["receiver_id"], query["query"], gold["answer"], status,
                  row.get("answer") or row.get("error", ""),
                  json.dumps(row.get("recommendations", []), ensure_ascii=False),
                  "\n".join(row.get("missing_information", [])), "\n".join(row.get("warnings", [])),
                  evidence, " ".join(sorted(missing))]
        rows.append([("'" if v.lstrip().startswith(("=", "+", "-", "@")) else "") + v
                     for v in values] + ["", "", ""])
    (folder / "pilot_summary.json").write_text(json.dumps(totals, indent=2), encoding="utf-8")
    if not (folder / "review.csv").exists():
        with (folder / "review.csv").open("x", encoding="utf-8-sig", newline="") as file:
            writer = csv.writer(file)
            writer.writerow(["query_id", "category", "receiver", "question", "expected", "status",
                             "answer", "recommendations", "missing_information", "warnings",
                             "cited_sources", "missing_rules", "correct_0_1", "supported_0_1", "comment"])
            writer.writerows(rows)
    return totals


def main():
    from rag.config import load
    from rag.evaluation import run
    from rag.generation import Router, eligible
    from rag.storage import atomic

    parser = argparse.ArgumentParser()
    parser.add_argument("--resume", type=Path)
    parser.add_argument("--model")
    args = parser.parse_args()
    cfg = load("configs/B6_full.yaml")
    router = Router(cfg)
    if not router.env.openrouter_api_key.get_secret_value():
        parser.error("Укажите OPENROUTER_API_KEY")
    marker = Path("results/active_full_pilot.txt")
    folder = args.resume
    if marker.exists():
        active = Path(marker.read_text(encoding="utf-8").strip())
        if folder and folder != active:
            parser.error(f"Уже есть незаконченный пилот {active}")
        folder = active
    requested = args.model
    if folder:
        saved = yaml.safe_load((folder / "config.yaml").read_text(encoding="utf-8"))
        pinned = saved["config"]["generation"]["model"]
        if requested and pinned != requested:
            parser.error(f"Продолжение требует модели {pinned}")
        requested = pinned
    cfg.generation.model = select_model(router.catalog(), cfg.context.max_context_tokens,
                                        requested, eligible)
    print("B6_full", cfg.generation.model, flush=True)
    dataset = Path("data/evaluation")
    folder = run(cfg, dataset, "generation", limit=20, resume=folder,
                 on_start=lambda path: atomic(marker, str(path)))
    report = json.loads((folder / "metrics.json").read_text(encoding="utf-8"))
    if report["stopped"] or report["processed"] != 20:
        raise SystemExit(f"Остановка в {folder}. Повторите команду для продолжения.")
    print(review(folder, dataset))
    marker.unlink(missing_ok=True)
    print(folder / "review.csv")


if __name__ == "__main__":
    main()
