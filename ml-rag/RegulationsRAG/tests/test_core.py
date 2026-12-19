import json
from pathlib import Path

import pytest
from pydantic import ValidationError

from rag.config import Config, load
from rag.domain import Filters, Hit, Metadata, Request
from rag.evaluation import dataset, metrics, request, run
from rag.ingestion import markdown, snapshot
from rag.models import counter
from rag.pipeline import assemble, expand
from rag.retrieval import BM25Index, applicable, rrf, terms
from rag.storage import atomic, index_path, point_id


def test_front(tmp_path):
    p = tmp_path / "x.md"
    p.write_text("---\ndocument_id: D\neffective_from: 2026-03-01\n---\n# T\n## A\nТекст", encoding="utf-8")
    assert markdown(p).effective_from.month == 3
    for invalid in ("2026-02-31", "2026-03-03\neffective_to: 2025-01-01"):
        p.write_text(p.read_text("utf-8").replace("2026-03-01", invalid), encoding="utf-8")
        with pytest.raises(ValueError):
            markdown(p)
        p.write_text("---\ndocument_id: D\neffective_from: 2026-03-01\n---\n# T\n## A\nТекст", encoding="utf-8")
    p.write_text("---\ndocument_id: D\n# T", encoding="utf-8")
    with pytest.raises(ValueError):
        markdown(p)


def test_chunking(tmp_path):
    cfg = Config(chunking=dict(child_target_tokens=45, child_max_tokens=70, child_overlap_tokens=5,
                              parent_target_tokens=200, parent_max_tokens=280))
    src = tmp_path / "d.jsonl"
    row = json.dumps(dict(document_id="D", title="T", content=(
        "## A\n1. Правило\n- Пункт\n### B\n" + "| 1 | ряд |\n" * 25 + "Примечание: текст")))
    src.write_text(row, encoding="utf-8")
    data = snapshot(src, cfg, len)
    assert data == snapshot(src, cfg, len)
    assert len(data.parents) >= 3
    assert len(data.chunks) > len(data.parents)
    for c in data.chunks.values():
        assert c.text in data.parents[c.parent_id]
        assert len(c.retrieval_text) <= 70
        assert point_id(c.chunk_id) == point_id(c.chunk_id)
        if "ряд" in c.text:
            assert c.section_path == ["A", "B"]
            assert all(line.count("|") == 3 for line in c.text.splitlines() if "|" in line)
    src.write_text(row + "\n" + row, encoding="utf-8")
    with pytest.raises(ValueError):
        snapshot(src, cfg, len)
    src.write_text("", encoding="utf-8")
    assert not snapshot(src, cfg, len).chunks


def test_large_word(tmp_path):
    p = tmp_path / "d.jsonl"
    p.write_text(json.dumps(dict(document_id="D", title="T", text="а"*7000)), encoding="utf-8")
    s = snapshot(p, Config(), len)
    assert sum(len(c.text) for c in s.chunks.values()) == 7000


def test_filtering():
    m = Metadata(document_id="D", title="T", effective_from="2025-12-01", effective_to="2026-01-01")
    f = Filters(recipient_id="R", as_of="2026-01-01", region="x")
    assert applicable(m, f)
    assert applicable(m, Filters())
    assert not applicable(m, Filters(version="1"))
    assert not applicable(m, Filters(as_of="2026-01-02"))
    assert not applicable(m, Filters(effective_to="2025-11-30"))
    assert not applicable(m.model_copy(update={"recipient_id": "W"}), f)
    assert not applicable(m.model_copy(update={"region": "y"}), f)
    r = Request(query="q", shipment_context=dict(receiver_id="R", planned_eta="2026-01-01T00:00:00+03:00"))
    assert r.effective().as_of == f.as_of and r.effective().recipient_id == "R"
    with pytest.raises(ValidationError):
        Request(query="q", filters=dict(region="x"), shipment_context=dict(region="y"))
    with pytest.raises(ValidationError):
        Request(query="  ")


def test_fusion():
    a, b = Hit(chunk_id="a", dense_score=.5), Hit(chunk_id="b", sparse_score=82)
    results = rrf([a, b], [b, a])
    assert [h.chunk_id for h in results] == ["a", "b"]
    assert results[0].rrf_score == pytest.approx(1/61 + 1/62)
    assert results[0].dense_rank == 1 and results[0].sparse_rank == 2
    assert rrf([a, a], [])[0].rrf_score == 1/61
    assert rrf([], []) == []


def test_metrics():
    m = metrics(["a", "a", "b"], {"a": 1, "b": 3})
    assert m["recall@1"] == .5 and m["hit_rate@1"] == 1
    assert m["precision@5"] == .4 and m["ndcg@5"] < 1
    assert metrics(["x", "z"], {"z": 1})["mrr@10"] == .5
    assert not metrics(["a"], {})


