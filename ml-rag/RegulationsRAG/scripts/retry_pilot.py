"""Start a separate pilot after a 429 with no saved predictions."""
import argparse
import json
from pathlib import Path

import yaml


def failed_model(folder):
    report = json.loads((folder / "metrics.json").read_text(encoding="utf-8"))
    if (report.get("experiment_id") != "B6_full" or report.get("planned") != 20
            or report.get("stopped") != "OpenRouter HTTP 429" or report.get("processed") != 0
            or (folder / "predictions.jsonl").stat().st_size != 0):
        raise ValueError("Смена модели возможна только после HTTP 429 при 0/20. "
                         "Для продолжения используйте --pilot.")
    saved = yaml.safe_load((folder / "config.yaml").read_text(encoding="utf-8"))
    if saved["mode"] != "generation":
        raise ValueError("Ожидался прогон генерации")
    return saved["config"]["generation"]["model"]


def retry(marker, cfg, router, eligible, run, atomic, select_model, review, requested=None):
    if not marker.exists():
        raise ValueError("Нет незавершённого пилота. Для нового запуска используйте --pilot.")
    previous = Path(marker.read_text(encoding="utf-8").strip())
    old = failed_model(previous)
    if requested == old:
        raise ValueError("Для повтора на той же модели используйте --pilot.")
    candidates = [m for m in router.catalog() if m.get("id") != old]
    model = select_model(candidates, cfg.context.max_context_tokens, requested, eligible)
    cfg.generation.model = model
    print(f"Предыдущий прогон {previous} ({old}) сохранён. Новая модель {model}", flush=True)

    def remember(path):
        atomic(path / "previous_run.txt", str(previous))
        atomic(marker, str(path))

    dataset = Path("data/evaluation")
    folder = run(cfg, dataset, "generation", limit=20, on_start=remember)
    report = json.loads((folder / "metrics.json").read_text(encoding="utf-8"))
    if report["stopped"] or report["processed"] != 20:
        if report["stopped"] == "OpenRouter HTTP 429":
            raise SystemExit(f"Повторный HTTP 429 ({report['processed']}/20). Проверьте квоту "
                             "OpenRouter и дождитесь снятия ограничения. Продолжение через --pilot.")
        raise SystemExit(f"Остановка в {folder}. Для продолжения используйте --pilot.")
    print(review(folder, dataset))
    marker.unlink(missing_ok=True)
    print(folder / "review.csv")


def main():
    from full_pilot import review, select_model
    from rag.config import load
    from rag.evaluation import run
    from rag.generation import Failure, Router, eligible
    from rag.storage import atomic

    parser = argparse.ArgumentParser()
    parser.add_argument("--model")
    args = parser.parse_args()
    cfg = load("configs/B6_full.yaml")
    router = Router(cfg)
    if not router.env.openrouter_api_key.get_secret_value():
        parser.error("Укажите OPENROUTER_API_KEY")
    try:
        retry(Path("results/active_full_pilot.txt"), cfg, router, eligible, run, atomic,
              select_model, review, args.model)
    except (ValueError, Failure, OSError) as exc:
        raise SystemExit(str(exc)) from exc


if __name__ == "__main__":
    main()
