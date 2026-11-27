#!/bin/sh
# Sends a purchase request for a random product (ids 1-6; 6 does not exist) every 100ms.
while true; do
  id=$(( $(od -An -N2 -tu2 /dev/urandom) % 6 + 1 ))
  result=$(curl -s -o /dev/null -w "%{http_code} %{time_total}s" -X POST "$TARGET_URL/purchase/$id")
  echo "$(date -u +%FT%TZ) POST /purchase/$id -> $result"
  sleep 0.1
done