def test_context(tmp_path):
    p = tmp_path / "d.jsonl"
    p.write_text(json.dumps(dict(document_id="D", title="T", text="строка "*185)), encoding="utf-8")
    cfg = Config(context=dict(parent_expansion=True, max_context_tokens=10000))
    s = snapshot(p, cfg, len)
    hits = [Hit(chunk_id=i) for i in s.chunks]
    groups = expand(s, hits, True)
    assert len(hits) > 1 and len(groups) == 1
    assert len(expand(s, hits, False)) == len(hits)
    req = Request(query="q")
    sources = assemble(cfg, req, groups)
    assert len(sources) == 1 and len(sources[0].chunk_ids) == len(hits)
    cfg.context.max_context_tokens = 5000
    assert assemble(cfg, req, groups)[0].text == next(iter(s.chunks.values())).text
    cfg.context.max_context_tokens = 50
    assert not assemble(cfg, req, groups)


def test_experiments():
    for i in range(7):
        assert load(f"configs/experiments/B{i}.yaml").experiment_id == f"B{i}"
    with pytest.raises(ValidationError):
        Config(retrieval={"dense_enabled": False})
    with pytest.raises(ValidationError):
        Config(generation={"free_only": False})


def test_dataset_and_resume(tmp_path):
    cfg = load("configs/offline.yaml")
    cfg.directory = tmp_path
    data = snapshot("data/raw", cfg, counter(cfg))
    assert len(data.parents) == 348
    assert terms("НЕ 15 WH-001 Ёж 42B") == ["не", "15", "wh-001", "еж", "42b"]
    assert not BM25Index(data.chunks, cfg.bm25).retrieve("nonexistent", 5, set(data.chunks))
    atomic(index_path(cfg), data.model_dump_json())
    path = Path("data/evaluation")
    records = dataset(path, data)
    assert len(records) == 300 and sum(bool(r["labels"]) for r in records) == 240
    assert "reference_answer" not in request(records[0]).model_dump()
    folder = run(cfg, path, "retrieval", limit=3, results=tmp_path)
    run(cfg, path, "retrieval", limit=3, resume=folder)
    assert len((folder / "predictions.jsonl").read_text("utf-8").splitlines()) == 3
    with pytest.raises(ValueError):
        run(cfg, path, "retrieval", limit=5, resume=folder)


def test_controls():
    cfg = load("configs/controls.yaml")
    data = snapshot("data/controls/documents.jsonl", cfg, counter(cfg))
    cases = dataset(Path("data/controls/queries.jsonl"), data)
    for row in cases:
        f = request(row).effective()
        found = {c.metadata.document_id for c in data.chunks.values() if applicable(c.metadata, f)}
        assert found == set(row["relevant_document_ids"])


def test_status_scope(tmp_path):
    p = tmp_path / "docs.jsonl"
    row = dict(document_id="D", title="T", text="Текст")
    for status in ("draft", "archived"):
        p.write_text(json.dumps(row | {"status": status}), encoding="utf-8")
        assert not snapshot(p, Config(), len).chunks
    p.write_text("\n".join(json.dumps(row | {"version": v}) for v in ("1", "2")), encoding="utf-8")
    with pytest.raises(ValueError):
        snapshot(p, Config(), len)


def test_empty_index_no_generation(tmp_path):
    from unittest.mock import Mock
    from rag.pipeline import Pipeline
    cfg = load("configs/offline.yaml")
    data = snapshot(tmp_path, cfg, len)
    mock = Mock()
    p = Pipeline(cfg, data, sparse=BM25Index(data.chunks, cfg.bm25), generator=mock)
    assert p.run(Request(query="q"), answer=True)["status"] == "insufficient_context"
    mock.generate.assert_not_called()


def test_archive_isolation():
    from rag.pipeline import Pipeline
    pair = Path("data/controls/versions.jsonl")
    cfg = load("configs/archive.yaml")
    archive = snapshot(pair, cfg, counter(cfg))
    normal = snapshot(pair, load("configs/controls.yaml"), counter(cfg))
    assert [c.metadata.version for c in normal.chunks.values()] == ["2.0"]
    assert [c.metadata.version for c in archive.chunks.values()] == ["1.0"]
    service = Pipeline(cfg, archive, sparse=BM25Index(archive.chunks, cfg.bm25))
    with pytest.raises(ValueError):
        service.run(Request(query="приёмка"))
    for ver, date, expected in [("1.0", "2025-12-31", 1), ("1.0", "2026-01-01", 0), ("2.0", None, 0)]:
        res = service.run(Request(query="окно", filters={"version": ver, "as_of": date}))
        assert len(res["hits"]) == expected


def test_pdf_roundtrip():
    pytest.importorskip("pypdf")
    cfg = load("configs/offline.yaml")
    pdf = snapshot("data/pdf", cfg, counter(cfg))
    md = snapshot("data/raw", cfg, counter(cfg))
    assert {c.section_id: c.rule_ids for c in md.chunks.values()} == {
        c.section_id: c.rule_ids for c in pdf.chunks.values()}
