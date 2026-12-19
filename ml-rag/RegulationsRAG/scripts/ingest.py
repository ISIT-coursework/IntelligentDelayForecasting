import argparse
from pathlib import Path

from rag.config import load
from rag.ingestion import snapshot
from rag.models import DenseEncoder, counter
from rag.storage import Store, atomic, index_path

parser = argparse.ArgumentParser(description="Синхронизация полного снимка корпуса")
parser.add_argument("--config")
parser.add_argument("--input", type=Path, default=Path("data/raw"))
parser.add_argument("--drop-index", metavar="COLLECTION")
args = parser.parse_args()
cfg = load(args.config)
if args.drop_index:
    if args.drop_index != cfg.collection:
        parser.error("Укажите точное имя коллекции")
    store = Store(cfg)
    if store.api.collection_exists(cfg.collection):
        store.api.delete_collection(cfg.collection)
    index_path(cfg).unlink(missing_ok=True)
else:
    data = snapshot(args.input, cfg, counter(cfg))
    if not data.chunks:
        parser.error("Нет документов для выбранного scope. Предыдущий индекс сохранён.")
    cfg.directory.mkdir(exist_ok=True, parents=True)
    if cfg.retrieval.dense_enabled:
        Store(cfg).sync(data, DenseEncoder(cfg))
    atomic(index_path(cfg), data.model_dump_json())
    print(f"Чанков — {len(data.chunks)}, родителей — {len(data.parents)}, SHA256 — {data.fingerprint}")
