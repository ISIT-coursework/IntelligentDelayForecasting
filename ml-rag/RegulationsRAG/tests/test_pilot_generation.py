"""Regression cases for incomplete and rejected B6_full outputs."""
from unittest.mock import Mock

import pytest

from rag.config import load
from rag.domain import Request
from rag.generation import InvalidAnswer, InvalidCitation, Router


@pytest.fixture
def router(tmp_path, monkeypatch):
    monkeypatch.setenv("OPENROUTER_API_KEY", "dummy")
    cfg = load("configs/B6_full.yaml")
    cfg.directory = tmp_path
    cfg.generation.model = "example/test:free"
    client = Router(cfg, client=Mock())
    client.catalog = Mock(return_value=[dict(
        id=cfg.generation.model, context_length=16384,
        architecture=dict(input_modalities=["text"], output_modalities=["text"]),
        pricing=dict(prompt="0", completion="0"), supported_parameters=["reasoning"])])
    return client


@pytest.mark.parametrize("reason,content", [("length", ""), ("stop", "invalid")])
def test_failure_metadata(router, reason, content):
    router.call = Mock(return_value=dict(model=router.cfg.model, usage=dict(completion_tokens=4096),
                       choices=[dict(finish_reason=reason, message=dict(content=content))]))
    with pytest.raises(InvalidAnswer) as caught:
        router.generate(Request(query="Тест"), [])
    assert caught.value.model == router.cfg.model
    assert caught.value.finish_reason == reason
    assert caught.value.usage["completion_tokens"] == 4096
    body = router.call.call_args.kwargs["json"]
    assert body["reasoning"] == {"effort": "low"}
    assert body["max_tokens"] == 4096


def test_abstention_and_invalid_reference(router):
    req = Request(query="Кто возмещает простой?")
    valid = ('{"status":"insufficient_context","answer":"Нет данных.",'
             '"recommendations":[],"warnings":[],"missing_information":["Условия оплаты"]}')
    router.call = Mock(side_effect=[
        dict(model=router.cfg.model, choices=[dict(finish_reason="stop", message=dict(content=text))])
        for text in [valid.replace("Нет данных.", "Нет данных [S99]."), valid]])
    with pytest.raises(InvalidCitation):
        router.generate(req, [])
    assert router.generate(req, [])["status"] == "insufficient_context"
