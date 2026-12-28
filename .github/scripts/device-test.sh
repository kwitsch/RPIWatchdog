#!/usr/bin/env bash
# Runs an image with a software watchdog (softdog) as its device: device-test.sh <image>
#
# Only for a disposable CI machine. It refuses to run where a watchdog exists, because a mistake reboots the machine.
set -euo pipefail

image=$1
timeout=8
state=/sys/class/watchdog/watchdog0/state

fail() {
  echo "::error::$*"
  docker logs service || true
  exit 1
}

if [ "${GITHUB_ACTIONS:-}" != true ] || [ -e /dev/watchdog ]; then
  echo "Not a CI machine without a watchdog: nothing was started." >&2
  exit 1
fi

if ! modinfo softdog > /dev/null 2>&1; then
  sudo apt-get update -q
  sudo apt-get install -qy "linux-modules-extra-$(uname -r)"
fi
# soft_noboot: log the reboot instead of doing it
sudo modprobe softdog soft_margin="$timeout" soft_noboot=1
for _ in $(seq 10); do
  if [ -e /dev/watchdog ]; then break; fi
  sleep 1
done
cat /sys/class/watchdog/watchdog0/{identity,timeout,nowayout,state}
[ "$(cat "$state")" = inactive ] || fail "watchdog is active before the test"

# start [docker run options]: starts the service with the device
start() {
  docker rm -f service > /dev/null 2>&1 || true
  docker run -d --name service --device /dev/watchdog -e RPIW_VERBOSELOGGING=true "$@" "$image" > /dev/null
  for _ in $(seq 10); do
    if [ "$(cat "$state")" = active ]; then return; fi
    sleep 0.5
  done
  fail "watchdog was not armed"
}

fired() {
  sudo dmesg | grep -c 'softdog: Triggered' || true
}

echo "Keep the watchdog alive for longer than its timeout"
start
sleep $((timeout * 2))
[ "$(fired)" = 0 ] || fail "watchdog fired although the service was healthy"
pings=$(docker logs service 2>&1 | grep -c 'keep alive called')
# one at the start and one every quarter of the timeout, with room for a slow machine
if [ "$pings" -lt 8 ] || [ "$pings" -gt 10 ]; then fail "$pings pings within two timeouts"; fi

echo "Disarm the watchdog on SIGINT"
docker stop --signal INT --timeout 5 service > /dev/null
code=$(docker inspect --format '{{.State.ExitCode}}' service)
[ "$code" = 0 ] || fail "exit code $code after SIGINT"
[ "$(cat "$state")" = inactive ] || fail "watchdog is still armed after SIGINT"

echo "Fire while the health source is down"
start -e RPIW_USEHEALTHSOURCE=127.0.0.1:1
sleep $((timeout + 2))
[ "$(fired)" = 1 ] || fail "watchdog did not fire without a healthy source"
docker stop --signal INT --timeout 5 service > /dev/null
[ "$(cat "$state")" = inactive ] || fail "watchdog is still armed after SIGINT"

echo "Leave the watchdog armed on SIGTERM"
start
docker stop --timeout 5 service > /dev/null
[ "$(cat "$state")" = active ] || fail "watchdog was disarmed on SIGTERM"
sleep $((timeout + 2))
[ "$(fired)" = 2 ] || fail "watchdog did not fire after SIGTERM"
code=$(docker inspect --format '{{.State.ExitCode}}' service)
[ "$code" = 143 ] || fail "exit code $code after SIGTERM"
docker rm service > /dev/null
