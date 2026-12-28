#!/usr/bin/env bash
# Runs an image as it is shipped, without a watchdog device: smoke-test.sh <image>
set -euo pipefail

image=$1
network=smoke-test

cleanup() {
  local rc=$?
  if [ "$rc" -ne 0 ]; then docker logs service || true; fi
  docker rm -f service > /dev/null 2>&1 || true
  docker network rm "$network" > /dev/null 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT

fail() {
  echo "::error::$*"
  exit 1
}

# run <option> [docker run options]: runs an option of the program to its end
run() {
  local option=$1
  shift
  docker run --rm --network "$network" "$@" "$image" "$option"
}

docker network create "$network" > /dev/null

echo "Refuse to start without a watchdog device"
code=0
run watch || code=$?
[ "$code" = 8 ] || fail "exit code $code without a device"

echo "Become healthy"
docker run -d --name service --network "$network" \
  -e RPIW_WITHOUTWATCHDOG=true -e RPIW_SERVEHEALTHSOURCE=true -e RPIW_VERBOSELOGGING=true "$image" > /dev/null
health=starting
for _ in $(seq 30); do
  health=$(docker inspect --format '{{.State.Health.Status}}' service)
  if [ "$health" = healthy ]; then break; fi
  sleep 1
done
[ "$health" = healthy ] || fail "container is $health"

echo "Check the service from another container"
run sourcecheck -e RPIW_USEHEALTHSOURCE=service:1111 || fail "health source does not answer"
if run sourcecheck -e RPIW_USEHEALTHSOURCE=service:1112; then fail "sourcecheck succeeded without a source"; fi

echo "Leave no processes of the health check behind"
if docker top service | grep defunct; then fail "zombie processes"; fi

echo "Stop on SIGINT"
docker stop --signal INT --timeout 10 service > /dev/null
code=$(docker inspect --format '{{.State.ExitCode}}' service)
[ "$code" = 0 ] || fail "exit code $code after SIGINT"
