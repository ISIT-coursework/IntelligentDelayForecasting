# План реализации Static RAG

Исходный RegulationsRAG содержит пустые src, tests и eval. README и AGENTS.md отсутствуют. Окружение PyCharm использует 3.13, целевое окружение проекта — 3.11. Доступный корпус состоит из 90 черновиков с внешним индексом, 348 кодов положений и 300 вопросов. Подключать данные через файлы, без импорта генератора.

1. Зафиксировать зависимости, конфигурацию, режим изолированного снимка и контракты данных. Проверить несовместимые конфигурации.
2. Загрузить Markdown, JSONL и индекс корпуса. Разметить секции и чанки с токенизатором BGE. Проверить стабильность ID и связь с qrels.
3. Реализовать синхронизацию локального снимка с Qdrant, независимый BM25, фильтры, RRF и cross-encoder. Проверить обновление и поиск на малом наборе.
4. Собрать источники, реализовать бюджет, проверку бесплатности, кэш и ссылки. Проверить ошибки на HTTP-моках. Добавить FastAPI и CLI.
5. Сравнивать B0–B6 на одном конвейере. Оценивать уровни раздельно, сохранять промежуточные выдачи, метрики, окружение и контрольные суммы. Проверить возобновление.
6. Добавить тесты, инструкции и отчёт о реально выполненных проверках. Отделить тесты с весами и Docker от автономных. Не обращаться к OpenRouter в проверках.

Проверенные интерфейсы
- [Qdrant Query API](https://qdrant.tech/documentation/concepts/search/) и [условия](https://qdrant.tech/documentation/concepts/filtering/)
- [SentenceTransformer](https://sbert.net/docs/package_reference/sentence_transformer/SentenceTransformer.html) и [CrossEncoder](https://sbert.net/docs/package_reference/cross_encoder/cross_encoder.html)
- [OpenRouter models](https://openrouter.ai/docs/api/api-reference/models/get-models), [free router](https://openrouter.ai/docs/guides/routing/routers/free-models-router), [JSON Schema](https://openrouter.ai/docs/guides/features/structured-outputs)
- [FastAPI](https://fastapi.tiangolo.com/advanced/events/), [Pydantic Settings](https://docs.pydantic.dev/latest/concepts/pydantic_settings/), [HTTPX](https://www.python-httpx.org/advanced/transports/)
