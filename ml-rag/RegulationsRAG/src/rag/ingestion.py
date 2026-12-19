import hashlib
import json
import re
from pathlib import Path
from urllib.parse import quote

import yaml

from .domain import Chunk, Document, Metadata, Snapshot


def rows(path):
    with Path(path).open(encoding="utf-8-sig") as file:
        for i, line in enumerate(file, 1):
            if line.strip():
                try:
                    yield json.loads(line)
                except ValueError as exc:
                    raise ValueError(f"{path}, строка {i}") from exc


def markdown(path, external=None):
    text = path.read_text("utf-8-sig")
    data = {}
    if text.startswith("---\n"):
        match = re.match(r"---\n(.*?)\n---[ \t]*(?:\n|$)", text, re.S)
        if not match:
            raise ValueError(f"Нет конца front matter — {path}")
        data = yaml.safe_load(match[1])
        if not isinstance(data, dict):
            raise ValueError(path)
        text = text[match.end():]
    if any(k in data for k in ("text", "content", "source_path")):
        raise ValueError(f"{path} — зарезервированные поля front matter")
    for k, v in (external or {}).items():
        if k in data and data[k] != v:
            raise ValueError(f"{path} — конфликт {k}")
        data[k] = v
    if "title" not in data and (heading := re.search(r"^# (.+)$", text, re.M)):
        data["title"] = heading[1]
    return Document(**data, text=text, source_path=path.name)


def pdf_document(path, metadata):
    """Require explicit applicability for PDF uploads. Reject scans, even in mixed PDFs."""
    from pypdf import PdfReader

    reader = PdfReader(str(path))
    pages = []
    for page in reader.pages:
        text = (page.extract_text() or "").strip()
        if not text:
            raise ValueError(f"{path} — требуется текстовый слой на каждой странице")
        pages.append(text)
    body = "\n\n".join(pages)
    # The supplied PDF export uses numbered headings and printed rule codes.
    body = re.sub(r"(?m)^(\d+\. [^\n]+)$", r"## \1", body)
    body = re.sub(r"(?m)^Код положения — ([A-Za-z0-9_-]+)\.$", r"Код положения — `\1`.", body)
    return Document(**metadata, text=body, source_path=path.name)


def read_document(src, metadata=None):
    if src.suffix.lower() == ".pdf":
        if metadata is None:
            metadata = json.loads(src.with_suffix(".json").read_text("utf-8-sig"))
        return pdf_document(src, metadata)
    return markdown(src, metadata)


def documents(path):
    path = Path(path)
    if path.is_file() and path.suffix == ".jsonl" and path.name != "metadata.jsonl":
        for row in rows(path):
            row.setdefault("source_path", path.name)
            yield Document.model_validate(row)
    elif path.is_file() and path.suffix.lower() in (".md", ".pdf"):
        yield read_document(path)
    elif (index := path if path.is_file() else path / "metadata.jsonl").is_file():
        for row in rows(index):
            rel = row.pop("path")
            src = (index.parent / rel).resolve()
            if not src.is_relative_to(index.parent.resolve()) or src.suffix.lower() not in (".md", ".pdf"):
                raise ValueError(rel)
            yield read_document(src, row).model_copy(update={"source_path": rel})
    elif path.is_dir():
        for src in sorted(path.rglob("*")):
            if not src.is_file() or src.suffix.lower() not in (".md", ".pdf"):
                continue
            yield read_document(src).model_copy(update={"source_path": src.relative_to(path).as_posix()})
    else:
        raise FileNotFoundError(path)


def sections(doc):
    stack, lines = [], []
    for line in doc.text.splitlines() + ["# END"]:
        heading = re.match(r"^(#{1,6})\s+(.+)$", line)
        if not heading:
            lines.append(line)
            continue
        body = "\n".join(lines).strip()
        if body and (not doc.rule_ids or stack):
            yield [h for _, h in stack], body
        lines = []
        depth = len(heading[1])
        stack = [(n, h) for n, h in stack if n < depth]
        if depth != 1 or heading[2] != doc.title:
            stack.append((depth, heading[2]))


