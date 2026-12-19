import argparse
from pathlib import Path

from rag.config import load
from rag.evaluation import run

parser = argparse.ArgumentParser()
parser.add_argument("--config")
parser.add_argument("--dataset", type=Path, default=Path("data/evaluation"))
parser.add_argument("--mode", choices=["retrieval", "generation"], default="retrieval")
parser.add_argument("--limit", type=int)
parser.add_argument("--resume", type=Path)
a = parser.parse_args()
run(load(a.config), a.dataset, a.mode, a.limit, a.resume)
