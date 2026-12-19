FROM python:3.11-slim
WORKDIR /service
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 && rm -rf /var/lib/apt/lists/*
COPY pyproject.toml .
COPY src src
RUN pip install --no-cache-dir torch --index-url https://download.pytorch.org/whl/cpu && pip install --no-cache-dir ".[reports]"
COPY configs configs
COPY prompts prompts
COPY data/raw data/raw
COPY data/pdf data/pdf
COPY data/evaluation data/evaluation
COPY scripts scripts
EXPOSE 8000
CMD ["python", "-m", "uvicorn", "rag.main:app", "--host", "0.0.0.0", "--port", "8000", "--workers", "1"]
