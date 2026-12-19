"""Prepare and render versioned, synthetic receiving regulations."""
import argparse
import asyncio
import hashlib
import json
import logging
import re
import sys
from collections import defaultdict
from dataclasses import asdict
from pathlib import Path

from jinja2 import Environment, FileSystemLoader, StrictUndefined

from dataset_generator.batch import SYSTEM, atomic_write, run_batch
from dataset_generator.clauses import TITLES, clause
from dataset_generator.openrouter import RequestError, Settings, connect

ROOT = Path(__file__).resolve().parents[2]
PILOT = ("ALLEXCHE45", "CMHEXPUNMB")
TEMPLATES = Environment(loader=FileSystemLoader(ROOT / "prompts"), undefined=StrictUndefined)


def read_source(folder):
    from dataset_generator.models import Manifest, ReceiverProfile, Rule
    from dataset_generator.rules import compile_rules

    def load(filename, model):
        with (folder / filename).open(encoding="utf-8-sig") as file:
            return [model.model_validate_json(line) for line in file]

    manifest = Manifest.model_validate_json((folder / "manifest.json").read_bytes())
    profiles = load("profiles.jsonl", ReceiverProfile)
    rules = load("rules.jsonl", Rule)
    names = {p.receiver_id: p.receiver_name for p in profiles}
    expected = {r.rule_id: r for p in profiles for r in compile_rules(p)}
    if (len(names) != len(profiles) or len(names) != manifest.receivers
            or len(rules) != manifest.rules or len(expected) != len(rules)
            or len({r.document_id for r in rules}) != manifest.documents
            or expected != {r.rule_id: r for r in rules}):
        raise ValueError("Профили, правила и manifest не согласованы")
    return names, [r.model_dump() for r in rules], manifest.seed


def prepare(names, rules, receivers):
    missing = set(receivers) - names.keys()
    if missing:
        raise ValueError(f"Нет профилей для {sorted(missing)}")
    groups = defaultdict(list)
    for rule in rules:
        if rule["receiver_id"] in receivers:
            groups[(rule["document_id"], rule["version"])].append(rule)
    docs = {}
    for (doc_id, version), group in groups.items():
        first = group[0]
        rid, category = first["receiver_id"], first["category"]
        sections = []
        for rule in group:
            heading, text = clause(rule)
            sections.append(dict(rule_id=rule["rule_id"], heading=heading, text=text))
        docs[f"{doc_id}-v{version}"] = dict(
            document_id=doc_id, version=version, category=category, title=TITLES[category],
            receiver_id=rid, name=names[rid], sections=sections)
    return docs


def tasks_for(docs):
    template = TEMPLATES.get_template("regulation.jinja2")
    return [{"id": key, "prompt": template.render(**doc)} for key, doc in docs.items()]


def check_sections(doc, text):
    lines = text.strip().splitlines()
    if len(lines) != len(doc["sections"]):
        raise ValueError(f"Неполный набор положений в {doc['document_id']}")
    sections = []
    for line, item in zip(lines, doc["sections"]):
        prefix = f"[{item['rule_id']}] "
        body = line.removeprefix(prefix).strip()
        if not line.startswith(prefix):
            raise ValueError(f"Ожидался код {prefix}в начале строки")
        if not re.search("[А-Яа-яЁё]", body) or "[" in body or "]" in body:
            raise ValueError(f"Нужен русский текст без дополнительных скобок в {item['rule_id']}")
        expected = re.findall(r"\d+", item["text"])
        actual = re.findall(r"[-−+]?\d+", body)
        if actual != expected:
            raise ValueError(f"{item['rule_id']} — ожидались числа {expected}, получены {actual}")
        sections.append({**item, "text": body})
    return sections


def jsonl(rows):
    return "".join(json.dumps(row, ensure_ascii=False) + "\n" for row in rows)


def edit_wording(text):
    """Reviewed fixes for recurrent Nemotron phrases, leaving API caches intact."""
    for original, revised in (
        ("прогнозе позднего прибытия", "прогнозе прибытия позже планового времени"),
        ("прогнозе опоздания прибытия", "прогнозе прибытия позже планового времени"),
        ("прогнозе опоздания срок", "прогнозе прибытия позже планового времени срок"),
        ("точно в него", "точно в срок"),
        ("подлежит отклонению", "следует отклонить"),
        ("приёмка груза подлежит отказу", "в приёмке груза следует отказать"),
        ("приёмка в рамках текущего визита подлежит отказу",
         "в приёмке в рамках текущего визита следует отказать"),
        ("доставку в течение текущего дня", "доставку на тот же день"),
        ("доставку в тот же", "доставку на тот же"),
        ("на тот же календарный день", "на тот же день"),
        ("после наступления срока, наступающего", "после срока, наступающего"),
        ("после наступления срока, который наступает", "после срока, который наступает"),
    ):
        text = text.replace(original, revised)
    return text


