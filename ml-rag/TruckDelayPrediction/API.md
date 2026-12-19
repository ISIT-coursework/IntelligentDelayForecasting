# Logistics ML и подключение к RegulationsRAG

Сервисы независимы. Бэкенд передаёт один активный визит в ML, принимает прогноз и при необходимости вызывает RAG. Граница риска задаётся в бэкенде. Для автоматической обработки нескольких точек разгрузки требуется отдельная проверка качества модели на таких данных. При обучении оставлена первая допустимая GPS-отметка на BookingID.

## Запуск ML на Windows

Из корня TruckDelayPrediction в PowerShell. Версии численных библиотек соответствуют окружению обучения. Существующую .venv можно оставить для экспериментов.

```powershell
py -3.12 -m venv .venv-api
.\.venv-api\Scripts\python.exe -m pip install -r requirements-test.txt
.\.venv-api\Scripts\python.exe -m pytest -q tests/test_ml_api.py
.\.venv-api\Scripts\python.exe -m uvicorn ml_api.main:app --host 127.0.0.1 --port 8001 --workers 1
```

В Linux выполните python3.12 -m venv .venv-api и используйте .venv-api/bin/python в тех же командах. Вариант Docker

```bash
docker build -t logistics-ml .
docker run --rm -p 127.0.0.1:8001:8001 logistics-ml
```

OpenAPI находится в [openapi.json](openapi.json), интерактивная документация — http://127.0.0.1:8001/docs. GET /health возвращает версию и SHA256 загруженной модели. Файл Models/final_model_v2.cbm проверяется при запуске. Сервис не стартует при несовместимых признаках или классах. Данные для обучения, Excel и справочник в runtime не требуются.

## POST /v1/predict

[Готовый запрос](examples/predict.json) можно вставить в Swagger. Сохранён также маршрут /predict. Время в ISO 8601. Используйте единое местное время без смещений либо передайте смещения для всех дат. Для вычисления интервалов время со смещением переводится в UTC. В контексте RAG сохраняется локальная дата плана. Допустимо trip_start <= gps_time < planned_eta. Используйте только активные рейсы.

| Поле API | Источник в v2 |
|---|---|
| trip_id, visit_id | BookingID и необязательный ключ посещения из системы бэкенда |
| recipient_id | customerID, соответствует receiver_id корпуса |
| customer_name, supplier_name | customerNameCode, supplierNameCode |
| gps_provider | GpsProvider |
| origin_location, destination_location | Origin_Location, Destination_Location |
| distance_km | TRANSPORTATION_DISTANCE_IN_KM, положительное число |
| trip_start, planned_eta, gps_time | trip_start_date, Planned_ETA, Data_Ping_time |
| current_lat, current_lon | Curr_lat, Curr_lon |
| destination_lat, destination_lon | Два числа из Des_lat_lon, широта и долгота в градусах |

Категории передавайте в исходном регистре. Бэкенд проверяет соответствие названия получателю. Для ALLEXCHE45 в исходных поездках встречаются два варианта написания. В модели используется название рейса. Для фильтрации RAG используется ID. Сервис вызывает исходную Experiments.train_v2.features. Целевая переменная и фактическое прибытие не входят в признаки. HTTP 422 означает ошибку формата или недопустимый визит, 503 — сбой прогноза.

Ответ для примера с сохранённой v2

```json
{
  "trip_id": "AEIBK2026418",
  "visit_id": "visit-01",
  "model_version": "v2",
  "delay_probability": 0.020839061284596602,
  "shipment_context": {
    "recipient_id": "CMHEXPUNMB",
    "planned_eta": "2020-08-22T20:02:42",
    "delay_probability": 0.020839061284596602
  }
}
```

delay_probability — оценка P(delay=R) относительно плана в диапазоне от 0 до 1. По ней нельзя вычислить минуты опоздания, ETA или выход за допуск. Учитывайте ограничения калибровки в Experiments/results_v2.md оригинального проекта.

## Проверка двух API

Во втором терминале откройте RegulationsRAG. Для проверки контракта достаточно локального BM25 без Qdrant, весов BGE и ключа. Для основного режима используйте README сервиса.

```powershell
py -3.11 -m venv .venv311
.\.venv311\Scripts\python.exe -m pip install fastapi uvicorn pydantic-settings httpx jinja2 pyyaml
$env:PYTHONPATH = "src"
$env:RAG_CONFIG = "configs/offline.yaml"
.\.venv311\Scripts\python.exe scripts/ingest.py --input data/raw
.\.venv311\Scripts\python.exe -m uvicorn rag.main:app --host 127.0.0.1 --port 8000
```

В третьем терминале из TruckDelayPrediction

```powershell
python examples/check_services.py
```

Скрипт вызывает только ML и поиск. Для возврата к основному режиму откройте новый терминал и используйте README RegulationsRAG. Swagger — http://127.0.0.1:8000/docs. Передавайте в POST /v1/search или /v1/answer объект из двух полей query и shipment_context. Второе поле берётся из ответа ML целиком. Допускается добавить подтверждённое expected_arrival, если такое время сообщил водитель. Не передавайте весь ответ ML или персональные данные водителя. trip_id и visit_id остаются у бэкенда.

При scope=offline_draft используются только учебные черновики. Проверяйте статус и список sources. При insufficient_context запросите недостающие данные, при conflicting_sources передайте конфликт диспетчеру. Ошибки 429, 502 и 503 не являются ответом на вопрос. /v1/answer при наличии источников может отправлять данные провайдеру OpenRouter. Оба API предназначены для внутреннего контура. Аутентификация и внешняя публикация остаются у бэкенда.

## Проверка порога

Из корня TruckDelayPrediction с оригинальными Datasets и Experiments выполните в окружении API

```powershell
python -m pip install -r requirements-report.txt
python evaluate_risk.py
```

[Метрики](risk_report/risk.json), [пороговая сетка](risk_report/validation.csv), [калибровка](risk_report/calibration.csv), [график](risk_report/risk.png). Для временной проверки обучается отдельная копия на 179 рейсах, завершённых до 1 июля 2020 года. На следующих 223 рейсах среди порогов от 0,01 до 0,99 одинаковый максимальный F1 получился в диапазоне 0,47–0,53 с шагом 0,01. При равенстве выбирается наибольший порог. При отсутствии согласованных цен ошибок 0,53 подходит как экспериментальная настройка вызова RAG. Бэкенд сравнивает delay_probability с порогом включительно. Сам ML API не отбирает рейсы.

На 991 рейсе тестового периода сохранённая модель при пороге 0,53 обнаружила 60 из 78 задержек и дала 41 ложную тревогу. При 0,50 получено 60 и 46 соответственно. Подбор не использует тестовые метки. Данные тестового периода уже использовались в предыдущем отчёте обучения. Параметры модели взяты из готовой v2. Оценку на полностью новых данных ещё предстоит провести. Доля задержек заметно меняется между периодами. Средний прогноз на тесте 12,81% при наблюдаемой доле 7,87%. Для применения к новым периодам нужна повторная оценка калибровки и порога с учётом стоимости пропусков. Файл модели не изменяется.
