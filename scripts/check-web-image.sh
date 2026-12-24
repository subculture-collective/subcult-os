#!/usr/bin/env bash
set -euo pipefail
image=${1:?image is required}
docker run --rm --network none --entrypoint nginx "$image" -t
fixture=$(docker create --network none "$image")
trap 'docker rm -f "$fixture" >/dev/null' EXIT
docker start "$fixture" >/dev/null
for _attempt in {1..20}; do
  if docker exec "$fixture" wget -q -T 2 -O /dev/null http://127.0.0.1/discover; then
    break
  fi
  sleep 0.2
done
docker exec "$fixture" wget -q -T 2 -O - http://127.0.0.1/discover | /usr/bin/grep -q 'Subcult OS'
docker exec "$fixture" wget -q -T 2 -O - http://127.0.0.1/login | /usr/bin/grep -q 'name="robots" content="noindex,nofollow"'
# New private routes must survive the production Nginx allowlist as well as Vite.
for private_path in /door-link/fixture /events/fixture/door-links /poll/fixture /events/fixture/input-list; do
  docker exec "$fixture" wget -q -T 2 -O - "http://127.0.0.1$private_path" | /usr/bin/grep -q 'name="robots" content="noindex,nofollow"'
done
# Every page has the security headers, a private one also with the header of its own, and
# neither has an inline script, which those headers would stop. Only private pages switch
# the visitor statistics off.
for page in /discover /login; do
  headers=$(docker exec "$fixture" wget -S -T 2 -O /dev/null "http://127.0.0.1$page" 2>&1)
  for header in "Content-Security-Policy: default-src 'self'; script-src 'self';" 'X-Content-Type-Options: nosniff' 'Referrer-Policy: same-origin'; do
    /usr/bin/grep -Fq "$header" <<< "$headers" || { echo "$page lacks $header" >&2; exit 1; }
  done
  scripts=$(docker exec "$fixture" wget -q -T 2 -O - "http://127.0.0.1$page" | /usr/bin/grep -oE '<script[^>]*>')
  if /usr/bin/grep -v ' src=' <<< "$scripts"; then echo "$page has an inline script" >&2; exit 1; fi
  statistics=on
  if /usr/bin/grep -Fq '/no-statistics.js' <<< "$scripts"; then statistics=off; fi
  test "$page $statistics" = '/discover on' || test "$page $statistics" = '/login off'
done
/usr/bin/grep -Fq 'X-Robots-Tag: noindex' <<< "$headers"
headers=$(docker exec "$fixture" wget -S -T 2 -O /dev/null http://127.0.0.1/ 2>&1)
/usr/bin/grep -Eq '^[[:space:]]*Location: /discover[[:space:]]*$' <<< "$headers"
headers=$(docker exec "$fixture" wget -S -T 2 -O /dev/null http://127.0.0.1/favicon.ico 2>&1)
/usr/bin/grep -Eq '^[[:space:]]*Content-Type:[[:space:]]*image/png[[:space:]]*$' <<< "$headers"
actual=$(docker exec "$fixture" wget -q -T 2 -O - http://127.0.0.1/favicon.ico | sha256sum)
expected=$(sha256sum web/public/favicon-32.png)
test "${actual%% *}" = "${expected%% *}"