def export(out, docs, seed, tasks, settings=None):
    template = TEMPLATES.get_template("document.md.jinja2")
    metadata = []
    for key, doc in docs.items():
        path = Path("regulations") / f"{key}.md"
        rendered = template.render(**doc).strip()
        atomic_write(out / path, (edit_wording(rendered) if settings else rendered) + "\n")
        metadata.append(dict(
            document_id=doc["document_id"], version=doc["version"], category=doc["category"],
            receiver_id=doc["receiver_id"], receiver_name=doc["name"], synthetic_policy=True,
            status="draft", valid_from=None, valid_to=None, path=path.as_posix(),
            rule_ids=[s["rule_id"] for s in doc["sections"]]))
    atomic_write(out / "metadata.jsonl", jsonl(metadata))
    hashes = {name: hashlib.sha256((ROOT / "prompts" / name).read_bytes()).hexdigest()
              for name in ("regulation.jinja2", "document.md.jinja2")}
    hashes["system"] = hashlib.sha256(SYSTEM.encode()).hexdigest()
    manifest = dict(seed=seed, documents=len(docs), mode="openrouter" if settings else "preview",
                    generation=asdict(settings) if settings else None, template_sha256=hashes,
                    prompts_sha256=hashlib.sha256(jsonl(tasks).encode()).hexdigest())
    if settings:
        manifest["wording_revision"] = 1
    atomic_write(out / "manifest.json", json.dumps(manifest, indent=2, ensure_ascii=False) + "\n")


async def generate_documents(client, docs, cache):
    def validate(key, text):
        check_sections(docs[key], text)

    hint = ("Заново верни всю партию. Для каждого положения сохрани [ID] и пробел, "
            "затем все числа цифрами в исходном порядке. Не заменяй числа словами.")
    rows = await run_batch(client, tasks_for(docs), cache, validate=validate, retry_hint=hint)
    return {row["id"]: {**docs[row["id"]], "sections": check_sections(docs[row["id"]], row["text"])}
            for row in rows}


async def main():
    parser = argparse.ArgumentParser(description="Синтетические регламенты получателей")
    parser.add_argument("--source", type=Path, default=ROOT / "datasets/rag/rules")
    parser.add_argument("--output", type=Path)
    parser.add_argument("--config", type=Path, default=ROOT / "configs/generation.yaml")
    parser.add_argument("--cache", type=Path, default=ROOT / ".cache/regulations")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--all", action="store_true", help="все получатели")
    mode.add_argument("--receiver", action="append", help="customerID, можно указать несколько раз")
    parser.add_argument("--preview", action="store_true", help="шаблонные тексты без API")
    args = parser.parse_args()
    names, rules, seed = read_source(args.source)
    docs = prepare(names, rules, names if args.all else args.receiver or PILOT)
    target = "preview" if args.preview else ("rag" if args.all else "pilot")
    out = args.output or ROOT / "datasets" / target
    if out.resolve() == args.source.resolve():
        parser.error("Нельзя перезаписывать manifest исходных правил")
    stale = {p.stem for p in (out / "regulations").glob("*.md")} - docs.keys()
    if stale:
        parser.error("В каталоге есть другие регламенты. Выберите отдельный --output")
    tasks = tasks_for(docs)
    cfg = None
    if args.preview:
        atomic_write(out / "prompts.jsonl", jsonl(tasks))
    else:
        cfg = Settings.load(args.config)
        async with connect(cfg) as client:
            docs = await generate_documents(client, docs, args.cache)
    export(out, docs, seed, tasks, cfg)
    print(f"Документов — {len(docs)}. Каталог — {out}")


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    try:
        asyncio.run(main())
    except* (RequestError, ValueError, OSError) as errors:
        for error in errors.exceptions:
            logging.error("%s", error)
        logging.error("Проверенные партии сохранены. Для продолжения повторите команду.")
        sys.exit(1)
