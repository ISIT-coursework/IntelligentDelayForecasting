import hashlib
import json
import logging
import random
import re
import sqlite3
import time
from decimal import Decimal, InvalidOperation
from email.utils import parsedate_to_datetime
from functools import lru_cache
from typing import Literal

import httpx
from jinja2 import Environment, FileSystemLoader, StrictUndefined
from pydantic import Field, ValidationError

from .config import Env, Spec
from .domain import Text

log = logging.getLogger(__name__)


class Failure(RuntimeError):
    def __init__(self, message, code=502):
        super().__init__(message)
        self.code = code


class InvalidAnswer(Failure):
    """An inference succeeded but returned an unusable answer."""


class InvalidCitation(InvalidAnswer):
    pass


class Budget(Failure):
    def __init__(self):
        super().__init__("Дневной бюджет исчерпан", 429)


class Recommendation(Spec):
    action: Text
    condition: str
    citations: list[Text] = Field(min_length=1)


class Answer(Spec):
    status: Literal["answered", "insufficient_context", "conflicting_sources"]
    answer: Text
    recommendations: list[Recommendation]
    missing_information: list[Text]
    warnings: list[Text]


def citations(answer, sources):
    available = {s.citation_id for s in sources}
    inline = set(re.findall(r"\[(S[^\]]*)\]", answer.answer))
    used = set(inline)
    for text in [*answer.warnings, *answer.missing_information,
                 *(s for item in answer.recommendations for s in (item.action, item.condition))]:
        used.update(re.findall(r"\[(S[^\]]*)\]", text))
    for item in answer.recommendations:
        used.update(item.citations)
    if (used - available or (answer.status == "answered" and not inline)
            or (answer.status == "conflicting_sources" and len(inline) < 2)):
        log.warning("Отклонены некорректные ссылки")
        reason = ("неизвестный код источника" if used - available else
                  "нужны две ссылки в answer" if answer.status == "conflicting_sources" else
                  "нет ссылки в answer")
        raise InvalidCitation(f"Отклонены ссылки ({answer.status}) — {reason}")
    return [s.model_dump(mode="json") for s in sources if s.citation_id in used]


@lru_cache
def templates():
    return Environment(loader=FileSystemLoader("prompts"), undefined=StrictUndefined, autoescape=False)


def messages(request, sources, version="1"):
    env = templates()
    system = env.get_template("system.jinja2").render()
    if version in ("2", "3"):
        system += "\n" + env.get_template(f"answer_v{version}.jinja2").render()
    user = env.get_template("user.jinja2").render(
        request=request.model_dump(mode="json", exclude_none=True),
        sources=[s.model_dump(mode="json", exclude_none=True) for s in sources])
    return [{"role": "system", "content": system}, {"role": "user", "content": user}]


def size(prompts):
    return 128 + sum(len(m["content"].encode()) for m in prompts)


def eligible(model):
    if not isinstance(model, dict):
        return False
    name = model.get("id")
    pricing = model.get("pricing")
    arch = model.get("architecture")
    if not (isinstance(name, str) and (name.endswith(":free") or name == "openrouter/free")
            and isinstance(pricing, dict) and {"prompt", "completion"} <= pricing.keys()
            and isinstance(arch, dict) and isinstance(arch.get("input_modalities"), list)
            and "text" in arch["input_modalities"] and isinstance(arch.get("output_modalities"), list)
            and "text" in (arch.get("output_modalities") or [])
            and isinstance(model.get("context_length"), int) and model["context_length"] > 0):
        return False
    try:
        return all(Decimal(str(v)).is_zero() for v in pricing.values())
    except (InvalidOperation, ValueError):
        return False


def retry_after(value):
    if not value:
        return 0
    try:
        return int(value)
    except ValueError:
        try:
            return max(0, parsedate_to_datetime(value).timestamp() - time.time())
        except (ValueError, TypeError, OverflowError):
            return 0


