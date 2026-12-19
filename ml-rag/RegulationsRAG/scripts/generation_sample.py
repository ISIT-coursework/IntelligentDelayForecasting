"""Explicit, fixed-model generation run, independent of startup."""
import argparse
import json
from pathlib import Path

from rag.config import load
from rag.evaluation import run
from rag.generation import Router, eligible

parser = argparse.ArgumentParser()
parser.add_argument("--model", required=True)
parser.add_argument("--resume", type=Path)
args = parser.parse_args()
cfg = load("configs/experiments/B6.yaml")
if not args.model.endswith(":free"):
    parser.error("Нужен ID фиксированной бесплатной модели с суффиксом :free")
cfg.generation.model = args.model
router = Router(cfg)
if not router.env.openrouter_api_key.get_secret_value():
    parser.error("Укажите OPENROUTER_API_KEY")
if not any(eligible(m) and m["id"] == args.model for m in router.catalog()):
    parser.error("Каталог не подтвердил нулевую стоимость модели")
folder = run(cfg, Path("data/evaluation"), "generation", limit=20, resume=args.resume)
report = json.loads((folder/"metrics.json").read_text("utf-8"))
if report["stopped"]:
    raise SystemExit(f"Остановка. Для продолжения укажите --resume {folder}")
