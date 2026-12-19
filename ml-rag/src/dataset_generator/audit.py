"""Offline checks for the Russian wording and references in the v1 draft corpus."""
import hashlib
import json
import re
from collections import Counter
from pathlib import Path

from dataset_generator.clauses import CHANNEL, RECIPIENT, REDELIVERY
from dataset_generator.documents import ROOT, TEMPLATES, check_sections, prepare

CORPUS = ROOT / "datasets/rag"


def read_rows(path):
    return [json.loads(line) for line in path.read_text("utf-8-sig").splitlines()]


def check_meaning(rule, text):
    """Conservative vocabulary checks. Unknown paraphrases require review."""
    code = rule["rule_id"].rsplit("-", 1)[1]
    action = rule["action"]
    params = rule["parameters"]
    values = [c["value"] for c in rule["conditions"]]
    text = text.lower()
    if re.search(r"\bне (?!менее\b|меньше[м]?\b|позднее\b|направлялось\b|получено\b|было\b)", text):
        raise ValueError(f"{rule['rule_id']} — проверить отрицание")
    on_time = "точно в (установленный срок|срок|момент его наступления)"
    patterns = []
    if "channel" in params:
        patterns.append(CHANNEL[params["channel"]])
        if sum(channel in text for channel in CHANNEL.values()) != 1:
            raise ValueError(f"{rule['rule_id']} — проверить канал")
    if "recipient" in params:
        patterns.append(RECIPIENT[params["recipient"]].replace("отдел ", "отдела? "))
    if action == "request_approval":
        patterns.append(r"запрос\w*.*согласован|инициировать.*согласован")
    elif action == "wait_until_open":
        patterns.append(r"(дождаться|ожидать).*открытия")
    elif action == "refuse_current_visit":
        patterns.extend(["отказ", "текущего визита"])
    if code in ("EARLY", "WINDOW"):
        patterns.append(fr"за {-values[0]} мин\w* до планового")
        if code == "WINDOW":
            patterns += ["обе .*границы включ", "без .*согласования",
                         fr"через {values[1]} мин\w* после планового" if values[1]
                         else "закрывается в (момент )?планов"]
        else:
            patterns.append("раньше|раннего|ранее")
    elif code in ("LATE", "EXPIRED"):
        patterns.append(fr"(?<!не )(более( чем на)?|превыша\w*) {values[0]} мин" if values[0]
                        else "позже планового")
        if len(values) == 2:
            patterns.append(fr"{values[1]} мин\w* после планового времени включительно")
    elif code in ("NOTICE", "URGENT"):
        patterns += ["перв", fr"за {-values[1]} мин\w* до планового",
                     fr"(?<!не )более( чем на)? {values[0]} мин" if values[0] else "позже|опоздан"]
        patterns += ([on_time, "не позднее"] if code == "NOTICE"
                     else ["после", "немедленно"])
    elif code == "REPEAT":
        patterns += [fr"не менее {values[-1]} мин", "подтверждение не получено|отсутств.*подтверждения",
                     "повторн.*(не направлял|не было)|отсутств.*повторн", "один раз|единожды|однократ"]
    elif code in ("REQUEST", "CLOSED"):
        patterns += [fr"(?<!не )мен(ьше\w*|ее) {values[0]}", fr"за {-values[-1]} мин\w* до планового"]
        patterns += [on_time, "подтвержден", "допускается"] if code == "REQUEST" else ["после", "отклон"]
    elif code == "LIMIT":
        patterns += [fr"не мен(ьше\w*|ее) {values[0]}", "отклон", "независимо|вне зависимости"]
    elif code == "REDELIVERY":
        patterns += ["отказ", REDELIVERY[action]]
    else:
        patterns += {"PENDING": ["до (момента )?подтверждения", "исходный план"],
                     "CONFIRMED": ["после подтверждения", "нов(ый|ого) план"],
                     "BLOCKED": ["отклон"]}[code]
    for pattern in patterns:
        if not re.search(pattern, text):
            raise ValueError(f"{rule['rule_id']} — проверить {pattern!r} в {text}")


def audit(root=CORPUS):
    rules = read_rows(root / "rules/rules.jsonl")
    profiles = read_rows(root / "rules/profiles.jsonl")
    names = {p["receiver_id"]: p["receiver_name"] for p in profiles}
    docs = prepare(names, rules, names)
    index = {r["rule_id"]: r for r in rules}
    metadata = read_rows(root / "metadata.jsonl")
    summary = json.loads((root / "rules/manifest.json").read_text())
    manifest = json.loads((root / "manifest.json").read_text())
    if (len(names) != len(profiles) or len(index) != len(rules)
            or any(r["document_id"] != f'{r["receiver_id"]}-{r["category"].upper()}'
                   or not r["rule_id"].startswith(r["document_id"] + "-")
                   or not r["synthetic_policy"] for r in rules)
            or len(docs) != len(names) * 3 or len(metadata) != len(docs)
            or summary != dict(seed=manifest["seed"], documents=len(docs),
                               rules=len(rules), receivers=len(names))
            or manifest["documents"] != len(docs)):
        raise ValueError("Расхождение количества записей или seed")
    paths = {f"regulations/{key}.md" for key in docs}
    if (paths != {m["path"] for m in metadata}
            or paths != {p.relative_to(root).as_posix() for p in (root / "regulations").glob("*.md")}):
        raise ValueError("Состав файлов не совпадает с индексом")
    digest = hashlib.sha256()
    for data in (rules, metadata, manifest):
        digest.update(json.dumps(data, sort_keys=True).encode())
    template = TEMPLATES.get_template("document.md.jinja2")
    seen = []
    for row in metadata:
        doc = docs[Path(row["path"]).stem]
        if (any(doc[k] != row[k] for k in ("receiver_id", "version", "category", "document_id"))
                or row["receiver_name"] != doc["name"] or not row["synthetic_policy"]
                or row["status"] != "draft" or row["valid_from"] or row["valid_to"]
                or row["rule_ids"] != [s["rule_id"] for s in doc["sections"]]):
            raise ValueError(row["path"])
        md = (root / row["path"]).read_text("utf-8")
        digest.update(md.encode())
        pairs = re.findall(r"^## [^\n]+\n\n([^\n]+)\n\nКод положения — `([^`]+)`\.$", md, re.M)
        sections = check_sections(doc, "\n".join(f"[{key}] {body}" for body, key in pairs))
        if md.strip() != template.render(**{**doc, "sections": sections}).strip():
            raise ValueError(row["path"])
        for body, key in pairs:
            check_meaning(index[key], body)
            seen.append(key)
    if Counter(seen) != Counter(index.keys()):
        raise ValueError("Нарушено покрытие правил")
    return rules, dict(corpus_sha256=digest.hexdigest(), **summary)


if __name__ == "__main__":
    print(audit()[1])
