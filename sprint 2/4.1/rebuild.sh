#!/bin/sh
set -eu

# Используется только уже установленный локальный образ; сеть контейнера отключена.
diagram_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
diagram_image=721136283c2f
mkdir -p "$diagram_dir/build"

docker run --rm --pull=never --network=none \
  -v "$diagram_dir:/workspace:ro" \
  "$diagram_image" validate -w /workspace/workspace.dsl

for diagram_format in json plantuml; do
  case "$diagram_format" in
    json) diagram_output=/output/model ;;
    plantuml) diagram_output=/output/plantuml ;;
  esac
  docker run --rm --pull=never --network=none \
    -v "$diagram_dir:/workspace:ro" -v "$diagram_dir/build:/output" \
    "$diagram_image" export -w /workspace/workspace.dsl \
    -f "$diagram_format" -o "$diagram_output"
done

docker run --rm --pull=never --network=none \
  -v "$diagram_dir/build:/output" \
  "$diagram_image" export -w /output/model/workspace.json \
  -f static -o /output/site
