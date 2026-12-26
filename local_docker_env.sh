#!/usr/bin/env bash
set -euo pipefail

export PATH="/usr/local/bin:/opt/homebrew/bin:$HOME/.orbstack/bin:$PATH"

cd "$(dirname "${BASH_SOURCE[0]}")"

MYSQL_CONTAINER="moba-mysql"
MYSQL_ROOT_PWD="123"
MYSQL_PORT="3306"

REDIS_CONTAINER="moba-redis"
REDIS_PORT="6379"

if docker ps -a --format '{{.Names}}' | grep -qx "${REDIS_CONTAINER}"; then
    docker start "${REDIS_CONTAINER}" >/dev/null
else
    docker run -d \
        --name "${REDIS_CONTAINER}" \
        -p "${REDIS_PORT}:6379" \
        redis:7.4 >/dev/null
fi

if docker ps -a --format '{{.Names}}' | grep -qx "${MYSQL_CONTAINER}"; then
    docker start "${MYSQL_CONTAINER}" >/dev/null
else
    docker run -d \
        --name "${MYSQL_CONTAINER}" \
        -p "${MYSQL_PORT}:3306" \
        -e MYSQL_ROOT_PASSWORD="${MYSQL_ROOT_PWD}" \
        mysql:8 \
        --character-set-server=utf8mb4 \
        --collation-server=utf8mb4_unicode_ci >/dev/null
fi

echo "waiting for mysql..."
until docker exec "${MYSQL_CONTAINER}" mysqladmin ping -h 127.0.0.1 -uroot -p"${MYSQL_ROOT_PWD}" --silent >/dev/null 2>&1; do
    sleep 1
done

shopt -s nullglob
for sql_file in sql/*.sql; do
    if [[ ! -s "${sql_file}" ]]; then
        continue
    fi
    echo "executing ${sql_file}..."
    docker exec -i "${MYSQL_CONTAINER}" mysql --default-character-set=utf8mb4 -uroot -p"${MYSQL_ROOT_PWD}" < "${sql_file}"
done

echo "local docker env ready (mysql:${MYSQL_PORT}, redis:${REDIS_PORT})"
