# Repository instructions

## Language

Keep this repository entirely in English: all text, code, identifiers, comments, log messages, documentation, commit messages, branch names, pull request titles and descriptions, issues, and review comments. This applies even when the conversation with the user is in another language.

## Project

A small Go service that feeds the hardware watchdog of a Raspberry Pi while a health check succeeds. It is shipped only as the container image `ghcr.io/kwitsch/rpiwatchdog`. `README.md` describes the behavior and every setting.

**A mistake reboots machines.** Never open `/dev/watchdog` on a machine that is in use: not in a test, not by running the program. Opening it is enough to arm it.

| Path                    | Content                                                                          |
| ----------------------- | -------------------------------------------------------------------------------- |
| `main.go`               | entry point                                                                      |
| `internal/app/`         | options of the command line, exit codes and `keepAlive`, the loop of the service |
| `internal/config/`      | reads the `RPIW_*` variables and secrets                                         |
| `internal/healthcheck/` | server and client of the health check                                            |
| `internal/watchdog/`    | the interface `Device` with the hardware watchdog and a stand-in behind it       |
| `internal/logger/`      | log output, with a verbose level                                                 |
| `example/`              | Compose file                                                                     |
| `.github/scripts/`      | tests of the container image, used by CI                                         |

## Commands

```bash
go test ./...                                # unit tests
go test -race ./...                          # as in CI
golangci-lint run                            # linters and format check
golangci-lint fmt                            # format
go mod tidy -diff                            # go.mod and go.sum are tidy
shellcheck .github/scripts/*.sh
actionlint                                   # workflows
hadolint Dockerfile
docker build -t rpiwatchdog . && .github/scripts/smoke-test.sh rpiwatchdog
```

The race detector needs a 48-bit address space on arm64. On a Raspberry Pi it fails with `unsupported VMA range`; run the tests without `-race` there and leave the race check to CI.

`.github/scripts/device-test.sh` loads a software watchdog and is only for CI. It refuses to run anywhere else.

## Behavior to preserve

- The first ping follows directly after opening the device, the next ones every quarter of the timeout that the driver reports.
- A failed health check skips the ping. It neither ends the service nor disarms the watchdog: the reboot is the purpose.
- Once the device is open, `keepAlive` disarms it however it ends.
- `SIGINT` disarms the watchdog. `SIGTERM` is not handled and leaves it armed. Do not change this as a side effect of something else; it decides whether `docker stop` reboots a machine.
- Setting up a connection to a health source has no timeout of its own. A limit would turn a slow but healthy source into a reboot.
- A health check client can never end the service.
- The configuration is checked before the device is opened.
- The image runs as root, because only root can open the device.
- Names of environment variables, the options, the exit codes, port 1111, the protocol of the health source and the paths in the image are the public interface. Do not change them without need, and name a change in the pull request.
- A new or changed setting is documented in the table in `README.md` in the same change.

## Go

- The binary is static (`CGO_ENABLED=0`) and runs in a `scratch` image: no shell, no other files.
- Prefer the standard library; a new dependency needs a reason.
- Fix a linter finding instead of silencing it. A `//nolint` names its linter and gives the reason.

## Tests

- Write the test before the logic wherever possible. A bug fix starts with a regression test that fails without the fix.
- Unit tests use a fake `Device`, `testing/synctest` for the timing and temporary sockets for the health check. They do not depend on an external network.
- What only shows in the container (user, health check, signals) belongs in the smoke test, what needs a real device in `device-test.sh`.

## CI and releases

- `ci.yml` runs on every pull request: linters, tests with the race detector, smoke test of the image, test of the image with a software watchdog, build for all platforms. It needs no secrets.
- `publish.yml` runs the same checks and then pushes `ghcr.io/kwitsch/rpiwatchdog:dev`. It starts with a push to `main` or by hand.
- Actions are pinned to a commit with the version as a comment; Dependabot updates them. The versions of `golangci-lint`, `actionlint` and `hadolint` in `ci.yml` are raised by hand.

## Commits and pull requests

- Do not commit to `main`. Work on a branch and open a pull request.
- Before the pull request, run the program with `RPIW_WITHOUTWATCHDOG=true` and state in the description what was tried and what it showed.
- Do not add a `Co-authored-by:` trailer or a `Generated with` footer.
