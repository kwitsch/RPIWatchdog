# RPIWatchdog

[![Publish](https://github.com/kwitsch/RPIWatchdog/actions/workflows/publish.yml/badge.svg)](https://github.com/kwitsch/RPIWatchdog/actions/workflows/publish.yml)

Feeds the hardware watchdog of a Raspberry Pi from a container. If the machine hangs, nobody feeds the watchdog any more and the hardware reboots the machine.

- Reads the timeout from the watchdog driver and feeds the watchdog four times within it.
- Feeds only after a successful health check: of itself, or of an instance on another machine.
- Ships as a small static container image for `amd64`, `arm64`, `arm/v7` and `arm/v6`.

> [!WARNING]
> As soon as the service runs, the machine reboots if it stops the wrong way. Read [Stopping the service](#stopping-the-service) first.

## Quick start

```yaml
services:
  watchdog:
    image: ghcr.io/kwitsch/rpiwatchdog:dev
    network_mode: none
    restart: unless-stopped
    stop_signal: SIGINT
    devices:
      - /dev/watchdog:/dev/watchdog:rwm
```

The device can be opened only once. If another program such as systemd (`RuntimeWatchdogSec`) already uses it, the service ends with exit code 8.

The tag `dev` is the latest state of `main`. There are no other tags.

## Stopping the service

An open watchdog keeps counting when its program is gone. Only a program that disarms it before it ends prevents the reboot.

| Event                                                                    | Watchdog                                                                |
| ------------------------------------------------------------------------ | ----------------------------------------------------------------------- |
| `SIGINT`, for example with `stop_signal: SIGINT` or Ctrl+C               | is disarmed                                                             |
| `SIGTERM`, which `docker stop` and `docker compose down` send by default | **stays armed: the machine reboots** unless the service is back in time |
| `SIGKILL`, crash of the machine                                          | stays armed: the machine reboots                                        |
| the service ends with exit code 6, 9 or 10                               | the service tries to disarm it                                          |

A driver with the option `nowayout` cannot be disarmed at all.

## Configuration

The service is configured with environment variables or with Docker secrets of the same name in `/run/secrets`. A secret wins over a variable. An empty value counts as unset. A value that cannot be read stops the service at startup, before it opens the watchdog.

| Variable                  | Default | Description                                                                                           |
| ------------------------- | ------- | ----------------------------------------------------------------------------------------------------- |
| `RPIW_USEHEALTHSOURCE`    |         | host and port of the health source, for example `other-pi:1111`; without it the service checks itself |
| `RPIW_SERVEHEALTHSOURCE`  | `false` | be a health source for other instances on TCP port 1111                                               |
| `RPIW_HEALTHCHECKTIMEOUT` | `3`     | seconds a health source has to answer after the connection is made, at least `1`                      |
| `RPIW_VERBOSELOGGING`     | `false` | log every health check and every access to the watchdog                                               |
| `RPIW_WITHOUTWATCHDOG`    | `false` | do not use the watchdog; only for tests                                                               |

`TZ` sets the time zone of the log, for example `Europe/Berlin`.

## Health source

With `RPIW_USEHEALTHSOURCE` the machine reboots when another machine cannot be reached for the whole timeout of the watchdog. This covers a Raspberry Pi that still runs but has lost its network.

A health source writes `OK` to every TCP connection and closes it. An instance with `RPIW_SERVEHEALTHSOURCE=true` does this on port 1111:

```yaml
services:
  watchdog:
    image: ghcr.io/kwitsch/rpiwatchdog:dev
    restart: unless-stopped
    stop_signal: SIGINT
    ports:
      - "1111:1111"
    devices:
      - /dev/watchdog:/dev/watchdog:rwm
    environment:
      RPIW_SERVEHEALTHSOURCE: "true"
      RPIW_USEHEALTHSOURCE: other-pi:1111
```

> [!CAUTION]
> While the source is down, for example during its own update, every machine that uses it reboots again and again.

## Command line

| Option        | Description                                                         |
| ------------- | ------------------------------------------------------------------- |
| `watch`       | run the service; the default of the image                           |
| `healthcheck` | check the running service; the health check of the image            |
| `sourcecheck` | check the health source once, or the running service if none is set |

Test a source without touching the watchdog:

```bash
docker run --rm -e RPIW_USEHEALTHSOURCE=other-pi:1111 ghcr.io/kwitsch/rpiwatchdog:dev sourcecheck
```

| Exit code | Meaning                                             |
| --------- | --------------------------------------------------- |
| 0         | check succeeded, or service stopped by `SIGINT`     |
| 1         | check failed, or missing or unknown option          |
| 2         | invalid configuration                               |
| 5         | the sockets of the health check could not be opened |
| 6         | a socket of the health check stopped working        |
| 8         | the watchdog does not exist or could not be opened  |
| 9         | the watchdog could not be fed                       |
| 10        | the watchdog could not be disarmed after `SIGINT`   |
| 143       | service ended by `SIGTERM` in a container           |

## Development

Requires the Go version from `go.mod`.

```bash
go test ./...
golangci-lint run
docker build -t rpiwatchdog .
.github/scripts/smoke-test.sh rpiwatchdog
```

None of these commands opens a watchdog. To run the service itself, set `RPIW_WITHOUTWATCHDOG=true`; it needs a writable directory `/app` for its socket.

[AGENTS.md](AGENTS.md) describes the structure and the rules of the repository.

## License

[The Unlicense](LICENSE)