def split(text, count, target, maximum, overlap=0):
    """Preserve paragraphs, list items and table rows before falling back to words."""
    while count(text) > maximum:
        low, high = 0, len(text)
        while high - low > 1:
            mid = (low + high) // 2
            if count(text[:mid]) <= maximum:
                low = mid
            else:
                high = mid
        if low <= 0 or not text[:low].strip():
            raise ValueError("Недостаточно места для одного символа")
        prefix = text[:low]
        end = low
        for sep in (r"\n\s*\n", r"\n", r"(?<=[.!?])\s+", r"\s+"):
            points = [m.end() for m in re.finditer(sep, prefix)
                      if not re.match(r"(?:Исключени|Примечани)", text[m.end():], re.I)]
            if points:
                end = min(points, key=lambda x: abs(x - low * target / maximum))
                break
        yield text[:end].strip()
        start = end
        if overlap and not any(line.lstrip().startswith("|") for line in prefix.splitlines()):
            for m in reversed(list(re.finditer(r"\s+", text[:end].rstrip()))):
                if count(text[m.end():end]) > overlap:
                    break
                start = m.end()
        text = text[start:].strip()
    if text:
        yield text


def settings(cfg):
    return dict(chunking=cfg.chunking.model_dump(), model=cfg.embedding.model,
                revision=cfg.embedding.revision, scope=cfg.scope)


def snapshot(path, cfg, count):
    chunks, parents, seen, published = {}, {}, set(), set()
    known_rules = set()
    c = cfg.chunking
    for doc in documents(path):
        key = (doc.document_id, doc.version)
        if key in seen or (doc.status == "published" and doc.document_id in published):
            raise ValueError(f"Повтор документа или публикации — {key}")
        seen.add(key)
        if doc.status == "published":
            published.add(doc.document_id)
        if cfg.scope == doc.status == "archived" and not doc.version:
            raise ValueError("Архивный документ должен иметь версию")
        if doc.status != ("draft" if cfg.scope == "offline_draft" else cfg.scope):
            continue
        meta = Metadata.model_validate(doc.model_dump(exclude={"text", "rule_ids"}))
        base = quote(doc.document_id, safe="") + ":" + quote(doc.version or "", safe="")
        codes = []
        parts = list(sections(doc))
        if not parts:
            raise ValueError(f"Нет разделов — {key}")
        for n, (headings, body) in enumerate(parts, 1):
            sid = f"{base}:section-{n}"
            rules = re.findall(r"^Код положения — `([^`]+)`\.", body, re.M)
            if len(rules) > 1:
                raise ValueError(f"Раздел с несколькими кодами нужно разделить — {sid}")
            if any((doc.version, code) in known_rules for code in rules):
                raise ValueError(f"Дублирующийся код положения — {sid}")
            known_rules.update((doc.version, code) for code in rules)
            codes.extend(rules)
            prefix = " / ".join(x for x in [doc.title, doc.document_id, doc.receiver_name,
                                            doc.recipient_id, *headings] if x) + "\n"
            limit = c.child_max_tokens - count(prefix) - 2
            for j, parent in enumerate(split(body, count, c.parent_target_tokens, c.parent_max_tokens), 1):
                pid = f"{sid}:parent-{j}"
                parents[pid] = parent
                children = split(parent, count, min(c.child_target_tokens, limit), limit,
                                 min(c.child_overlap_tokens, max(0, limit // 3)))
                for k, child in enumerate(children, 1):
                    cid = f"{pid}:chunk-{k}"
                    if count(prefix + child) > c.child_max_tokens:
                        raise ValueError(f"Превышен размер чанка — {cid}")
                    chunks[cid] = Chunk(chunk_id=cid, parent_id=pid, section_id=sid,
                                        rule_ids=rules, chunk_index=k, section_path=headings,
                                        metadata=meta, text=child, retrieval_text=prefix + child)
        if doc.rule_ids is not None and doc.rule_ids != codes:
            raise ValueError(f"Коды положений не совпадают — {key}")
    digest = hashlib.sha256()
    for chunk in chunks.values():
        digest.update(chunk.model_dump_json().encode())
    digest.update(json.dumps(parents, sort_keys=True).encode())
    return Snapshot(chunks=chunks, parents=parents, fingerprint=digest.hexdigest(), settings=settings(cfg))
