"""Export generation results with gold and cited text for human review."""
import argparse
import csv
from pathlib import Path

from rag.ingestion import rows

parser = argparse.ArgumentParser()
parser.add_argument("run", type=Path)
folder = parser.parse_args().run
with (folder / "review.csv").open("x", encoding="utf-8-sig", newline="") as f:
    writer = csv.writer(f)
    writer.writerow(["query_id", "question", "expected", "status", "answer", "sources",
                     "answer_correct_0_1", "supported_0_1", "comment"])
    for row in rows(folder / "predictions.jsonl"):
        sources = "\n".join(f"[{s['citation_id']}] {s['document_id']} {s['version']} {s['text']}"
                            for s in row.get("sources", []))
        values = [row['query_id'], row['query'], row.get('reference_answer') or "",
                  row['status'], row.get('answer', row.get('error', '')), sources]
        writer.writerow([("'" if s.lstrip().startswith(("=", "+", "-", "@")) else "")+s for s in values]
                        + ["", "", ""])
