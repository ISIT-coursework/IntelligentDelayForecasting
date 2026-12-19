"""Generate on five receivers absent from the pilot, with one checkpoint per model."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
from random import Random


def split(root, out):
    with (root / "research/pilot-v2/review.csv").open(encoding="utf-8-sig") as file:
        pilot = list(csv.DictReader(file))
    data = root / "data/evaluation"
    queries = [json.loads(line) for line in (data / "queries.jsonl").read_text("utf-8").splitlines()]
    owners = {r["query_id"]: r["context"]["receiver_id"] for r in queries}
    excluded = {owners[row["query_id"]] for row in pilot}
    if len(pilot) != 20 or len(owners) != 300:
        raise ValueError("Unexpected benchmark size")
    selected = sorted(Random(42).sample(sorted(set(owners.values()) - excluded), 5))
    ids = {key for key, owner in owners.items() if owner in selected}
    if len(ids) != 50:
        raise ValueError("Expected 50 holdout questions")
    out.mkdir(parents=True, exist_ok=True)
    for name in ("queries", "answers", "qrels"):
        path = data / f"{name}.jsonl"
        lines = [line for line in path.read_text("utf-8").splitlines() if json.loads(line)["query_id"] in ids]
        (out / path.name).write_bytes(("\n".join(lines) + "\n").encode())
    return selected


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--model")
    parser.add_argument("--prepare", action="store_true")
    args = parser.parse_args()
    dataset = Path("data/evaluation/holdout")
    if args.prepare:
        print(split(Path("."), dataset))
        return
    if not args.model or not args.model.endswith(":free"):
        parser.error("Укажите --model с точным ID бесплатной модели")
    from full_pilot import review, select_model
    from rag.config import load
    from rag.evaluation import run
    from rag.generation import Router, eligible
    from rag.storage import atomic

    cfg = load("configs/B6_full.yaml")
    cfg.experiment_id = "B6_holdout"
    cfg.generation.prompt_version = "3"
    router = Router(cfg)
    if not router.env.openrouter_api_key.get_secret_value():
        parser.error("Укажите OPENROUTER_API_KEY")
    marker = Path("results/B6_holdout") / (hashlib.sha256(args.model.encode()).hexdigest() + ".txt")
    folder = Path(marker.read_text("utf-8").strip()) if marker.exists() else None
    if folder and (folder / "metrics.json").exists():
        report = json.loads((folder / "metrics.json").read_text("utf-8"))
        if report["processed"] == 50 and not report["stopped"]:
            print("Завершённый прогон", folder, review(folder, dataset))
            return
    cfg.generation.model = select_model(router.catalog(), cfg.context.max_context_tokens, args.model, eligible)
    folder = run(cfg, dataset, "generation", limit=50, resume=folder,
                 on_start=lambda path: atomic(marker, str(path)))
    report = json.loads((folder / "metrics.json").read_text("utf-8"))
    if report["stopped"] or report["processed"] != 50:
        raise SystemExit(f"Сохранено в {folder}. Проверьте причину остановки перед повтором команды.")
    print(folder, review(folder, dataset))


if __name__ == "__main__":
    main()
