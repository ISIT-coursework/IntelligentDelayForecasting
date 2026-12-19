"""Async OpenRouter transport and request limits shared by generation stages."""
import asyncio
import logging
import os
import time
from contextlib import asynccontextmanager
from dataclasses import dataclass
from math import isfinite
from pathlib import Path

import yaml

log = logging.getLogger(__name__)


@dataclass(frozen=True)
class Settings:
    model: str
    temperature: float
    max_tokens: int
    timeout_seconds: int
    batch_size: int
    concurrency: int
    requests_per_minute: int
    max_retries: int

    def __post_init__(self):
        if not isinstance(self.model, str) or not self.model.strip():
            raise ValueError("Укажите model")
        if type(self.temperature) not in (int, float) or not 0 <= self.temperature <= 2:
            raise ValueError("temperature должна быть от 0 до 2")
        for key in ("max_tokens", "timeout_seconds", "batch_size", "concurrency",
                    "requests_per_minute", "max_retries"):
            value = getattr(self, key)
            minimum = 0 if key == "max_retries" else 1
            if type(value) is not int or value < minimum:
                raise ValueError(f"{key} должен быть целым числом от {minimum}")

    @classmethod
    def load(cls, path: Path):
        return cls(**yaml.safe_load(path.read_text(encoding="utf-8")))


class RequestError(RuntimeError):
    def __init__(self, status, retry_after=None, body=None):
        self.status = int(status) if str(status).isdigit() else (None if status is None else 0)
        message = f"OpenRouter HTTP {status}" if status else "Ошибка соединения с OpenRouter"
        self.daily_limit = False
        if self.status == 429:
            # The SDK may unwrap the error object. Never log the raw response.
            error = body.get("error", body) if isinstance(body, dict) else {}
            detail = str(error.get("message", "")).lower() if isinstance(error, dict) else ""
            if any(word in detail for word in ("daily", "per day", "per-day")):
                self.daily_limit = True
                message += " — исчерпан суточный лимит"
            elif "per minute" in detail or "per-minute" in detail:
                message += " — превышен минутный лимит"
            elif "upstream" in detail or "provider returned error" in detail:
                message += " — ограничение у провайдера модели"
            else:
                message += " — источник ограничения не определён"
        super().__init__(message)
        try:
            delay = float(retry_after)
        except (ValueError, TypeError):
            delay = 0
        self.retry_after = delay if isfinite(delay) else 0


@asynccontextmanager
async def connect(settings: Settings):
    from dotenv import load_dotenv
    from openai import APIConnectionError, APIStatusError, AsyncOpenAI

    load_dotenv(Path.cwd() / ".env")
    key = os.getenv("OPENROUTER_API_KEY", "").strip()
    if not key:
        raise ValueError("Задайте OPENROUTER_API_KEY в окружении или .env")

    async with AsyncOpenAI(api_key=key, base_url="https://openrouter.ai/api/v1",
                           timeout=settings.timeout_seconds, max_retries=0) as sdk:
        async def send(**params):
            try:
                reply = await sdk.chat.completions.create(**params)
            except APIStatusError as exc:
                raise RequestError(exc.status_code, exc.response.headers.get("retry-after"), exc.body) from None
            except APIConnectionError:
                raise RequestError(None) from None
            error = getattr(reply, "error", None)
            if isinstance(error, dict):
                raise RequestError(error.get("code", 500), body=error)
            if not reply.choices or reply.choices[0].finish_reason != "stop":
                raise ValueError("Ответ OpenRouter отсутствует или оборван")
            content = reply.choices[0].message.content
            if not content or not content.strip():
                raise ValueError("Пустой ответ OpenRouter")
            return content

        yield OpenRouterClient(settings, send)


class OpenRouterClient:
    def __init__(self, settings: Settings, send):
        self.settings = settings
        self._send = send
        self._slots = asyncio.Semaphore(settings.concurrency)
        self._gate = asyncio.Lock()
        self._next_start = 0.0

    async def complete(self, system: str, prompt: str) -> str:
        cfg = self.settings
        # Keep the slot until this batch finishes, including all its retries.
        async with self._slots:
            for attempt in range(cfg.max_retries + 1):
                try:
                    async with self._gate:
                        wait = self._next_start - time.monotonic()
                        if wait > 0:
                            await asyncio.sleep(wait)
                        self._next_start = time.monotonic() + 60 / cfg.requests_per_minute
                    return await self._send(
                        model=cfg.model, temperature=cfg.temperature, max_tokens=cfg.max_tokens,
                        messages=[{"role": "system", "content": system},
                                  {"role": "user", "content": prompt}],
                    )
                except RequestError as exc:
                    retryable = exc.status in (None, 429) or 500 <= exc.status < 600
                    if not retryable or exc.daily_limit or attempt == cfg.max_retries:
                        raise
                    base = 30 if exc.status == 429 else 1
                    delay = max(min(base * 2 ** attempt, 120), exc.retry_after)
                    log.warning("%s. Повтор %d через %.1f с", exc, attempt + 1, delay)
                    await asyncio.sleep(delay)
