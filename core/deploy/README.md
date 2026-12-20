# Проверка backend в Docker

Команды выполняются из корня репозитория в одном терминале. Нужны Docker Compose v2 или новее, Go 1.26 и OpenSSL. Для новой локальной базы задайте случайные пароли. При повторном запуске с теми же томами используйте прежние значения из своего хранилища секретов.

```sh
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
export APP_PASSWORD=$(openssl rand -hex 24)
export IDF_S3__ACCESS_KEY=$(openssl rand -hex 16)
export IDF_S3__SECRET_KEY=$(openssl rand -hex 24)
export OTEL_CLICKHOUSE_PASSWORD=$(openssl rand -hex 24)
export GF_SECURITY_ADMIN_PASSWORD=$(openssl rand -hex 24)
export IDF_TRACING__ENABLED=true
idf_compose() { docker compose --env-file /dev/null -f core/deploy/docker-compose.yaml "$@"; }

idf_compose --profile ml --profile observability up -d --build
curl -fsS http://127.0.0.1:8080/readyz
curl -fsS http://127.0.0.1:8001/health
```

Дождитесь готовности Kafka и создания топиков. Nginx распределяет запросы между двумя API. Swagger доступен по адресу http://127.0.0.1:8080/swagger/, Grafana по адресу http://127.0.0.1:3001. Для первого импорта на пустой БД выполните `idf_compose exec core-worker /app/core import demo` и введите пароль длиной от 10 символов. Он будет общим для `demo.dispatcher` и `demo.analyst`. Создаются 200 рейсов, 1000 посещений и 5 версий регламентов. Версии ожидают события от внешнего сервиса индексации.

## Тесты

```sh
make -C core test-docker
make -C core test-integration
make -C core test-real-ml
```

Первая команда выполняет модульные тесты с детектором гонок в Linux-контейнере без сети. Вторая запускает тесты с хоста и создаёт отдельные контейнеры PostgreSQL, Kafka, ClickHouse и MinIO. Третья сверяет прогнозы моста с работающим сервисом prediction для двух примеров из ml-rag.

## Поиск по регламентам

```sh
idf_compose --profile rag up -d qdrant
idf_compose --profile rag build rag
idf_compose --profile rag run --rm --no-deps rag python scripts/ingest.py --input data/raw
idf_compose --profile rag up -d rag
```

В стандартной конфигурации для векторного поиска и ранжирования нужны модели BGE. При первом запуске они загружаются в том `ragmodels`. Если обе модели уже в томе, перед индексацией можно включить `export HF_HUB_OFFLINE=1`. При первом запросе процесс загружает модели в память, поэтому поиск может превысить тайм-аут core. После запуска проверьте готовность и прогрейте поиск внутри контейнера.

```sh
idf_compose --profile rag exec -T rag python - <<'PYTHON'
import json
import urllib.request as http

base = "http://127.0.0.1:8000"
print(json.load(http.urlopen(base + "/health", timeout=10)))
body = {"query": "Как перенести визит?", "filters": {"recipient_id": "CMHEXPUNMB"}}
request = http.Request(base + "/v1/search", json.dumps(body).encode(), {"Content-Type": "application/json"})
response = json.load(http.urlopen(request, timeout=120))
assert response["hits"]
print(len(response["hits"]), len(response["sources"]))
PYTHON
```

Для быстрой проверки BM25 можно перед индексацией установить `export RAG_CONFIG=configs/offline.yaml`. После смены конфигурации повторите индексацию и перезапустите rag. Набор из data/raw предназначен для проверки Python API. Публикация регламентов core требует индексации с UUID документов и версий из Kafka. Внешний генератор ответов и ТМС в стенд не входят.

## Аналитика и эксплуатация

Профиль `analytics` запускает отдельный ClickHouse с БД idf_raw. Задайте CLICKHOUSE_PASSWORD. Для постоянной репликации требуется отдельный PeerDB. Шаблоны подключения находятся в postgres/peerdb.sql и peerdb/mirror.sql. После начального копирования примените clickhouse/init/001_views.sql от владельца представлений с правом чтения реплики. Отдельному пользователю core выдайте только SELECT на idf_analytics.* и укажите его подключение в IDF_CLICKHOUSE__DSN. До подключения реплики три отчёта возвращают 503.

Профиль observability использует стандартный Collector Contrib. У каждого шлюза собственная дисковая очередь на 2048 запросов. Метрики собирает Prometheus, трассировки и журналы поступают в clickhouse-otel. Для остановки контейнеров с сохранением данных используйте `idf_compose --profile '*' stop`.
