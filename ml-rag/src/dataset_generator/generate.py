import argparse
import csv
import json
from pathlib import Path

from dataset_generator.models import Manifest
from dataset_generator.rules import CATEGORIES, compile_rules, make_profile

ROOT = Path(__file__).resolve().parents[2]


def generate(source, output, seed):
    with source.open(encoding="utf-8-sig", newline="") as file:
        customers = sorted((row["customerID"].strip(), row["customerNameCode"].strip())
                           for row in csv.DictReader(file))
    if not customers or len({key for key, _ in customers}) != len(customers):
        raise ValueError("Справочник пуст или содержит повторяющиеся customerID")

    profiles, rules = [], []
    for key, name in customers:
        profile = make_profile(key, name, seed)
        profiles.append(profile)
        rules.extend(compile_rules(profile))

    ids = {rule.rule_id: rule.document_id for rule in rules}
    docs = {rule.document_id for rule in rules}
    if len(ids) != len(rules) or len(docs) != len(customers) * len(CATEGORIES):
        raise ValueError("Нарушена уникальность правил или число документов")
    for rule in rules:
        if any(ids.get(ref) != rule.document_id for ref in rule.exceptions):
            raise ValueError(f"Некорректная ссылка в {rule.rule_id}")
    summary = Manifest(seed=seed, receivers=len(profiles), documents=len(docs), rules=len(rules))

    output.mkdir(parents=True, exist_ok=True)
    for filename, records in [("profiles.jsonl", profiles), ("rules.jsonl", rules)]:
        with (output / filename).open("w", encoding="utf-8", newline="\n") as file:
            for record in records:
                print(json.dumps(record.model_dump(exclude_none=True), ensure_ascii=False), file=file)
    (output / "manifest.json").write_text(summary.model_dump_json(indent=2) + "\n", encoding="utf-8")
    return summary.model_dump()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Синтетические правила приёмки")
    parser.add_argument("--source", type=Path, default=ROOT / "Data/customers_v2.csv")
    parser.add_argument("--output", type=Path, default=ROOT / "datasets/rag/rules")
    parser.add_argument("--seed", type=int, default=42)
    print(generate(**vars(parser.parse_args())))
