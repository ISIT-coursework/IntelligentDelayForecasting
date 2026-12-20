FROM otel/opentelemetry-collector-contrib:0.123.0
# Каждому шлюзу нужен отдельный том с правами пользователя Collector.
COPY --chown=10001:10001 queue/ /var/lib/otelcol/queue/
VOLUME ["/var/lib/otelcol/queue"]