class Ledger:
    def __init__(self, directory, cfg):
        directory.mkdir(parents=True, exist_ok=True)
        self.path = directory / "generation.sqlite"
        self.cfg = cfg
        with sqlite3.connect(self.path) as db:
            db.execute("CREATE TABLE IF NOT EXISTS attempts(t REAL)")
            db.execute("CREATE TABLE IF NOT EXISTS cache(k TEXT PRIMARY KEY, response TEXT)")

    def reserve(self):
        while True:
            with sqlite3.connect(self.path) as db:
                db.execute("BEGIN IMMEDIATE")
                now = time.time()
                day = int(now // 86400) * 86400
                if db.execute("SELECT COUNT(*) FROM attempts WHERE t>=?", (day,)).fetchone()[0] >= (
                    self.cfg.daily_request_budget
                ):
                    raise Budget()
                n, oldest = db.execute("SELECT COUNT(*),MIN(t) FROM attempts WHERE t>?", (now-60,)).fetchone()
                if n < self.cfg.max_requests_per_minute:
                    db.execute("INSERT INTO attempts VALUES (?)", (now,))
                    return
            time.sleep(max(.01, oldest + 60 - now))

    def get(self, key):
        with sqlite3.connect(self.path) as db:
            row = db.execute("SELECT response FROM cache WHERE k=?", (key,)).fetchone()
            return json.loads(row[0]) if row else None

    def put(self, key, result):
        with sqlite3.connect(self.path) as db:
            db.execute("INSERT OR REPLACE INTO cache VALUES (?,?)", (key, json.dumps(result)))


class Router:
    def __init__(self, cfg, fingerprint="", client=None):
        self.cfg = cfg.generation
        self.fingerprint = fingerprint
        self.ledger = Ledger(cfg.directory, self.cfg)
        self.env = Env()
        self.http = client or httpx.Client(base_url=self.env.openrouter_base_url + "/",
                                           timeout=self.cfg.timeout_seconds)

    def call(self, method, path, **kwargs):
        for i in range(self.cfg.max_retries + 1):
            if method == "POST":
                self.ledger.reserve()
            wait = 0
            try:
                resp = self.http.request(method, path, **kwargs)
            except httpx.TransportError:
                status = 503
            else:
                status = resp.status_code
                if status == 200:
                    try:
                        data = resp.json()
                    except ValueError as exc:
                        raise Failure("OpenRouter вернул не JSON") from exc
                    if not isinstance(data, dict) or "error" in data:
                        raise Failure("Ошибка ответа OpenRouter")
                    return data
                wait = retry_after(resp.headers.get("Retry-After"))
            if (status != 429 and status < 500) or i >= self.cfg.max_retries or wait > 120:
                raise Failure(f"OpenRouter HTTP {status}", 429 if status == 429 else 502)
            time.sleep(max(wait, 2**i + random.random()))
        raise Failure("Нет ответа OpenRouter")

    def catalog(self):
        items = self.call("GET", "models").get("data")
        if not isinstance(items, list) or not all(isinstance(m, dict) for m in items):
            raise Failure("Не удалось проверить каталог моделей")
        return items

    def generate(self, request, sources):
        if not self.env.openrouter_free_only or not self.env.openrouter_api_key.get_secret_value():
            raise Failure("Проверьте OPENROUTER_API_KEY и режим free_only", 503)
        catalog = {m["id"]: m for m in self.catalog() if eligible(m)}
        cfg = self.cfg
        if cfg.model not in catalog:
            raise Failure("Бесплатность выбранной модели не подтверждена", 503)
        selected = catalog[cfg.model]
        prompt = messages(request, sources, cfg.prompt_version)
        if size(prompt) + cfg.max_tokens > selected["context_length"]:
            raise Failure("Недостаточная длина контекста модели", 422)
        body = dict(model=cfg.model, messages=prompt, temperature=cfg.temperature,
                    max_tokens=cfg.max_tokens, provider={"allow_fallbacks": False,
                    "max_price": {"prompt": 0, "completion": 0, "request": 0}})
        supported = selected.get("supported_parameters") or []
        if cfg.prompt_version in ("2", "3") and "reasoning" in supported:
            body["reasoning"] = {"effort": "low"}
        if "structured_outputs" in supported:
            body["response_format"] = {"type": "json_schema", "json_schema": {
                "name": "regulation_answer", "strict": True, "schema": Answer.model_json_schema()}}
            body["provider"]["require_parameters"] = True
        key = hashlib.sha256(json.dumps([cfg.prompt_version, self.fingerprint, body],
                                        sort_keys=True).encode()).hexdigest()
        cached = self.ledger.get(key) if cfg.cache else None
        if cached is None:
            token = self.env.openrouter_api_key.get_secret_value()
            raw = self.call("POST", "chat/completions", json=body,
                            headers={"Authorization": f"Bearer {token}"})
        else:
            raw = cached
        model = raw.get("model")
        if (not isinstance(model, str) or model not in catalog or model == "openrouter/free"
                or (cfg.model != "openrouter/free" and model != cfg.model)):
            raise Failure("Идентификатор модели не подтверждён")
        log.info("OpenRouter model=%s cache_hit=%s", model, cached is not None)
        usage = raw.get("usage") or {}
        if not isinstance(usage, dict):
            raise Failure("Некорректный счётчик токенов")
        finish = None
        try:
            choice = raw["choices"][0]
            finish = choice["finish_reason"]
            if finish != "stop":
                raise InvalidAnswer(f"Генерация не завершена (finish_reason={finish})")
            answer = Answer.model_validate_json(choice["message"]["content"])
            used = citations(answer, sources)
        except (InvalidAnswer, ValidationError, TypeError, IndexError, KeyError) as exc:
            error = exc if isinstance(exc, InvalidAnswer) else InvalidAnswer("Неверная структура ответа модели")
            error.model = model
            error.usage = usage
            error.finish_reason = finish
            if error is exc:
                raise
            raise error from exc
        if cfg.cache and cached is None:
            self.ledger.put(key, dict(model=model, usage=usage, choices=[dict(
                finish_reason="stop", message={"content": answer.model_dump_json()})]))
        return dict(**answer.model_dump(), model=model, sources=used, usage=usage, cache_hit=cached is not None)
