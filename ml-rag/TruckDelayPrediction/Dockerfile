FROM python:3.12-slim
WORKDIR /service
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 && rm -rf /var/lib/apt/lists/*
COPY requirements-api.txt .
RUN pip install --no-cache-dir -r requirements-api.txt
COPY Experiments/train_v2.py Experiments/train_v2.py
COPY Models/final_model_v2.cbm Models/final_model_v2.cbm
COPY ml_api ml_api
USER 10001
EXPOSE 8001
CMD ["python", "-m", "uvicorn", "ml_api.main:app", "--host", "0.0.0.0", "--port", "8001", "--workers", "1"]
