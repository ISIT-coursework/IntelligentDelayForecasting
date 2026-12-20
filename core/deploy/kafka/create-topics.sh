#!/bin/sh
set -eu
for name in trip.events forecast.prediction-requests forecast.prediction-results forecast.events regulation.index-requests regulation.index-results regulation.events decision.events monitoring.events; do
  for topic in "idf.$name.v1" "idf.$name.v1.dlq"; do
    /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 --create --if-not-exists --topic "$topic" \
      --partitions 6 --replication-factor 1 --config retention.ms=604800000 --config cleanup.policy=delete
  done
done
