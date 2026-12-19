from unittest.mock import Mock

import httpx
import pytest

from rag.config import Config
from rag.domain import Hit, Request
from rag.generation import Budget, Failure, Router, eligible
from rag.ingestion import snapshot
from rag.pipeline import assemble, expand

MODEL = {"id": "test/model:free", "context_length": 10000,
         "pricing": {"prompt": "0", "completion": "0", "request": "0"},
         "architecture": {"input_modalities": ["text"], "output_modalities": ["text"]},
         "supported_parameters": ["structured_outputs"]}
VALID = '{"status":"answered","answer":"Да [S1]","recommendations":[],"warnings":[],"missing_information":[]}'


@pytest.fixture
def setup(tmp_path, monkeypatch):
    monkeypatch.setenv("OPENROUTER_API_KEY", "dummy")
    monkeypatch.setattr("rag.generation.time.sleep", lambda _: None)
    cfg = Config(directory=tmp_path, generation=dict(model=MODEL["id"], daily_request_budget=3))
    req = Request(query="test")
    p = tmp_path / "d.jsonl"
    p.write_text('{"title":"T","document_id":"D","text":"Текст"}', encoding="utf-8")
    data = snapshot(p, cfg, len)
    ctx = assemble(cfg, req, expand(data, [Hit(chunk_id=next(iter(data.chunks)))], False))
    post = Mock()

    def handle(request):
        if request.method == "GET":
            return httpx.Response(200, json=dict(data=[MODEL]))
        assert b"json_schema" in request.content
        return post(request)

    client = httpx.Client(transport=httpx.MockTransport(handle), base_url="https://test/")
    return Router(cfg, client=client), req, ctx, post


def response(content=VALID, name=MODEL["id"]):
    return httpx.Response(200, json={"model": name, "choices": [
        {"message": {"content": content}, "finish_reason": "stop"}]})


def test_eligibility():
    assert eligible(MODEL)
    for price in ({}, {"prompt": "0"}, MODEL["pricing"] | {"image": "0.01"},
                  MODEL["pricing"] | {"extra": None}, MODEL["pricing"] | {"request": "-1"}):
        assert not eligible(MODEL | {"pricing": price})
    assert not eligible(MODEL | {"id": "openrouter/auto"})


def test_budget_cache(setup):
    r, req, sources, post = setup
    post.side_effect = [httpx.Response(429, headers={"Retry-After": "1"}), httpx.Response(503), response()]
    assert not r.generate(req, sources)["cache_hit"]
    assert r.generate(req, sources)["cache_hit"]
    sources[0].text = "другой текст"
    with pytest.raises(Budget):
        r.generate(req, sources)
    assert post.call_count == 3


@pytest.mark.parametrize("reply", [response("abc"), response(VALID.replace("S1", "S2")),
                                   response(name="unverified"), httpx.Response(401),
                                   response(VALID.replace("answered", "conflicting_sources")),
                                   response(VALID.replace("[S1]", "")), response("{}")])
def test_bad_replies(setup, reply):
    r, req, sources, post = setup
    post.return_value = reply
    with pytest.raises(Failure):
        r.generate(req, sources)
    assert post.call_count == 1
    post.return_value = response()
    assert not r.generate(req, sources)["cache_hit"]


def test_no_paid_request(setup):
    r, req, sources, post = setup
    r.cfg.model = "openrouter/auto"
    with pytest.raises(Failure):
        r.generate(req, sources)
    post.assert_not_called()


def test_generation_evaluation(setup):
    from rag.evaluation import evaluate_one
    from rag.pipeline import Pipeline
    from rag.retrieval import BM25Index
    router, req, sources, post = setup
    cfg = Config(directory=router.ledger.path.parent,
                 retrieval=dict(dense_enabled=False), fusion=dict(enabled=False),
                 reranking=dict(enabled=False))
    data = snapshot(cfg.directory / "d.jsonl", cfg, len)
    service = Pipeline(cfg, data, sparse=BM25Index(data.chunks, cfg.bm25), generator=router)
    row = dict(query="Текст", query_id="q", labels={"document": {"D": 1}})
    post.return_value = response(VALID.replace("S1", "S7"))
    assert evaluate_one(service, row, True)["metrics"]["generation.citation_validity"] == 0
    post.return_value = response()
    assert evaluate_one(service, row, True)["metrics"]["generation.document.citation_recall"] == 1
