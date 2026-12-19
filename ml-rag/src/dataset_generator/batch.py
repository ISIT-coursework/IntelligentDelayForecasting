"""Run JSONL prompts in batches with resumable, per-request checkpoints."""
import argparse
import asyncio
import hashlib
import json
import logging
import sys
from pathlib import Path

from dataset_generator.openrouter import OpenRouterClient, RequestError, Settings, connect

log = logging.getLogger(__name__)
SYSTEM = """Выполни каждое задание из массива независимо. Верни только JSON-массив
объектов вида {"id":"исходный ID","text":"полный результат задания"}.
Сохрани все ID без изменений и повторов. Не оборачивай JSON в Markdown."""


def indexed(rows, field):
    if not isinstance(rows, list) or not rows:
        raise ValueError("Ожидается непустой массив")
    items = {}
    for row in rows:
        if not isinstance(row, dict) or set(row) != {"id", field}:
            raise ValueError(f"Ожидаются поля id и {field}")
        key, value = row["id"], row[field]
        if not all(isinstance(s, str) and s.strip() for s in (key, value)) or key in items:
            raise ValueError(f"Пустое поле или повтор ID в записи с {field}")
        items[key] = value
    return items


def parse_reply(raw, expected):
    results = indexed(json.loads(raw), "text")
    if results.keys() != expected:
        raise ValueError("Состав ID в ответе отличается от запроса")
    return results


async def run_batch(client: OpenRouterClient, tasks: list[dict], cache: Path, *, validate=None,
                    retry_hint=None) -> list[dict]:
    prompts = indexed(tasks, "prompt")
    cfg = client.settings
    cache.mkdir(parents=True, exist_ok=True)

    slots = asyncio.Semaphore(cfg.concurrency)

    async def process(group):
        prompt = json.dumps(group, ensure_ascii=False)
        signature = json.dumps([cfg.model, cfg.temperature, cfg.max_tokens, SYSTEM, prompt])
        digest = hashlib.sha256(signature.encode()).hexdigest()
        path = cache / f"{digest}.json"
        expected = {item["id"] for item in group}
        def checked(raw):
            results = parse_reply(raw, expected)
            if validate:
                for key, text in results.items():
                    validate(key, text)
            return results

        if path.exists():
            try:
                results = checked(path.read_text("utf-8"))
            except ValueError:
                log.warning("Повреждён файл %s, повторяем запрос", path.name)
            else:
                log.info("Восстановлено %d заданий", len(results))
                return results
        # Keep retries for this group ahead of queued batches.
        async with slots:
            system = SYSTEM
            retries = min(cfg.max_retries, 2) if retry_hint else 0
            for attempt in range(retries + 1):
                try:
                    raw = await client.complete(system, prompt)
                    results = checked(raw)
                    break
                except ValueError as exc:
                    if attempt == retries:
                        raise
                    log.warning("Ответ отклонён (%s). Повтор партии %d из %d",
                                exc, attempt + 1, retries)
                    system = f"{SYSTEM}\n{retry_hint} Ошибка проверки: {exc}."
        atomic_write(path, raw)
        log.info("Сохранено %d заданий, модель %s", len(results), cfg.model)
        return results

    async with asyncio.TaskGroup() as group:
        jobs = [group.create_task(process(tasks[i:i + cfg.batch_size]))
                for i in range(0, len(tasks), cfg.batch_size)]
    results = {key: value for job in jobs for key, value in job.result().items()}
    return [{"id": key, "text": results[key]} for key in prompts]


def atomic_write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(text, encoding="utf-8")
    tmp.replace(path)


async def main():
    parser = argparse.ArgumentParser(description="Пакетная генерация через OpenRouter")
    parser.add_argument("--config", type=Path, default=Path("configs/generation.yaml"))
    parser.add_argument("--input", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--cache", type=Path, default=Path(".cache/openrouter"))
    args = parser.parse_args()
    if args.input.resolve() == args.output.resolve():
        parser.error("Укажите разные пути для входа и результата")
    cfg = Settings.load(args.config)
    tasks = [json.loads(line) for line in args.input.read_text("utf-8-sig").splitlines() if line.strip()]
    async with connect(cfg) as client:
        rows = await run_batch(client, tasks, args.cache)
    atomic_write(args.output, "".join(json.dumps(row, ensure_ascii=False) + "\n" for row in rows))


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO, format="%(levelname)s %(name)s %(message)s")
    try:
        asyncio.run(main())
    except* (RequestError, ValueError, OSError) as errors:
        for error in errors.exceptions:
            log.error("%s", error)
        sys.exit(1)
