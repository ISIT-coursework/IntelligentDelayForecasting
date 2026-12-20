#!/bin/sh
# Запуск внутри контейнера postgres. В stdout записывается только архив.
set -eu
exec pg_dump --username=idf_owner --dbname=idf --format=custom --no-owner --no-acl --no-publications
